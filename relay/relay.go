// Package relay implements a process-local publish/subscribe.
package relay

import (
	"context"
	"errors"
	"fmt"
	"sort"
	"strconv"
	"strings"
	"sync"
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

// Event is one published value with its cursor and subject.
type Event[T any] struct {
	// Cursor is the relay-wide publication sequence number, starting at 1.
	Cursor uint64
	// Subject is the published subject.
	Subject string
	// Value is the published value.
	Value T
}

// ID returns the cursor as a decimal string, suitable for an SSE event id.
func (e Event[T]) ID() string {
	return strconv.FormatUint(e.Cursor, 10)
}

// RelayOption configures a relay.
type RelayOption func(*relayConfig)

type relayConfig struct {
	history int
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

// Relay is a process-local pub/sub hub. The zero value is not usable; call New.
type Relay[T any] struct {
	mu   sync.RWMutex
	subs map[*Subscription[T]]struct{}

	seq   uint64
	ring  []Event[T]
	head  int
	count int
}

// New returns an empty relay.
func New[T any](opts ...RelayOption) *Relay[T] {
	config := relayConfig{}
	for _, opt := range opts {
		opt(&config)
	}
	relay := &Relay[T]{subs: make(map[*Subscription[T]]struct{})}
	if config.history > 0 {
		relay.ring = make([]Event[T], config.history)
	}
	return relay
}

// Publish sends value to every subscription matching subject and returns the
// cursor assigned to it.
//
// It never waits for a subscriber: each subscription keeps one pending value
// per subject and a bounded number of subjects. Publishing to an invalid
// subject is a programmer error and panics.
func (r *Relay[T]) Publish(subject string, value T) uint64 {
	if !validSubject(subject) {
		panic("relay: invalid subject " + subject)
	}

	r.mu.Lock()
	r.seq++
	event := Event[T]{Cursor: r.seq, Subject: subject, Value: value}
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

	for _, sub := range subs {
		sub.deliver(event)
	}
	return event.Cursor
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
	if !validPattern(pattern) {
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

func validSubject(subject string) bool {
	if subject == "" || strings.Contains(subject, "*") {
		return false
	}
	if strings.HasPrefix(subject, ".") || strings.HasSuffix(subject, ".") {
		return false
	}
	return !strings.Contains(subject, "..")
}

func validPattern(pattern string) bool {
	if pattern == "*" {
		return true
	}
	if strings.HasSuffix(pattern, ".*") {
		return validSubject(pattern[:len(pattern)-2])
	}
	return validSubject(pattern)
}
