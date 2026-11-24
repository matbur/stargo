# Tasks

## 1. Relay cursors and history

- [x] 1.1 Add `Event[T]` with `Cursor`, `Subject`, `Value`, and `ID()`, and
      change `Publish` to return the assigned cursor.
- [x] 1.2 Add `RelayOption`, `WithHistory`, and the bounded ring buffer, so a
      relay retains the newest events in publication order only when enabled.
- [x] 1.3 Add `Cursor()` returning the newest assigned cursor.

## 2. Subscription replay

- [x] 2.1 Change pending values to carry a cursor and add the replay queue.
- [x] 2.2 Add `NextEvent`, keep `Next` as a wrapper, and drain replay before
      live values without coalescing replay entries.
- [x] 2.3 Add `SubscribeFrom` with the atomic snapshot-and-register flow,
      `ErrHistoryEvicted`, the cursor `0` and ahead-of-head cases, and pattern
      filtering.

## 3. SSE resume cursor

- [x] 3.1 Add `sse.LastEventID` parsing `Last-Event-ID` as a positive decimal
      cursor and returning `(0, false)` for absent or malformed input.

## 4. Tests

- [x] 4.1 Test cursor assignment and the `ID()` string form.
- [x] 4.2 Test replay order, pattern filtering, `0`, current, and
      ahead-of-head cursors, and that live values still coalesce.
- [x] 4.3 Test `ErrHistoryEvicted` for evicted cursors and disabled history,
      and that no subscription is registered.
- [x] 4.4 Test that a publish racing a resume is delivered exactly once.
- [x] 4.5 Test `LastEventID` for present, absent, empty, zero, negative, and
      non-numeric values.
- [x] 4.6 Run `go test ./relay/... ./sse/...` and the same with `-race`.

## 5. Example

- [x] 5.1 Create the chat-room relay with `relay.WithHistory(256)`.
- [x] 5.2 Resume the room and lobby live streams from `Last-Event-ID`, stamp
      patches with the event id, and fall back to a live subscription plus a
      full render on `ErrHistoryEvicted`.
- [x] 5.3 Add a live test that reconnects with `Last-Event-ID` and receives the
      missed event.
- [x] 5.4 Update `examples/chat-room/README.md`.

## 6. Documentation

- [x] 6.1 Document replay and resume in `relay/doc.go`, `sse/doc.go`, and
      `README.md`, including the idempotence rule.
- [x] 6.2 Update `ROADMAP.md`: mark replay done and keep transports as the
      remaining part of 5.5.

## 7. Validation

- [x] 7.1 Run `go vet ./...`, `go test ./...`, `go test -race ./...`, and the
      chat-room example checks in its README.
- [x] 7.2 Run `openspec validate add-relay-replay`.
