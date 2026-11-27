package httptransport

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"

	"github.com/matbur/stargo/relay"
)

// Handler returns the hub endpoint. It publishes accepted events into hub and
// streams matching events to subscribers.
//
// The returned handler serves POST /publish and GET /events. An application
// that already owns a mux can mount PublishHandler and EventsHandler under its
// own method-aware patterns instead.
func Handler[T any](hub *relay.Relay[T]) http.Handler {
	mux := http.NewServeMux()
	mux.Handle("POST "+publishPath, PublishHandler(hub))
	mux.Handle("GET "+eventsPath, EventsHandler(hub))
	return mux
}

// PublishHandler returns the handler for POST publications.
func PublishHandler[T any](hub *relay.Relay[T]) http.Handler {
	if hub == nil {
		panic("httptransport: nil hub")
	}
	return publish(hub)
}

// EventsHandler returns the handler that streams matching events as
// Server-Sent Events.
func EventsHandler[T any](hub *relay.Relay[T]) http.Handler {
	if hub == nil {
		panic("httptransport: nil hub")
	}
	return events(hub)
}

func publish[T any](hub *relay.Relay[T]) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		body := http.MaxBytesReader(w, r.Body, maxPublishBody)
		var event wireEvent[T]
		if err := json.NewDecoder(body).Decode(&event); err != nil {
			http.Error(w, "invalid event", http.StatusBadRequest)
			return
		}
		if !relay.ValidSubject(event.Subject) {
			http.Error(w, "invalid subject", http.StatusBadRequest)
			return
		}
		hub.PublishFrom(event.Origin, event.Subject, event.Value)
		w.WriteHeader(http.StatusNoContent)
	}
}

func events[T any](hub *relay.Relay[T]) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		pattern := r.URL.Query().Get("pattern")
		if pattern == "" {
			pattern = "*"
		}
		if !relay.ValidPattern(pattern) {
			http.Error(w, "invalid pattern", http.StatusBadRequest)
			return
		}

		flusher := http.NewResponseController(w)

		subscription, err := hub.Subscribe(r.Context(), pattern)
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		defer subscription.Close()

		header := w.Header()
		header.Set("Content-Type", "text/event-stream")
		header.Set("Cache-Control", "no-cache")
		header.Set("Connection", "keep-alive")
		header.Set("X-Accel-Buffering", "no")
		w.WriteHeader(http.StatusOK)
		if _, err := io.WriteString(w, ": connected\n\n"); err != nil {
			return
		}
		if err := flusher.Flush(); err != nil {
			return
		}

		for {
			event, err := subscription.NextEvent(r.Context())
			if err != nil {
				return
			}
			payload, err := encode(event)
			if err != nil {
				return
			}
			if _, err := fmt.Fprintf(w, "data: %s\n\n", payload); err != nil {
				return
			}
			if err := flusher.Flush(); err != nil {
				return
			}
		}
	}
}
