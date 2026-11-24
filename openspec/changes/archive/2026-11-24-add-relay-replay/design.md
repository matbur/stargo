# Design

## Goal

A browser that reconnects can ask the server "what did I miss since event N"
and receive the gap before the live stream continues, without the relay
becoming a message broker.

## Cursor model: one sequence, one buffer

Every publish takes the next value of a single relay-wide counter, so cursors
are comparable across subjects. History is one ring buffer of the newest
`Event[T]` values, not one buffer per subject:

- A pattern such as `room.7.*` can span subjects, and a single sequence makes
  "after cursor N, matching this pattern" a simple scan.
- Per-subject buffers would need per-subject cursors and a rule for combining
  eviction across the subjects of a pattern, for no benefit at this scale.
- Memory is bounded by one configured count instead of `subjects × depth`.

History is disabled by default, so existing behavior and memory are unchanged.
`relay.New[T](relay.WithHistory(n))` opts in.

## API

```go
type Event[T any] struct {
    Cursor  uint64
    Subject string
    Value   T
}

func (e Event[T]) ID() string // decimal cursor

func New[T any](opts ...RelayOption) *Relay[T]
func WithHistory(size int) RelayOption
func (r *Relay[T]) Publish(subject string, value T) uint64
func (r *Relay[T]) SubscribeFrom(ctx context.Context, pattern string, after uint64, opts ...Option) (*Subscription[T], error)
func (s *Subscription[T]) NextEvent(ctx context.Context) (Event[T], error)
func (r *Relay[T]) Cursor() uint64

var ErrHistoryEvicted = errors.New("relay: replay cursor evicted")
```

- `Publish` now returns the cursor. In Go, discarding a return value in a call
  statement is legal, so every existing `hub.Publish(...)` call compiles as is.
  A cursor is assigned even when history is disabled, so event ids stay
  monotonic for live-only streams.
- `NextEvent` delivers replayed events first, then live values, and exposes the
  cursor. `Next` becomes a thin wrapper that discards the cursor, keeping the
  existing loop shape valid.
- `Cursor` returns the newest assigned cursor, useful for stamping an initial
  full render.

## Subscription internals

`Subscription` gains `replay []Event[T]`, and `pending` changes from
`map[string]T` to `map[string]Event[T]` so a live value carries its cursor.
`MaxSize` and `Dropped` still govern only live pending subjects; replay length
is bounded by the history size.

`NextEvent` drains `replay` first in order, then `pending` in publication order,
then blocks on the existing wake channel. Replay is deliberately not
coalesced: the gap is history, not current state, and dropping entries would
reintroduce the bug this change fixes. Consumers that patch full fragments stay
idempotent when a replayed value is followed by the same live value.

## Resume flow

`SubscribeFrom` takes the relay lock once, so registration and the history
snapshot cannot interleave with a publish:

1. `after == 0`: no replay, register live.
2. `after >= Cursor()`: no replay (fresh, already current, or a foreign cursor
   ahead of this relay); register live.
3. History disabled: return `ErrHistoryEvicted`.
4. Oldest retained cursor `> after+1`: entries were dropped; return
   `ErrHistoryEvicted` and register nothing.
5. Otherwise queue matching retained events with `cursor > after`, register
   live, return the subscription.

Because a publish either lands before the lock (in the snapshot) or after
registration (live), a value cannot be lost in the handover. It can be repeated
only when a replayed subject also had a live value published during the gap,
which the idempotence rule covers.

Eviction is an error, not a silent partial replay: a handler that silently
patches a truncated gap believes the client is caught up while it is not. The
documented recovery is a full render followed by a live subscription, which is
safe because the examples patch whole fragments.

## SSE side

`LastEventID` parses the header with `strconv.ParseUint` and rejects `0`,
negative, and unparsable values, returning `(0, false)`. The handler passes the
result to `SubscribeFrom` and stamps each patch with
`sse.WithEventID(event.ID())`. The initial full render carries no id, so a
reconnect keeps the browser's stored cursor until a replayed or live event
advances it.

Cursor parsing lives in `sse` because it reads an HTTP header, and the cursor
stays a plain `uint64` so `relay` does not need to import `net/http`.

## Example

`examples/chat-room` creates its relay with `WithHistory(256)`, sends the
`Last-Event-ID` cursor on room and lobby live routes, and resumes with
`SubscribeFrom`. On `ErrHistoryEvicted` the handler subscribes live and sends
the current view, which is what it already does for a fresh connection.

## Out of scope

Cross-process transports, durable storage, `Last-Event-ID` mapping for patches
that are not relay-driven, and deduplication of repeated patches stay out;
roadmap 5.5 lists them under `add-relay-transports`.
