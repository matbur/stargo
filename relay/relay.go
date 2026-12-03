// Package relay implements a process-local publish/subscribe.
package relay

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"sort"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

var (
	// ErrClosed is returned by Next and NextEvent after the subscription is
	// closed.
	ErrClosed = errors.New("relay: subscription closed")
	// ErrHistoryEvicted reports that a resume cursor is older than the retained
	// history, or that the relay keeps no history. The caller should render the
	// full state and subscribe without replay.
	ErrHistoryEvicted = errors.New("relay: replay cursor evicted")
)

// Event is one published value with its cursor, subject, and origin.
type Event[T any] struct {
	// Cursor is the relay-wide publication sequence number, starting at 1.
	// It is local to the relay that assigned it.
	Cursor uint64
	// Subject is the published subject.
	Subject string
	// Value is the published value.
	Value T
	// Origin identifies the relay that first published the value. A relay
	// drops a received event whose origin equals its own.
	Origin string
}

// ID returns the cursor as a decimal string, suitable for an SSE event id.
func (e Event[T]) ID() string {
	return strconv.FormatUint(e.Cursor, 10)
}

// RelayOption configures a relay.
type RelayOption func(*relayConfig)

type relayConfig struct {
	history  int
	origin   string
	store    HistoryStore
	hasStore bool
}

// WithHistory retains the newest size published events for replay. A size of
// zero or less keeps history disabled, which is the default.
func WithHistory(size int) RelayOption {
	return func(c *relayConfig) {
		if size > 0 {
			c.history = size
		}
	}
}

// WithOrigin sets the origin stamped on events this relay publishes. A relay
// with a transport and no origin generates a random one.
func WithOrigin(origin string) RelayOption {
	return func(c *relayConfig) {
		c.origin = strings.TrimSpace(origin)
	}
}

// Relay is a publish/subscribe hub. Without a transport it is process-local;
// with one it forwards local publications and injects remote events. The zero
// value is not usable; call New or NewWithTransport.
type Relay[T any] struct {
	mu   sync.RWMutex
	subs map[*Subscription[T]]struct{}

	seq   uint64
	ring  []Event[T]
	head  int
	count int

	transport       Transport[T]
	origin          string
	store           HistoryStore
	out             chan Event[T]
	transportCtx    context.Context
	transportCancel context.CancelFunc
	done            chan struct{}
	closeOnce       sync.Once
	closeErr        error
	wg              sync.WaitGroup
	droppedOut      atomic.Uint64
	historyFailures atomic.Uint64
	historyMu       sync.Mutex
	historyErr      error
}

// New returns an empty process-local relay.
//
// New panics when a persistent history store cannot load its records. Use Open
// to handle that error.
func New[T any](opts ...RelayOption) *Relay[T] {
	relay, err := Open[T](context.Background(), opts...)
	if err != nil {
		panic("relay: " + err.Error())
	}
	return relay
}

// Open returns a process-local relay and reports a persistent history load
// failure.
func Open[T any](ctx context.Context, opts ...RelayOption) (*Relay[T], error) {
	return openRelay[T](ctx, nil, opts)
}

// NewWithTransport returns a relay that forwards its publications through
// transport and injects the events transport delivers.
//
// The transport is closed by Close. A relay with a transport and no
// WithOrigin option generates a random origin, used to drop its own echoed
// events. NewWithTransport panics when a persistent history store cannot load
// its records; use OpenWithTransport to handle that error.
func NewWithTransport[T any](transport Transport[T], opts ...RelayOption) *Relay[T] {
	relay, err := OpenWithTransport[T](context.Background(), transport, opts...)
	if err != nil {
		panic("relay: " + err.Error())
	}
	return relay
}

// OpenWithTransport returns a relay with a transport and reports a persistent
// history load failure.
func OpenWithTransport[T any](ctx context.Context, transport Transport[T], opts ...RelayOption) (*Relay[T], error) {
	if transport == nil {
		panic("relay: nil transport")
	}
	return openRelay[T](ctx, transport, opts)
}

func openRelay[T any](ctx context.Context, transport Transport[T], opts []RelayOption) (*Relay[T], error) {
	config := relayConfig{}
	for _, opt := range opts {
		if opt != nil {
			opt(&config)
		}
	}
	if config.hasStore && config.store == nil {
		return nil, errors.New("relay: persistent history store is nil")
	}
	if config.hasStore && config.history <= 0 {
		return nil, errors.New("relay: persistent history requires a positive WithHistory size")
	}
	relay := &Relay[T]{
		subs:      make(map[*Subscription[T]]struct{}),
		transport: transport,
		origin:    config.origin,
		store:     config.store,
	}
	if config.history > 0 {
		relay.ring = make([]Event[T], config.history)
	}
	if relay.store != nil {
		events, err := loadHistory[T](ctx, relay.store, config.history)
		if err != nil {
			return nil, err
		}
		relay.loadLocked(events)
	}
	if transport != nil {
		if relay.origin == "" {
			relay.origin = newOrigin()
		}
		relay.out = make(chan Event[T], 256)
		relay.done = make(chan struct{})
		relay.transportCtx, relay.transportCancel = context.WithCancel(context.Background())
		relay.wg.Add(2)
		go relay.forward()
		go relay.receive()
	}
	return relay, nil
}

// loadLocked fills the ring from events that are already decoded and in
// publication order. It runs before any publication is accepted.
func (r *Relay[T]) loadLocked(events []Event[T]) {
	for _, event := range events {
		r.seq = event.Cursor
		if len(r.ring) == 0 {
			continue
		}
		r.ring[r.head] = event
		r.head = (r.head + 1) % len(r.ring)
		if r.count < len(r.ring) {
			r.count++
		}
	}
}

// Origin returns the origin stamped on events this relay publishes. It is
// empty for a relay without a transport and without an explicit origin.
func (r *Relay[T]) Origin() string {
	return r.origin
}

// Publish sends value to every subscription matching subject and returns the
// cursor assigned to it.
//
// It never waits for a subscriber: each subscription keeps one pending value
// per subject and a bounded number of subjects. Publishing to an invalid
// subject is a programmer error and panics. When the relay has a transport,
// the event is also forwarded asynchronously; a full outbound queue drops the
// event.
func (r *Relay[T]) Publish(subject string, value T) uint64 {
	return r.publish(subject, value, r.origin, true)
}

// PublishFrom publishes value to subject stamped with origin instead of the
// relay's own origin. A transport uses it to relay another process's event
// without claiming it locally. The origin is not filtered here.
func (r *Relay[T]) PublishFrom(origin, subject string, value T) uint64 {
	return r.publish(subject, value, origin, true)
}

func (r *Relay[T]) publish(subject string, value T, origin string, forward bool) uint64 {
	if !ValidSubject(subject) {
		panic("relay: invalid subject " + subject)
	}

	r.mu.Lock()
	r.seq++
	event := Event[T]{Cursor: r.seq, Subject: subject, Value: value, Origin: origin}
	if len(r.ring) > 0 {
		r.ring[r.head] = event
		r.head = (r.head + 1) % len(r.ring)
		if r.count < len(r.ring) {
			r.count++
		}
	}
	subs := make([]*Subscription[T], 0, len(r.subs))
	for sub := range r.subs {
		if match(sub.pattern, subject) {
			subs = append(subs, sub)
		}
	}
	r.mu.Unlock()

	if r.store != nil {
		r.persist(event)
	}
	for _, sub := range subs {
		sub.deliver(event)
	}
	if forward && r.transport != nil {
		r.enqueue(event)
	}
	return event.Cursor
}

func (r *Relay[T]) enqueue(event Event[T]) {
	select {
	case r.out <- event:
	case <-r.done:
	default:
		r.droppedOut.Add(1)
	}
}

// Close stops forwarding, stops receiving, and closes the transport. It is
// safe to call more than once. A relay without a transport ignores Close.
func (r *Relay[T]) Close() error {
	if r.transport == nil {
		return nil
	}
	r.closeOnce.Do(func() {
		close(r.done)
		r.transportCancel()
		r.closeErr = r.transport.Close()
		r.wg.Wait()
	})
	return r.closeErr
}

func (r *Relay[T]) forward() {
	defer r.wg.Done()
	for {
		select {
		case <-r.done:
			return
		case event := <-r.out:
			if err := r.transport.Publish(r.transportCtx, event); err != nil {
				if r.transportCtx.Err() != nil {
					return
				}
				r.droppedOut.Add(1)
			}
		}
	}
}

func (r *Relay[T]) receive() {
	defer r.wg.Done()
	for {
		err := r.transport.Receive(r.transportCtx, "*", func(event Event[T]) {
			if event.Origin != "" && event.Origin == r.origin {
				return
			}
			if !ValidSubject(event.Subject) {
				return
			}
			r.publish(event.Subject, event.Value, event.Origin, false)
		})
		if r.transportCtx.Err() != nil {
			return
		}
		if err == nil {
			return
		}
		select {
		case <-r.transportCtx.Done():
			return
		case <-time.After(200 * time.Millisecond):
		}
	}
}

func newOrigin() string {
	var buffer [8]byte
	if _, err := rand.Read(buffer[:]); err != nil {
		return strconv.FormatInt(time.Now().UnixNano(), 36)
	}
	return hex.EncodeToString(buffer[:])
}

// Cursor returns the newest assigned cursor, or 0 before the first publish.
func (r *Relay[T]) Cursor() uint64 {
	r.mu.RLock()
	defer r.mu.RUnlock()
	return r.seq
}

// Subjects returns the distinct subscription patterns that currently have at
// least one active subscription, sorted. Published subjects without a
// subscriber are not listed.
func (r *Relay[T]) Subjects() []string {
	r.mu.RLock()
	defer r.mu.RUnlock()
	unique := make(map[string]struct{}, len(r.subs))
	for sub := range r.subs {
		unique[sub.pattern] = struct{}{}
	}
	subjects := make([]string, 0, len(unique))
	for pattern := range unique {
		subjects = append(subjects, pattern)
	}
	sort.Strings(subjects)
	return subjects
}

// Subscriptions returns the number of active subscriptions, counting two
// subscriptions with the same pattern separately.
func (r *Relay[T]) Subscriptions() int {
	r.mu.RLock()
	defer r.mu.RUnlock()
	return len(r.subs)
}

// Subscribe registers a subscription for one pattern.
//
// A pattern is an exact dotted subject, a trailing prefix wildcard
// (`room.*`), or the global wildcard (`*`). The context is checked once at
// registration; pass the same context to Next to stop waiting on cancellation.
func (r *Relay[T]) Subscribe(ctx context.Context, pattern string, opts ...Option) (*Subscription[T], error) {
	return r.subscribeFrom(ctx, pattern, 0, opts)
}

// SubscribeFrom registers a subscription for one pattern and first delivers
// the retained events matching that pattern that were published after cursor,
// in publication order.
//
// A cursor of 0 starts live delivery without replay. A cursor at or beyond the
// newest published cursor also starts live delivery. When the relay has no
// history, or the cursor was already evicted, SubscribeFrom returns
// ErrHistoryEvicted and registers nothing, so the caller can render the full
// state and subscribe live instead.
func (r *Relay[T]) SubscribeFrom(ctx context.Context, pattern string, cursor uint64, opts ...Option) (*Subscription[T], error) {
	if cursor == 0 {
		return r.Subscribe(ctx, pattern, opts...)
	}
	return r.subscribeFrom(ctx, pattern, cursor, opts)
}

func (r *Relay[T]) subscribeFrom(ctx context.Context, pattern string, cursor uint64, opts []Option) (*Subscription[T], error) {
	if ctx != nil {
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		default:
		}
	}
	if !ValidPattern(pattern) {
		return nil, fmt.Errorf("relay: invalid pattern %q", pattern)
	}

	config := subscriptionConfig{maxSize: 64}
	for _, opt := range opts {
		opt(&config)
	}

	sub := &Subscription[T]{
		relay:   r,
		pattern: pattern,
		maxSize: config.maxSize,
		pending: make(map[string]Event[T]),
		wake:    make(chan struct{}, 1),
		done:    make(chan struct{}),
	}

	r.mu.Lock()
	defer r.mu.Unlock()

	if cursor > 0 && cursor < r.seq {
		if len(r.ring) == 0 {
			return nil, ErrHistoryEvicted
		}
		if cursor+1 < r.oldestCursorLocked() {
			return nil, ErrHistoryEvicted
		}
		sub.replay = r.replayLocked(pattern, cursor)
	}

	r.subs[sub] = struct{}{}
	return sub, nil
}

// oldestCursorLocked returns the cursor of the oldest retained event. The
// caller must hold the relay lock.
func (r *Relay[T]) oldestCursorLocked() uint64 {
	if r.count == 0 {
		return r.seq + 1
	}
	return r.ring[(r.head-r.count+len(r.ring))%len(r.ring)].Cursor
}

// replayLocked returns the retained events matching pattern after cursor, in
// publication order. The caller must hold the relay lock.
func (r *Relay[T]) replayLocked(pattern string, cursor uint64) []Event[T] {
	replay := make([]Event[T], 0, r.count)
	for i := 0; i < r.count; i++ {
		event := r.ring[(r.head-r.count+i+len(r.ring))%len(r.ring)]
		if event.Cursor > cursor && match(pattern, event.Subject) {
			replay = append(replay, event)
		}
	}
	return replay
}

func (r *Relay[T]) remove(sub *Subscription[T]) {
	r.mu.Lock()
	delete(r.subs, sub)
	r.mu.Unlock()
}

// Option configures a subscription.
type Option func(*subscriptionConfig)

type subscriptionConfig struct {
	maxSize int
}

// MaxSize bounds how many subjects may be pending at once. When the limit is
// reached, publishing a new subject drops the oldest pending one.
func MaxSize(n int) Option {
	return func(c *subscriptionConfig) {
		if n > 0 {
			c.maxSize = n
		}
	}
}

// Latest keeps only the most recently published subject pending. It is a
// convenient MaxSize(1).
func Latest() Option {
	return MaxSize(1)
}

// Subscription is one subscriber's pending values.
type Subscription[T any] struct {
	relay   *Relay[T]
	pattern string
	maxSize int

	mu      sync.Mutex
	replay  []Event[T]
	pending map[string]Event[T]
	order   []string
	dropped uint64
	closed  bool
	wake    chan struct{}
	done    chan struct{}
}

// Dropped returns the number of pending values replaced or evicted by the
// bounds policy.
func (s *Subscription[T]) Dropped() uint64 {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.dropped
}

// Next waits for the next event and returns its subject and value.
//
// It blocks until a value is pending, ctx is cancelled, or the subscription is
// closed. Replayed events are returned first; live values follow, and a newer
// value for a subject replaces the older pending one. Next discards the event
// cursor; use NextEvent to read it.
func (s *Subscription[T]) Next(ctx context.Context) (subject string, value T, err error) {
	event, err := s.NextEvent(ctx)
	if err != nil {
		return "", value, err
	}
	return event.Subject, event.Value, nil
}

// NextEvent waits for the next event and returns it with its cursor.
//
// Replayed events are returned first, in publication order and without
// coalescing. Live values follow, with at most one pending value per subject.
func (s *Subscription[T]) NextEvent(ctx context.Context) (Event[T], error) {
	if ctx == nil {
		ctx = context.Background()
	}
	for {
		s.mu.Lock()
		if len(s.replay) > 0 {
			event := s.replay[0]
			s.replay = s.replay[1:]
			s.mu.Unlock()
			return event, nil
		}
		if len(s.order) > 0 {
			subject := s.order[0]
			s.order = s.order[1:]
			event := s.pending[subject]
			delete(s.pending, subject)
			s.mu.Unlock()
			return event, nil
		}
		if s.closed {
			s.mu.Unlock()
			return Event[T]{}, ErrClosed
		}
		s.mu.Unlock()

		select {
		case <-s.wake:
		case <-ctx.Done():
			return Event[T]{}, ctx.Err()
		case <-s.done:
			return Event[T]{}, ErrClosed
		}
	}
}

// Close unregisters the subscription and discards pending values. It is safe
// to call more than once.
func (s *Subscription[T]) Close() {
	s.mu.Lock()
	if s.closed {
		s.mu.Unlock()
		return
	}
	s.closed = true
	s.replay = nil
	s.pending = nil
	s.order = nil
	close(s.done)
	s.mu.Unlock()

	s.relay.remove(s)
}

func (s *Subscription[T]) deliver(event Event[T]) {
	s.mu.Lock()
	if s.closed {
		s.mu.Unlock()
		return
	}

	subject := event.Subject
	if _, exists := s.pending[subject]; exists {
		s.pending[subject] = event
		for i, name := range s.order {
			if name == subject {
				s.order = append(s.order[:i], s.order[i+1:]...)
				break
			}
		}
		s.order = append(s.order, subject)
	} else {
		if len(s.order) >= s.maxSize {
			oldest := s.order[0]
			s.order = s.order[1:]
			delete(s.pending, oldest)
			s.dropped++
		}
		s.pending[subject] = event
		s.order = append(s.order, subject)
	}
	s.mu.Unlock()

	select {
	case s.wake <- struct{}{}:
	default:
	}
}

// match reports whether subject matches pattern.
func match(pattern, subject string) bool {
	if pattern == "*" {
		return true
	}
	if strings.HasSuffix(pattern, ".*") {
		// Keep the trailing dot so "ab.*" does not match "abc.x".
		return strings.HasPrefix(subject, pattern[:len(pattern)-1])
	}
	return pattern == subject
}

// ValidSubject reports whether subject is a plain dotted subject: non-empty,
// without wildcards, and without a leading, trailing, or doubled dot.
func ValidSubject(subject string) bool {
	if subject == "" || strings.Contains(subject, "*") {
		return false
	}
	if strings.HasPrefix(subject, ".") || strings.HasSuffix(subject, ".") {
		return false
	}
	return !strings.Contains(subject, "..")
}

// ValidPattern reports whether pattern is an exact subject, a trailing
// wildcard `prefix.*`, or the global wildcard `*`.
func ValidPattern(pattern string) bool {
	if pattern == "*" {
		return true
	}
	if strings.HasSuffix(pattern, ".*") {
		return ValidSubject(pattern[:len(pattern)-2])
	}
	return ValidSubject(pattern)
}
