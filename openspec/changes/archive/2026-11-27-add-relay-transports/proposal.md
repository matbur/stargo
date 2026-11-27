# Proposal

## Why

Roadmap item 5.5 is the last open entry: the relay is process-local, so two
instances behind a load balancer cannot see each other's events. A user on
instance A never receives a patch published on instance B, and replay does not
survive a restart. The chat-room example already wakes handlers with
`relay.Publish(subject, struct{}{})` and re-reads the database, so carrying the
same subjects between processes is enough to make it multi-instance.

The roadmap asks for a transport interface with the in-memory relay as the
default plus optional adapters. It also warns against a half-generic subsystem
built for imagined requirements. The change therefore ships the seam, a
dependency-free in-memory adapter for tests and same-process fan-out, and one
real cross-process adapter over HTTP instead of pulling Redis, NATS, or a
database driver into the framework module.

## What Changes

- Add `relay.Transport[T]`, a three-method contract for publishing an event,
  receiving events matching a pattern, and closing.
- Add `relay.NewWithTransport` plus `relay.WithOrigin`; a relay forwards local
  publications through the transport and injects remote events into its own
  cursors, history, and subscriptions.
- Add origin stamping and echo suppression so a publisher never receives its
  own event back as a second local delivery.
- Add `relay.PublishFrom` for transports that relay an event on behalf of
  another process, and export `relay.ValidSubject` and `relay.ValidPattern` so
  adapters validate untrusted input with the same rules as the relay.
- Add `relay.MemoryTransport`, a bounded in-process fan-out implementing the
  contract, for tests and for connecting relays without a network.
- Add `relay.Close`, which stops the transport goroutines and closes the
  transport.
- Add `relay/httptransport`: a hub handler that accepts `POST /publish` and
  streams `GET /events` as SSE, and a client that implements `Transport` over
  those endpoints using JSON and the standard library.
- Run the chat-room example in cluster mode: `CHAT_HUB=1` mounts the hub
  handler, `CHAT_HUB_URL` connects a node to it, and `CHAT_ADDR` lets nodes
  listen on different ports against one SQLite file.
- Update the relay spec, README, package docs, chat-room README, and roadmap.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `relay`: gains a transport seam, origin-stamped events with echo
  suppression, an in-memory adapter, an HTTP adapter, and explicit delivery
  and lifecycle semantics for cross-process publication.

## Impact

- New `relay/transport.go` and `relay/transport_test.go`.
- `relay/relay.go`, `relay/doc.go`, and relay tests for construction, origin,
  injection, and close.
- New `relay/httptransport/` package with a hub handler, a client transport,
  and tests over `httptest`.
- `examples/chat-room`: configuration, wiring, README, and a two-instance
  integration test.
- `README.md` and `ROADMAP.md`.
- No new framework dependency; the HTTP adapter uses the standard library.
