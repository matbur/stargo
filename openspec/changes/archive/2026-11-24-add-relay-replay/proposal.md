# Proposal

## Why

A live page that reconnects after a dropped connection misses every patch the
relay published while it was away: the relay keeps no history and the SSE path
ignores `Last-Event-ID`, even though `sse.WithEventID` can already stamp an
event id. This closes the replay part of roadmap section 5.5, so a reconnecting
browser can catch up instead of rendering stale state until the next change.

## What Changes

- Give every published value a monotonically increasing cursor and let
  `Publish` return it. Existing statement calls keep working.
- Add opt-in, bounded relay history (`relay.WithHistory`) retaining the most
  recent published events in publication order across subjects.
- Add `relay.SubscribeFrom`, which registers a subscription and replays the
  retained events matching its pattern that were published after a cursor,
  before handing over to live delivery.
- Add `relay.Event[T]` carrying cursor, subject, and value, exposed through
  `Subscription.NextEvent` and a stable string form for event ids.
- Report an evicted cursor with `relay.ErrHistoryEvicted` so the caller can send
  a full render and continue live.
- Add `sse.LastEventID` to parse the request's `Last-Event-ID` header into a
  relay cursor.
- Resume in `examples/chat-room`: keep history in the relay, stamp patches with
  the event id, and resume from `Last-Event-ID` on reconnect.
- Document the replay rules, the eviction fallback, and the idempotence
  requirement in README, package docs, and ROADMAP.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `relay`: adds cursors, optional bounded history, resuming subscriptions, and
  narrows the "no replay" statement to a process-local, non-durable scope.
- `sse-streams`: adds parsing of the `Last-Event-ID` request header as a relay
  cursor.

## Impact

- `relay/relay.go`, `relay/doc.go`, and new relay tests. `Publish` gains a
  return value, which is source-compatible for statement calls.
- `sse/resume.go` (new), `sse/doc.go`, and an SSE test; no change to event
  encoding.
- `examples/chat-room` main wiring, lobby and room live handlers, a reconnect
  test, and its README.
- `README.md` and `ROADMAP.md`.
- No new dependency, no cross-process transport, and no durability.
