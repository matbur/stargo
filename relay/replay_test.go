package relay_test

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"testing"
	"time"

	"github.com/matbur/stargo/relay"
)

func TestPublishReturnsCursors(t *testing.T) {
	t.Parallel()

	hub := relay.New[int]()
	if got := hub.Cursor(); got != 0 {
		t.Fatalf("Cursor() before publish = %d, want 0", got)
	}

	first := hub.Publish("counter", 1)
	second := hub.Publish("counter", 2)
	if first != 1 || second != 2 {
		t.Fatalf("cursors = %d, %d, want 1, 2", first, second)
	}
	if got := hub.Cursor(); got != second {
		t.Fatalf("Cursor() = %d, want %d", got, second)
	}

	event := relay.Event[int]{Cursor: 42, Subject: "counter", Value: 7}
	if event.ID() != "42" {
		t.Fatalf("ID() = %q, want 42", event.ID())
	}
}

func TestSubscribeFromReplaysGapInOrder(t *testing.T) {
	t.Parallel()

	hub := relay.New[string](relay.WithHistory(8))
	hub.Publish("seed", "seed")            // 1
	hub.Publish("room.7.message", "one")   // 2
	hub.Publish("room.8.message", "other") // 3
	hub.Publish("room.7.message", "two")   // 4
	hub.Publish("room.7.typing", "typing") // 5

	sub, err := hub.SubscribeFrom(context.Background(), "room.7.*", 1)
	if err != nil {
		t.Fatalf("SubscribeFrom() error = %v", err)
	}
	defer sub.Close()

	want := []relay.Event[string]{
		{Cursor: 2, Subject: "room.7.message", Value: "one"},
		{Cursor: 4, Subject: "room.7.message", Value: "two"},
		{Cursor: 5, Subject: "room.7.typing", Value: "typing"},
	}
	for _, expected := range want {
		event, err := sub.NextEvent(context.Background())
		if err != nil {
			t.Fatalf("NextEvent() error = %v", err)
		}
		if event != expected {
			t.Fatalf("NextEvent() = %+v, want %+v", event, expected)
		}
	}

	hub.Publish("room.7.message", "live") // 6
	event, err := sub.NextEvent(context.Background())
	if err != nil {
		t.Fatalf("NextEvent() after replay error = %v", err)
	}
	if event.Cursor != 6 || event.Value != "live" {
		t.Fatalf("live event = %+v", event)
	}
}

func TestSubscribeFromCursors(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name   string
		cursor func(hub *relay.Relay[string]) uint64
	}{
		{name: "zero", cursor: func(*relay.Relay[string]) uint64 { return 0 }},
		{name: "current", cursor: func(hub *relay.Relay[string]) uint64 { return hub.Cursor() }},
		{name: "ahead", cursor: func(hub *relay.Relay[string]) uint64 { return hub.Cursor() + 10 }},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			hub := relay.New[string](relay.WithHistory(4))
			hub.Publish("room.7.message", "old")

			sub, err := hub.SubscribeFrom(context.Background(), "room.7.*", test.cursor(hub))
			if err != nil {
				t.Fatalf("SubscribeFrom() error = %v", err)
			}
			defer sub.Close()

			hub.Publish("room.7.message", "new")
			event, err := sub.NextEvent(context.Background())
			if err != nil {
				t.Fatalf("NextEvent() error = %v", err)
			}
			if event.Value != "new" || event.Cursor != 2 {
				t.Fatalf("event = %+v, want only the live value", event)
			}
		})
	}
}

func TestSubscribeFromNextDiscardsCursor(t *testing.T) {
	t.Parallel()

	hub := relay.New[string](relay.WithHistory(4))
	hub.Publish("seed", "seed")
	hub.Publish("room.7.message", "missed")

	sub, err := hub.SubscribeFrom(context.Background(), "room.7.*", 1)
	if err != nil {
		t.Fatalf("SubscribeFrom() error = %v", err)
	}
	defer sub.Close()

	subject, value, err := sub.Next(context.Background())
	if err != nil {
		t.Fatalf("Next() error = %v", err)
	}
	if subject != "room.7.message" || value != "missed" {
		t.Fatalf("Next() = %q=%q", subject, value)
	}
}

func TestSubscribeFromLiveCoalesces(t *testing.T) {
	t.Parallel()

	hub := relay.New[string](relay.WithHistory(4))
	hub.Publish("seed", "seed") // 1

	sub, err := hub.SubscribeFrom(context.Background(), "room.7.*", 1)
	if err != nil {
		t.Fatalf("SubscribeFrom() error = %v", err)
	}
	defer sub.Close()

	hub.Publish("room.7.message", "first")  // 2
	hub.Publish("room.7.message", "second") // 3

	event, err := sub.NextEvent(context.Background())
	if err != nil {
		t.Fatalf("NextEvent() error = %v", err)
	}
	if event.Cursor != 3 || event.Value != "second" {
		t.Fatalf("event = %+v, want the newer live value", event)
	}
}

func TestSubscribeFromEvictedCursor(t *testing.T) {
	t.Parallel()

	hub := relay.New[int](relay.WithHistory(2))
	hub.Publish("counter", 1)
	hub.Publish("counter", 2)
	hub.Publish("counter", 3)
	hub.Publish("counter", 4)

	sub, err := hub.SubscribeFrom(context.Background(), "counter", 1)
	if !errors.Is(err, relay.ErrHistoryEvicted) {
		t.Fatalf("SubscribeFrom() error = %v, want ErrHistoryEvicted", err)
	}
	if sub != nil {
		t.Fatal("SubscribeFrom() registered a subscription after eviction")
	}

	// The oldest retained cursor is still replayable.
	boundary, err := hub.SubscribeFrom(context.Background(), "counter", 2)
	if err != nil {
		t.Fatalf("SubscribeFrom() at boundary error = %v", err)
	}
	defer boundary.Close()
	for _, want := range []uint64{3, 4} {
		event, err := boundary.NextEvent(context.Background())
		if err != nil {
			t.Fatalf("NextEvent() error = %v", err)
		}
		if event.Cursor != want {
			t.Fatalf("cursor = %d, want %d", event.Cursor, want)
		}
	}
}

func TestSubscribeFromWithoutHistory(t *testing.T) {
	t.Parallel()

	hub := relay.New[int]()
	hub.Publish("counter", 1)
	hub.Publish("counter", 2)

	sub, err := hub.SubscribeFrom(context.Background(), "counter", 1)
	if !errors.Is(err, relay.ErrHistoryEvicted) {
		t.Fatalf("SubscribeFrom() error = %v, want ErrHistoryEvicted", err)
	}
	if sub != nil {
		t.Fatal("SubscribeFrom() registered a subscription without history")
	}
}

func TestSubscribeFromRejectsInvalidPattern(t *testing.T) {
	t.Parallel()

	hub := relay.New[int](relay.WithHistory(4))
	if _, err := hub.SubscribeFrom(context.Background(), "..", 1); err == nil {
		t.Fatal("SubscribeFrom() accepted an invalid pattern")
	}
}

func TestSubscribeFromHandoverDeliversEveryEventOnce(t *testing.T) {
	t.Parallel()

	const total = 200
	hub := relay.New[int](relay.WithHistory(total))
	hub.Publish("counter.start", 0) // 1

	sub, err := hub.SubscribeFrom(context.Background(), "counter.*", 1, relay.MaxSize(total+10))
	if err != nil {
		t.Fatalf("SubscribeFrom() error = %v", err)
	}
	defer sub.Close()

	var publish sync.WaitGroup
	publish.Add(1)
	go func() {
		defer publish.Done()
		for i := 1; i < total; i++ {
			hub.Publish(fmt.Sprintf("counter.%d", i), i)
		}
	}()

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	want := uint64(2)
	for want <= total {
		event, err := sub.NextEvent(ctx)
		if err != nil {
			t.Fatalf("NextEvent() error = %v", err)
		}
		if event.Cursor != want {
			t.Fatalf("cursor = %d, want %d", event.Cursor, want)
		}
		want++
	}
	publish.Wait()
}
