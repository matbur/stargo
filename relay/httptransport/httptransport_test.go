package httptransport_test

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/matbur/stargo/relay"
	"github.com/matbur/stargo/relay/httptransport"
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

func TestRelaysRoundTripOverHTTP(t *testing.T) {
	t.Parallel()

	hub := relay.New[string]()
	server := httptest.NewServer(httptransport.Handler(hub))
	t.Cleanup(server.Close)

	nodeA := relay.NewWithTransport[string](
		httptransport.NewClient[string](server.URL), relay.WithOrigin("node-a"))
	nodeB := relay.NewWithTransport[string](
		httptransport.NewClient[string](server.URL), relay.WithOrigin("node-b"))
	t.Cleanup(func() {
		_ = nodeA.Close()
		_ = nodeB.Close()
	})
	waitFor(t, "two hub subscriptions", func() bool { return hub.Subscriptions() == 2 })

	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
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
		t.Fatalf("nodeB received cursor = %d, want local cursor 1", event.Cursor)
	}

	time.Sleep(50 * time.Millisecond)
	if got := nodeA.Cursor(); got != 1 {
		t.Fatalf("nodeA.Cursor() = %d, want 1; the echo was injected", got)
	}
}

func TestClientFiltersByPattern(t *testing.T) {
	t.Parallel()

	hub := relay.New[string]()
	server := httptest.NewServer(httptransport.Handler(hub))
	t.Cleanup(server.Close)

	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	client := httptransport.NewClient[string](server.URL)
	t.Cleanup(func() { _ = client.Close() })

	events := make(chan relay.Event[string], 4)
	go func() {
		_ = client.Receive(ctx, "room.1", func(event relay.Event[string]) { events <- event })
	}()
	waitFor(t, "subscription", func() bool { return len(hub.Subjects()) == 1 })

	hub.Publish("room.1", "in")
	hub.Publish("room.2", "out")

	select {
	case event := <-events:
		if event.Subject != "room.1" || event.Value != "in" {
			t.Fatalf("event = %+v", event)
		}
	case <-time.After(time.Second):
		t.Fatal("matching event was not delivered")
	}
	select {
	case event := <-events:
		t.Fatalf("unexpected event %+v", event)
	case <-time.After(100 * time.Millisecond):
	}
}

func TestClientCloseStopsReceive(t *testing.T) {
	t.Parallel()

	hub := relay.New[int]()
	server := httptest.NewServer(httptransport.Handler(hub))
	t.Cleanup(server.Close)

	client := httptransport.NewClient[int](server.URL)
	done := make(chan error, 1)
	go func() {
		done <- client.Receive(context.Background(), "*", func(relay.Event[int]) {})
	}()
	waitFor(t, "subscription", func() bool { return len(hub.Subjects()) == 1 })

	if err := client.Close(); err != nil {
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
	if err := client.Publish(context.Background(), relay.Event[int]{Subject: "x"}); !errors.Is(err, relay.ErrTransportClosed) {
		t.Fatalf("Publish() after Close error = %v", err)
	}
}

func TestHandlerRejectsInvalidRequests(t *testing.T) {
	t.Parallel()

	hub := relay.New[string]()
	server := httptest.NewServer(httptransport.Handler(hub))
	t.Cleanup(server.Close)

	tests := []struct {
		name   string
		method string
		target string
		body   string
	}{
		{"malformed", http.MethodPost, "/publish", "{"},
		{"invalid subject", http.MethodPost, "/publish", `{"subject":"room..7","value":"x"}`},
		{"empty subject", http.MethodPost, "/publish", `{"subject":"","value":"x"}`},
		{"invalid pattern", http.MethodGet, "/events?pattern=" + url.QueryEscape("room*"), ""},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			request, err := http.NewRequest(test.method, server.URL+test.target, strings.NewReader(test.body))
			if err != nil {
				t.Fatal(err)
			}
			if test.body != "" {
				request.Header.Set("Content-Type", "application/json")
			}
			response, err := http.DefaultClient.Do(request)
			if err != nil {
				t.Fatalf("Do() error = %v", err)
			}
			defer response.Body.Close()
			if response.StatusCode != http.StatusBadRequest {
				t.Fatalf("status = %d, want 400", response.StatusCode)
			}
		})
	}

	if got := hub.Cursor(); got != 0 {
		t.Fatalf("hub.Cursor() = %d, want 0 after rejected requests", got)
	}
}
