# Proposal

## Why

`Ctx` renders complete bodies only: `Ctx.HTML` buffers a gomponents tree and
writes it in one call. A page that waits on a slow query cannot send its
above-the-fold markup first, and a handler cannot stream a generated or
file-like response outside Server-Sent Events. Roadmap item 6.2 is the next
P0 parity gap and the last piece needed before progressive rendering and
compressed chunked responses can ship.

## What Changes

- Add a streaming response writer on `Ctx` with `WriteHeader`, `Write`,
  `Flush`, `Close`, and `Abort`, so a handler controls the response
  progressively.
- Track observable states: idle, started, complete, aborted, and client gone.
  A failed write marks the request as client gone and reaches the request span.
- Define ordering rules: a write implicitly starts `200`, a second complete
  response returns an error, and an abort after headers closes the connection
  instead of appending an error body.
- Support `HEAD`, a known `Content-Length` set before the first write, and
  chunked delivery when the length is unknown.
- Flush through `http.ResponseController` so the existing compression
  middleware compresses and flushes streamed chunks per call.
- Use the streaming writer in `examples/hello` with a progressive status page
  and cover it with tests.
- Update the README and the roadmap.

## Capabilities

### New Capabilities

- `streaming-responses`: progressive response writing, state transitions,
  flush and abort rules, and interaction with `HEAD` and compression.

### Modified Capabilities

- `http-app`: the response-helper requirement gains the streaming writer next
  to the existing whole-body and SSE helpers.

## Impact

- New `response_writer.go` and `response_writer_test.go` in the root package.
- `ctx.go` and `errors.go` gain shared response-state handling and exported
  state errors.
- `examples/hello` gains a progressive route and a test.
- `README.md` and `ROADMAP.md` 6.2 and its order list.
