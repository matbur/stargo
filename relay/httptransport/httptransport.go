// Package httptransport carries relay events between processes over HTTP.
//
// One process is the hub. It mounts Handler, which accepts publications and
// streams matching events as Server-Sent Events. Every other process builds a
// Client and passes it to relay.NewWithTransport:
//
//	hubApp.HandleHTTP("POST /relay/publish", httptransport.PublishHandler(hub))
//	hubApp.HandleHTTP("GET /relay/events", httptransport.EventsHandler(hub))
//	node := relay.NewWithTransport[struct{}](httptransport.NewClient[struct{}](hubURL))
//
// The handler is plain HTTP with no authentication or TLS policy. Mount it
// behind the application's middleware or a reverse proxy.
//
// Delivery is live and at most once. Events published while a node is
// disconnected are lost, and a hub restart drops the stream. A consumer that
// needs current state re-reads it on the next event or on reconnect. Cursors
// stay relay-local; the hub does not provide cross-process replay.
package httptransport

import (
	"encoding/json"

	"github.com/matbur/stargo/relay"
)

const (
	publishPath = "/publish"
	eventsPath  = "/events"

	maxPublishBody = 1 << 20
	maxEventSize   = 1 << 20
)

// wireEvent is the JSON shape on the wire.
type wireEvent[T any] struct {
	Subject string `json:"subject"`
	Value   T      `json:"value"`
	Origin  string `json:"origin,omitempty"`
}

func encode[T any](event relay.Event[T]) ([]byte, error) {
	return json.Marshal(wireEvent[T]{
		Subject: event.Subject,
		Value:   event.Value,
		Origin:  event.Origin,
	})
}
