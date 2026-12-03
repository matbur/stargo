package relay

import (
	"context"
	"encoding/json"
	"fmt"
)

// StoredEvent is one persisted event with its value already encoded as JSON.
//
// The store contract carries encoded values so it stays independent of the
// relay's value type. A caller that reads the store outside a relay must decode
// Payload into the application type itself.
type StoredEvent struct {
	// Cursor is the relay-local publication sequence number.
	Cursor uint64
	// Subject is the published subject.
	Subject string
	// Origin identifies the relay that first published the value.
	Origin string
	// Payload is the JSON-encoded value.
	Payload []byte
}

// HistoryStore persists relay events so replay survives a restart.
//
// Load returns the retained events with a cursor greater than after, oldest
// first. Append stores one event and may prune older records so at most retain
// events remain. Implementations must be safe for concurrent use.
//
// A relay appends each local and injected event after assigning its local
// cursor. An append failure does not stop delivery; the relay counts it and
// keeps the last error.
type HistoryStore interface {
	Load(ctx context.Context, after uint64) ([]StoredEvent, error)
	Append(ctx context.Context, event StoredEvent, retain int) error
}

// WithPersistentHistory reloads the retained window from store at construction
// and appends every published event to it.
//
// It requires WithHistory with a positive size, which is both the in-memory
// ring size and the store's retention bound. Open and OpenWithTransport report
// a load failure; New and NewWithTransport panic.
func WithPersistentHistory(store HistoryStore) RelayOption {
	return func(c *relayConfig) {
		c.store = store
		c.hasStore = true
	}
}

// loadHistory returns the retained events from the configured store, decoded
// and limited to the newest size entries.
func loadHistory[T any](ctx context.Context, store HistoryStore, size int) ([]Event[T], error) {
	if ctx == nil {
		ctx = context.Background()
	}
	records, err := store.Load(ctx, 0)
	if err != nil {
		return nil, fmt.Errorf("relay: load persistent history: %w", err)
	}
	if len(records) > size {
		records = records[len(records)-size:]
	}

	events := make([]Event[T], 0, len(records))
	var previous uint64
	for _, record := range records {
		if record.Cursor == 0 || record.Cursor <= previous {
			return nil, fmt.Errorf("relay: persistent history cursors must increase, got %d after %d", record.Cursor, previous)
		}
		if !ValidSubject(record.Subject) {
			return nil, fmt.Errorf("relay: persistent history has invalid subject %q", record.Subject)
		}
		var value T
		if err := json.Unmarshal(record.Payload, &value); err != nil {
			return nil, fmt.Errorf("relay: decode persistent history at cursor %d: %w", record.Cursor, err)
		}
		events = append(events, Event[T]{
			Cursor:  record.Cursor,
			Subject: record.Subject,
			Value:   value,
			Origin:  record.Origin,
		})
		previous = record.Cursor
	}
	return events, nil
}

// persist encodes and appends one event to the configured store. A failure is
// recorded and delivery continues.
func (r *Relay[T]) persist(event Event[T]) {
	payload, err := json.Marshal(event.Value)
	if err != nil {
		r.noteHistoryError(fmt.Errorf("encode value at cursor %d: %w", event.Cursor, err))
		return
	}
	if err := r.store.Append(context.Background(), StoredEvent{
		Cursor:  event.Cursor,
		Subject: event.Subject,
		Origin:  event.Origin,
		Payload: payload,
	}, len(r.ring)); err != nil {
		r.noteHistoryError(fmt.Errorf("append cursor %d: %w", event.Cursor, err))
	}
}

func (r *Relay[T]) noteHistoryError(err error) {
	r.historyFailures.Add(1)
	r.historyMu.Lock()
	r.historyErr = err
	r.historyMu.Unlock()
}

// HistoryFailures returns how many store appends failed.
func (r *Relay[T]) HistoryFailures() uint64 {
	return r.historyFailures.Load()
}

// HistoryError returns the most recent store append error, or nil.
func (r *Relay[T]) HistoryError() error {
	r.historyMu.Lock()
	defer r.historyMu.Unlock()
	return r.historyErr
}
