# Design

## Context

See `proposal.md`. The existing `relay.Relay[T]` owns cursors, bounded history,
subscriptions, coalescing, and replay. Every example publishes wake-up events
and re-reads its state, so the transport only has to carry `(subject, value,
origin)` between processes; it does not have to become a durable log.

## Goals / Non-Goals

**Goals:**

- One small contract that a Redis Streams, NATS, or Postgres adapter can
  implement later without changing the relay.
- A relay that forwards local publications and injects remote ones with the
  same cursor, history, coalescing, and replay rules.
- A real cross-process adapter that adds no dependency to the framework module.
- A runnable multi-instance chat-room example with a test that proves a
  message crosses the process boundary.

**Non-Goals:**

- Shipping Redis, NATS, or Postgres adapters. Each needs a server and a driver,
  and the roadmap treats them as optional.
- Durable replay. The relay's history stays in memory; the HTTP adapter is
  live-only and at-most-once.
- Exactly-once delivery. At-least-once transports can repeat an event, and
  consumers already apply full-fragment patches idempotently.
- Authentication or TLS policy for the hub endpoint. The handler is plain
  HTTP and an application mounts it behind its own middleware or proxy.

## Decisions

### Three-method transport contract

```go
type Transport[T any] interface {
    Publish(ctx context.Context, event Event[T]) error
    Receive(ctx context.Context, pattern string, deliver func(Event[T])) error
    Close() error
}
```

`Receive` blocks until the context is cancelled, the transport is closed, or a
non-recoverable error occurs, and calls `deliver` sequentially. Reconnection
belongs to the adapter so the relay stays unaware of network details. The
callback shape avoids a second subscription type and lets an adapter decode
directly into the relay's event type.

Alternative: `Subscribe` returning an iterator. Rejected because it duplicates
`Subscription` and forces every adapter to reimplement pending-value logic.

### Construction-time transport, not a generic option

`RelayOption` is non-generic, so `WithTransport[T]` cannot return one without
making every existing option generic and breaking inference. `NewWithTransport`
keeps `New` unchanged and types the transport once:

```go
hub := relay.NewWithTransport[int64](client, relay.WithHistory(256))
```

`WithOrigin` stays a normal option because it carries a string. A relay with a
transport and no explicit origin generates a random one.

### Origin stamping and echo suppression

Every locally published event carries the relay's origin. A transport may echo
an event back to its publisher, which is exactly what a fan-out transport or a
hub that streams to every subscriber does. The receiving relay drops events
whose origin equals its own, so a publisher never applies its own patch twice.

`PublishFrom(origin, subject, value)` stamps an explicit origin. The HTTP hub
uses it to preserve the original publisher's origin while publishing a
forwarded event into the hub relay, so the originating client can suppress the
echo and every other client accepts the event.

### Cursors stay relay-local

A transport event carries the publisher's cursor, but it is not meaningful in
another process. Injection assigns a fresh local cursor, records the event in
local history, and delivers it to local subscriptions. This keeps
`Last-Event-ID` consistent with the relay that a browser reconnects to, and it
makes remote events replayable within the receiving process's history window.

Consequence: cursor numbers are not comparable across processes. Ordering is
per subject, as delivered by the transport; no ordering is promised across
subjects or across processes.

### Forwarding is asynchronous and bounded

`Publish` must not block on a network, so a relay with a transport enqueues
into a fixed-size outbound queue and a goroutine calls `Transport.Publish`.
When the queue is full the event is dropped. That matches the existing
at-most-once, latest-value posture: a consumer that misses a wake-up re-reads
state on the next event or on reconnect. No public counter is added; the
transport contract documents the semantics instead.

`Receive` errors are retried after a short backoff until `Close`, because a
temporary hub outage should not permanently detach a node.

### In-memory transport

`MemoryTransport` keeps a set of pattern subscriptions with a bounded channel
per subscriber. `Publish` fans out without waiting; a full channel drops for
that subscriber. It exists for tests, for wiring two relays in one process, and
as the reference implementation of the contract. It is not a substitute for a
cross-process adapter.

### HTTP transport

One process is the hub; every other process is a node.

- `POST /publish` decodes `{subject, value, origin}`, validates the subject,
  and calls `PublishFrom(origin, subject, value)` on the hub relay.
- `GET /events?pattern=...` subscribes to the hub relay and streams each event
  as one SSE `data:` line with the same JSON shape. Pattern validation and
  subscription errors answer `400`.
- The client implements `Transport` by POSTing events and reading the SSE
  stream, reconnecting with a short delay until its context is cancelled or it
  is closed.

JSON keeps the wire format inspectable and works for any `T` that marshals.
`struct{}` wake-ups encode as `{}`. The hub handler is mounted under a prefix
by the application, so the adapter owns no routing or authentication policy.

Alternative: a symmetric peer-to-peer transport. Rejected because it needs
leader election or a full mesh for no benefit to the target use case, which is
several stateless nodes behind one shared hub.

### Why not Redis, NATS, or Postgres now

Each adapter needs a server to test, a driver in some module, and a decision
about durable cursors. The interface is the hard part; an adapter is mechanical
once a deployment asks for it. Shipping an untested adapter would be the
"half-generic subsystem against imagined requirements" the roadmap warns about.

### Example: chat-room in cluster mode

The chat room publishes `struct{}{}` and re-reads SQLite, so it is already
multi-instance ready once the subjects cross processes. `CHAT_HUB=1` mounts the
handler at `/relay/`; `CHAT_HUB_URL` builds a relay with an HTTP client
transport; `CHAT_ADDR` allows a second process on another port. The integration
test runs a hub app and a node app against one file-backed SQLite database and
asserts that a message posted through the hub reaches the node's live stream.

## Risks / Trade-offs

- **At-most-once and dropped wake-ups** → Consumers re-read state; the existing
  examples already treat a publish as a wake-up, not as the data.
- **No cross-process replay** → Documented; a node that was disconnected
  misses live events until it reconnects and its handlers re-render.
- **JSON encoding cost** → Acceptable for wake-up events; a high-rate payload
  transport should use a binary adapter.
- **One hub is a single point of failure** → Documented as the deployment
  shape; a durable adapter or a real broker replaces it without touching the
  relay.
- **Origin collisions** → Origins are random per relay; an application can set
  a stable unique one with `WithOrigin`.
