package relay

import (
	"context"
	"errors"
	"fmt"
	"sync"
)

// ErrTransportClosed reports that a transport was closed.
var ErrTransportClosed = errors.New("relay: transport closed")

// Transport carries published events between relays, usually in different
// processes.
//
// Publish sends one event. Receive calls deliver for each event matching
// pattern until ctx is cancelled, the transport is closed, or a
// non-recoverable error occurs. Implementations call deliver sequentially and
// own reconnection, so the relay stays unaware of network details. Close
// releases resources and unblocks Receive.
//
// Delivery is at most once for the built-in transports: a slow or disconnected
// receiver may miss events. A consumer that needs current state re-reads it on
// the next event or on reconnect.
type Transport[T any] interface {
	Publish(ctx context.Context, event Event[T]) error
	Receive(ctx context.Context, pattern string, deliver func(Event[T])) error
	Close() error
}

// memoryBuffer is how many events one in-memory receiver may have pending
// before publication drops for that receiver.
const memoryBuffer = 256

// MemoryTransport is an in-process fan-out implementing Transport.
//
// It is meant for tests and for connecting relays without a network. It
// preserves publication order per receiver and drops for a receiver whose
// buffer is full, so Publish never waits.
type MemoryTransport[T any] struct {
	mu     sync.Mutex
	subs   map[*memoryReceiver[T]]struct{}
	closed chan struct{}
	once   sync.Once
}

type memoryReceiver[T any] struct {
	pattern string
	events  chan Event[T]
}

// NewMemoryTransport returns an empty in-memory transport.
func NewMemoryTransport[T any]() *MemoryTransport[T] {
	return &MemoryTransport[T]{
		subs:   make(map[*memoryReceiver[T]]struct{}),
		closed: make(chan struct{}),
	}
}

// Publish delivers event to every receiver whose pattern matches. A receiver
// that is not reading may miss the event.
func (t *MemoryTransport[T]) Publish(ctx context.Context, event Event[T]) error {
	select {
	case <-t.closed:
		return ErrTransportClosed
	default:
	}
	if ctx != nil {
		select {
		case <-ctx.Done():
			return ctx.Err()
		default:
		}
	}

	t.mu.Lock()
	receivers := make([]*memoryReceiver[T], 0, len(t.subs))
	for receiver := range t.subs {
		if match(receiver.pattern, event.Subject) {
			receivers = append(receivers, receiver)
		}
	}
	t.mu.Unlock()

	for _, receiver := range receivers {
		select {
		case receiver.events <- event:
		default:
		}
	}
	return nil
}

// Receive registers a receiver and calls deliver for each matching event until
// ctx is cancelled or the transport is closed.
func (t *MemoryTransport[T]) Receive(ctx context.Context, pattern string, deliver func(Event[T])) error {
	if !ValidPattern(pattern) {
		return fmt.Errorf("relay: invalid pattern %q", pattern)
	}
	if ctx == nil {
		ctx = context.Background()
	}

	receiver := &memoryReceiver[T]{
		pattern: pattern,
		events:  make(chan Event[T], memoryBuffer),
	}
	t.mu.Lock()
	select {
	case <-t.closed:
		t.mu.Unlock()
		return ErrTransportClosed
	default:
	}
	t.subs[receiver] = struct{}{}
	t.mu.Unlock()

	defer func() {
		t.mu.Lock()
		delete(t.subs, receiver)
		t.mu.Unlock()
	}()

	for {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-t.closed:
			return ErrTransportClosed
		case event := <-receiver.events:
			deliver(event)
		}
	}
}

// Receivers returns the number of active receivers.
func (t *MemoryTransport[T]) Receivers() int {
	t.mu.Lock()
	defer t.mu.Unlock()
	return len(t.subs)
}

// Close closes the transport and unblocks every receiver.
func (t *MemoryTransport[T]) Close() error {
	t.once.Do(func() { close(t.closed) })
	return nil
}
