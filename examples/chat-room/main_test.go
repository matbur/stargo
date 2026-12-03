package main

import (
	"context"
	"net/http"
	"path/filepath"
	"testing"

	"github.com/matbur/stargo"
	"github.com/matbur/stargo/examples/chat-room/app/config"
	chatdb "github.com/matbur/stargo/examples/chat-room/app/db"
	"github.com/matbur/stargo/examples/chat-room/app/features/room"
	"github.com/matbur/stargo/relay"
	stargotest "github.com/matbur/stargo/testing"
)

func TestStartupWiring(t *testing.T) {
	t.Parallel()

	database, err := chatdb.Open(":memory:")
	if err != nil {
		t.Fatalf("Open() error = %v", err)
	}
	t.Cleanup(func() { _ = database.Close() })

	if err := database.ApplySchema(room.Schema); err != nil {
		t.Fatalf("ApplySchema() error = %v", err)
	}

	application := newApp(database, relay.New[struct{}](relay.WithHistory(256)), stargo.WithTracer(nil))
	t.Cleanup(func() { _ = application.Close() })

	client := stargotest.NewClient(t, application, stargotest.WithoutRedirects())
	client.Get("/").
		AssertStatus(http.StatusOK).
		AssertContains("No rooms yet")
	client.Get("/rooms/nope").
		AssertStatus(http.StatusFound)
}

func TestRelayHistorySurvivesRestart(t *testing.T) {
	t.Parallel()

	dsn := filepath.Join(t.TempDir(), "chat.db") + "?_pragma=busy_timeout(5000)"
	cfg := config.Config{DBPath: dsn, RelayScope: "test"}

	firstDatabase, err := chatdb.Open(dsn)
	if err != nil {
		t.Fatalf("Open() error = %v", err)
	}
	first, err := newRelay(context.Background(), cfg, firstDatabase)
	if err != nil {
		t.Fatalf("newRelay() error = %v", err)
	}
	first.Publish("room.1.message", struct{}{})
	first.Publish("room.1.typing", struct{}{})
	if err := firstDatabase.Close(); err != nil {
		t.Fatalf("Close() error = %v", err)
	}

	secondDatabase, err := chatdb.Open(dsn)
	if err != nil {
		t.Fatalf("Open() after restart error = %v", err)
	}
	t.Cleanup(func() { _ = secondDatabase.Close() })
	second, err := newRelay(context.Background(), cfg, secondDatabase)
	if err != nil {
		t.Fatalf("newRelay() after restart error = %v", err)
	}
	t.Cleanup(func() { _ = second.Close() })

	if got := second.Cursor(); got != 2 {
		t.Fatalf("Cursor() after restart = %d, want 2", got)
	}
	sub, err := second.SubscribeFrom(context.Background(), "room.1.*", 1)
	if err != nil {
		t.Fatalf("SubscribeFrom() error = %v", err)
	}
	t.Cleanup(sub.Close)
	event, err := sub.NextEvent(context.Background())
	if err != nil {
		t.Fatalf("NextEvent() error = %v", err)
	}
	if event.Subject != "room.1.typing" || event.Cursor != 2 {
		t.Fatalf("replayed event = %q at %d, want room.1.typing at 2", event.Subject, event.Cursor)
	}
}
