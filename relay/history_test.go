package relay_test

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/matbur/stargo/relay"
)

type memoryHistoryStore struct {
	mu         sync.Mutex
	records    []relay.StoredEvent
	loadErr    error
	appendErr  error
	appendHook func(relay.StoredEvent)
}

func (s *memoryHistoryStore) Load(_ context.Context, after uint64) ([]relay.StoredEvent, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.loadErr != nil {
		return nil, s.loadErr
	}
	records := make([]relay.StoredEvent, 0, len(s.records))
	for _, record := range s.records {
		if record.Cursor > after {
			records = append(records, record)
		}
	}
	return records, nil
}

func (s *memoryHistoryStore) Append(_ context.Context, event relay.StoredEvent, retain int) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.appendErr != nil {
		return s.appendErr
	}
	s.records = append(s.records, event)
	if retain > 0 && len(s.records) > retain {
		s.records = s.records[len(s.records)-retain:]
	}
	if s.appendHook != nil {
		s.appendHook(event)
	}
	return nil
}

func (s *memoryHistoryStore) count() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return len(s.records)
}

func TestPersistentHistorySurvivesRestart(t *testing.T) {
	t.Parallel()

	store := &memoryHistoryStore{}
	first, err := relay.Open[int](context.Background(),
		relay.WithHistory(4), relay.WithPersistentHistory(store))
	if err != nil {
		t.Fatalf("Open() error = %v", err)
	}
	first.Publish("room.1.message", 1)
	first.Publish("room.1.typing", 2)
	first.Publish("room.1.message", 3)
	if err := first.Close(); err != nil {
		t.Fatalf("Close() error = %v", err)
	}

	second, err := relay.Open[int](context.Background(),
		relay.WithHistory(4), relay.WithPersistentHistory(store))
	if err != nil {
		t.Fatalf("Open() after restart error = %v", err)
	}
	if got := second.Cursor(); got != 3 {
		t.Fatalf("Cursor() after restart = %d, want 3", got)
	}
	if cursor := second.Publish("room.1.message", 4); cursor != 4 {
		t.Fatalf("Publish() cursor = %d, want 4", cursor)
	}

	sub, err := second.SubscribeFrom(context.Background(), "room.1.*", 1)
	if err != nil {
		t.Fatalf("SubscribeFrom() error = %v", err)
	}
	t.Cleanup(sub.Close)

	want := []struct {
		subject string
		value   int
	}{
		{"room.1.typing", 2},
		{"room.1.message", 3},
		{"room.1.message", 4},
	}
	for _, expected := range want {
		event, err := sub.NextEvent(context.Background())
		if err != nil {
			t.Fatalf("NextEvent() error = %v", err)
		}
		if event.Subject != expected.subject || event.Value != expected.value {
			t.Fatalf("NextEvent() = %q %d, want %q %d", event.Subject, event.Value, expected.subject, expected.value)
		}
	}
}

func TestPersistentHistoryEvictedAfterRestart(t *testing.T) {
	t.Parallel()

	store := &memoryHistoryStore{}
	first, err := relay.Open[int](context.Background(),
		relay.WithHistory(2), relay.WithPersistentHistory(store))
	if err != nil {
		t.Fatalf("Open() error = %v", err)
	}
	for cursor := 1; cursor <= 4; cursor++ {
		first.Publish("room.1.message", cursor)
	}

	second, err := relay.Open[int](context.Background(),
		relay.WithHistory(2), relay.WithPersistentHistory(store))
	if err != nil {
		t.Fatalf("Open() after restart error = %v", err)
	}
	if got := store.count(); got != 2 {
		t.Fatalf("stored records = %d, want 2", got)
	}
	if _, err := second.SubscribeFrom(context.Background(), "room.1.*", 1); !errors.Is(err, relay.ErrHistoryEvicted) {
		t.Fatalf("SubscribeFrom(1) error = %v, want ErrHistoryEvicted", err)
	}

	sub, err := second.SubscribeFrom(context.Background(), "room.1.*", 2)
	if err != nil {
		t.Fatalf("SubscribeFrom(2) error = %v", err)
	}
	t.Cleanup(sub.Close)
	for _, want := range []int{3, 4} {
		event, err := sub.NextEvent(context.Background())
		if err != nil {
			t.Fatalf("NextEvent() error = %v", err)
		}
		if event.Value != want {
			t.Fatalf("NextEvent() value = %d, want %d", event.Value, want)
		}
	}
}

func TestPersistentHistoryRequiresSize(t *testing.T) {
	t.Parallel()

	if _, err := relay.Open[int](context.Background(),
		relay.WithPersistentHistory(&memoryHistoryStore{})); err == nil {
		t.Fatal("Open() without WithHistory did not fail")
	}
}

func TestPersistentHistoryLoadFailure(t *testing.T) {
	t.Parallel()

	store := &memoryHistoryStore{loadErr: errors.New("boom")}
	if _, err := relay.Open[int](context.Background(),
		relay.WithHistory(4), relay.WithPersistentHistory(store)); err == nil {
		t.Fatal("Open() did not report the load error")
	}
}

func TestPersistentHistoryWriteFailureStillDelivers(t *testing.T) {
	t.Parallel()

	store := &memoryHistoryStore{appendErr: errors.New("write failed")}
	hub, err := relay.Open[int](context.Background(),
		relay.WithHistory(4), relay.WithPersistentHistory(store))
	if err != nil {
		t.Fatalf("Open() error = %v", err)
	}
	sub, err := hub.Subscribe(context.Background(), "room.*")
	if err != nil {
		t.Fatalf("Subscribe() error = %v", err)
	}
	t.Cleanup(sub.Close)

	hub.Publish("room.1", 7)
	event, err := sub.NextEvent(context.Background())
	if err != nil {
		t.Fatalf("NextEvent() error = %v", err)
	}
	if event.Value != 7 {
		t.Fatalf("NextEvent() value = %d, want 7", event.Value)
	}
	if got := hub.HistoryFailures(); got != 1 {
		t.Fatalf("HistoryFailures() = %d, want 1", got)
	}
	if hub.HistoryError() == nil {
		t.Fatal("HistoryError() = nil, want the append error")
	}
}

func TestPersistentHistoryRoundTripsValues(t *testing.T) {
	t.Parallel()

	type message struct {
		Name  string
		Count int
	}

	store := &memoryHistoryStore{}
	first, err := relay.Open[message](context.Background(),
		relay.WithHistory(4), relay.WithPersistentHistory(store))
	if err != nil {
		t.Fatalf("Open() error = %v", err)
	}
	first.Publish("room.1.message", message{Name: "hello", Count: 2})
	first.Publish("room.1.message", message{Name: "live", Count: 3})

	second, err := relay.Open[message](context.Background(),
		relay.WithHistory(4), relay.WithPersistentHistory(store))
	if err != nil {
		t.Fatalf("Open() after restart error = %v", err)
	}
	restored, err := second.SubscribeFrom(context.Background(), "room.1.*", 1)
	if err != nil {
		t.Fatalf("SubscribeFrom() error = %v", err)
	}
	t.Cleanup(restored.Close)

	event, err := restored.NextEvent(context.Background())
	if err != nil {
		t.Fatalf("NextEvent() error = %v", err)
	}
	if event.Value != (message{Name: "live", Count: 3}) {
		t.Fatalf("restored value = %+v, want the live message", event.Value)
	}
}

func TestPersistentHistoryRecordsInjectedEvents(t *testing.T) {
	t.Parallel()

	transport := relay.NewMemoryTransport[int]()
	hub := relay.NewWithTransport[int](transport,
		relay.WithHistory(4), relay.WithOrigin("hub"))
	t.Cleanup(func() { _ = hub.Close() })

	store := &memoryHistoryStore{}
	received := make(chan struct{}, 1)
	store.appendHook = func(relay.StoredEvent) {
		select {
		case received <- struct{}{}:
		default:
		}
	}
	node, err := relay.OpenWithTransport[int](context.Background(), transport,
		relay.WithHistory(4), relay.WithPersistentHistory(store), relay.WithOrigin("node"))
	if err != nil {
		t.Fatalf("OpenWithTransport() error = %v", err)
	}
	t.Cleanup(func() { _ = node.Close() })

	hub.Publish("room.1.message", 9)
	select {
	case <-received:
	case <-time.After(2 * time.Second):
		t.Fatal("injected event was not appended to the store")
	}

	restarted, err := relay.Open[int](context.Background(),
		relay.WithHistory(4), relay.WithPersistentHistory(store))
	if err != nil {
		t.Fatalf("Open() after restart error = %v", err)
	}
	sub, err := restarted.SubscribeFrom(context.Background(), "room.1.*", 0)
	if err != nil {
		t.Fatalf("SubscribeFrom() error = %v", err)
	}
	t.Cleanup(sub.Close)
	restarted.Publish("room.1.marker", 0)
	event, err := sub.NextEvent(context.Background())
	if err != nil {
		t.Fatalf("NextEvent() error = %v", err)
	}
	if event.Subject != "room.1.marker" {
		t.Fatalf("NextEvent() subject = %q, want room.1.marker", event.Subject)
	}
}
