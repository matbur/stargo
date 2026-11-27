package relay_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/matbur/stargo/relay"
)

func waitFor(t *testing.T, what string, condition func() bool) {
	t.Helper()

	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		if condition() {
			return
		}
		time.Sleep(time.Millisecond)
	}
	t.Fatalf("timed out waiting for %s", what)
}

func TestMemoryTransportFansOutWithPatterns(t *testing.T) {
	t.Parallel()

	transport := relay.NewMemoryTransport[string]()
	t.Cleanup(func() { _ = transport.Close() })

	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)

	prefix := make(chan relay.Event[string], 4)
	all := make(chan relay.Event[string], 4)
	go func() {
		_ = transport.Receive(ctx, "room.*", func(event relay.Event[string]) { prefix <- event })
	}()
	go func() {
		_ = transport.Receive(ctx, "*", func(event relay.Event[string]) { all <- event })
	}()
	waitFor(t, "receivers", func() bool { return transport.Receivers() == 2 })

	if err := transport.Publish(ctx, relay.Event[string]{Subject: "room.7", Value: "in"}); err != nil {
		t.Fatalf("Publish() error = %v", err)
	}
	if err := transport.Publish(ctx, relay.Event[string]{Subject: "lobby", Value: "out"}); err != nil {
		t.Fatalf("Publish() error = %v", err)
	}

	if event := <-prefix; event.Subject != "room.7" {
		t.Fatalf("prefix event = %+v", event)
	}
	select {
	case event := <-prefix:
		t.Fatalf("prefix received unexpected event %+v", event)
	default:
	}

	first := <-all
	second := <-all
	if first.Subject != "room.7" || second.Subject != "lobby" {
		t.Fatalf("all events = %+v, %+v", first, second)
	}
}

func TestMemoryTransportCloseUnblocksReceive(t *testing.T) {
	t.Parallel()

	transport := relay.NewMemoryTransport[int]()
	done := make(chan error, 1)
	go func() {
		done <- transport.Receive(context.Background(), "*", func(relay.Event[int]) {})
	}()
	waitFor(t, "receiver", func() bool { return transport.Receivers() == 1 })

	if err := transport.Close(); err != nil {
		t.Fatalf("Close() error = %v", err)
	}
	select {
	case err := <-done:
		if !errors.Is(err, relay.ErrTransportClosed) {
			t.Fatalf("Receive() error = %v, want ErrTransportClosed", err)
		}
	case <-time.After(time.Second):
		t.Fatal("Receive() did not return after Close")
	}
	if err := transport.Publish(context.Background(), relay.Event[int]{Subject: "x"}); !errors.Is(err, relay.ErrTransportClosed) {
		t.Fatalf("Publish() after Close error = %v", err)
	}
}

func TestRelayTransportDeliversAndKeepsCursorsLocal(t *testing.T) {
	t.Parallel()

	transport := relay.NewMemoryTransport[string]()
	nodeA := relay.NewWithTransport[string](transport, relay.WithOrigin("node-a"))
	nodeB := relay.NewWithTransport[string](transport, relay.WithOrigin("node-b"))
	t.Cleanup(func() {
		_ = nodeA.Close()
		_ = nodeB.Close()
	})
	waitFor(t, "transport receivers", func() bool { return transport.Receivers() == 2 })

	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	sub, err := nodeB.Subscribe(ctx, "room.*")
	if err != nil {
		t.Fatalf("Subscribe() error = %v", err)
	}
	defer sub.Close()

	nodeA.Publish("room.7", "hello")
	event, err := sub.NextEvent(ctx)
	if err != nil {
		t.Fatalf("NextEvent() error = %v", err)
	}
	if event.Subject != "room.7" || event.Value != "hello" || event.Origin != "node-a" {
		t.Fatalf("event = %+v", event)
	}
	if event.Cursor != 1 {
		t.Fatalf("received cursor = %d, want the local cursor 1", event.Cursor)
	}
	if got := nodeB.Cursor(); got != 1 {
		t.Fatalf("nodeB.Cursor() = %d, want 1", got)
	}
}

func TestRelayDropsEchoedOwnEvent(t *testing.T) {
	t.Parallel()

	transport := relay.NewMemoryTransport[string]()
	nodeA := relay.NewWithTransport[string](transport, relay.WithOrigin("node-a"))
	nodeB := relay.NewWithTransport[string](transport, relay.WithOrigin("node-b"))
	t.Cleanup(func() {
		_ = nodeA.Close()
		_ = nodeB.Close()
	})
	waitFor(t, "transport receivers", func() bool { return transport.Receivers() == 2 })

	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	subB, err := nodeB.Subscribe(ctx, "counter")
	if err != nil {
		t.Fatalf("Subscribe() error = %v", err)
	}
	defer subB.Close()

	nodeA.Publish("counter", "one")
	if _, err := subB.NextEvent(ctx); err != nil {
		t.Fatalf("NextEvent() error = %v", err)
	}

	time.Sleep(50 * time.Millisecond)
	if got := nodeA.Cursor(); got != 1 {
		t.Fatalf("nodeA.Cursor() = %d, want 1; the echoed event was injected", got)
	}
}

func TestRelayPublishFromPreservesOrigin(t *testing.T) {
	t.Parallel()

	transport := relay.NewMemoryTransport[string]()
	nodeA := relay.NewWithTransport[string](transport, relay.WithOrigin("node-a"))
	node := relay.NewWithTransport[string](transport, relay.WithOrigin("node"))
	t.Cleanup(func() {
		_ = nodeA.Close()
		_ = node.Close()
	})
	waitFor(t, "transport receivers", func() bool { return transport.Receivers() == 2 })

	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	sub, err := node.Subscribe(ctx, "room.7")
	if err != nil {
		t.Fatalf("Subscribe() error = %v", err)
	}
	defer sub.Close()

	nodeA.PublishFrom("original", "room.7", "relayed")
	event, err := sub.NextEvent(ctx)
	if err != nil {
		t.Fatalf("NextEvent() error = %v", err)
	}
	if event.Origin != "original" || event.Value != "relayed" {
		t.Fatalf("event = %+v", event)
	}
}

func TestRelayInjectsRemoteEventsIntoHistory(t *testing.T) {
	t.Parallel()

	transport := relay.NewMemoryTransport[string]()
	nodeA := relay.NewWithTransport[string](transport, relay.WithOrigin("node-a"))
	nodeB := relay.NewWithTransport[string](transport, relay.WithHistory(8), relay.WithOrigin("node-b"))
	t.Cleanup(func() {
		_ = nodeA.Close()
		_ = nodeB.Close()
	})
	waitFor(t, "transport receivers", func() bool { return transport.Receivers() == 2 })

	nodeB.Publish("seed", "seed") // nodeB cursor 1
	waitFor(t, "seed at nodeA", func() bool { return nodeA.Cursor() == 1 })

	nodeA.Publish("room.7", "remote")
	waitFor(t, "remote at nodeB", func() bool { return nodeB.Cursor() == 2 })

	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	sub, err := nodeB.SubscribeFrom(ctx, "room.7", 1)
	if err != nil {
		t.Fatalf("SubscribeFrom() error = %v", err)
	}
	defer sub.Close()

	event, err := sub.NextEvent(ctx)
	if err != nil {
		t.Fatalf("NextEvent() error = %v", err)
	}
	if event.Cursor != 2 || event.Value != "remote" || event.Origin != "node-a" {
		t.Fatalf("replayed event = %+v", event)
	}
}

func TestRelayCloseIsIdempotent(t *testing.T) {
	t.Parallel()

	node := relay.NewWithTransport[int](relay.NewMemoryTransport[int]())
	if err := node.Close(); err != nil {
		t.Fatalf("first Close() error = %v", err)
	}
	if err := node.Close(); err != nil {
		t.Fatalf("second Close() error = %v", err)
	}
	if got := node.Publish("counter", 1); got != 1 {
		t.Fatalf("Publish() after Close cursor = %d, want local delivery", got)
	}
}

func TestValidSubjectAndPattern(t *testing.T) {
	t.Parallel()

	subjects := map[string]bool{
		"room.7":     true,
		"room.7.msg": true,
		"":           false,
		"*":          false,
		".room":      false,
		"room.":      false,
		"room..7":    false,
	}
	for subject, want := range subjects {
		if got := relay.ValidSubject(subject); got != want {
			t.Fatalf("ValidSubject(%q) = %v, want %v", subject, got, want)
		}
	}

	patterns := map[string]bool{
		"*":        true,
		"room.*":   true,
		"room.7":   true,
		"room*":    false,
		"room.7.*": true,
		"":         false,
	}
	for pattern, want := range patterns {
		if got := relay.ValidPattern(pattern); got != want {
			t.Fatalf("ValidPattern(%q) = %v, want %v", pattern, got, want)
		}
	}
}
