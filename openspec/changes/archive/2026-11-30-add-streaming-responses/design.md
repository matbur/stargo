# Design

## Context

See `proposal.md` and the `streaming-responses` spec. `Ctx` keeps response state
under `Ctx.mu`: `started`, `complete`, `streamed`, and `status`.
`Ctx.respond`, `Ctx.Redirect`, and `Ctx.Stream` all check that state before
writing, and `Ctx.finish` sends `204` when a handler wrote nothing. Middleware
wraps the mux, so `Ctx.W` may be the compression writer, the debug buffer
writer, or a plain `http.ResponseWriter`. The SSE stream owns its own writer and
compression.

## Goals / Non-Goals

Goals:

- One progressive writer that shares the existing state checks with whole-body
  helpers.
- Flush through the writer chain so compression can see streamed chunks.
- Predictable abort behavior that never lets a truncated body look complete.

Non-goals:

- HTTP trailers, hijacking, and protocol switching.
- A second SSE implementation; `Ctx.Stream` stays the event-stream API.
- Automatic compression decisions; the writer only flushes what is already
  configured.

## Decisions

### API shape: `Ctx.StreamWriter`

`Ctx` gains `StreamWriter() *StreamWriter`. The name stays distinct from
`Ctx.Stream`, which opens Server-Sent Events, and from `Ctx.W`, which is the
raw writer. The method needs no error because the writer itself reports state
errors from operations.

`StreamWriter` implements:

- `Header() http.Header`
- `WriteHeader(status int) error`
- `Write(body []byte) (int, error)`
- `Flush() error`
- `Close() error`
- `Abort(cause error) error`
- `State() ResponseState`

Alternative: a `http.ResponseWriter`-compatible type. Rejected because
`http.ResponseWriter.WriteHeader` cannot report the framework state errors that
the response helpers already return.

### State model

`Ctx` gains `aborted` and `clientGone`. `ResponseState` is exported with
`ResponseIdle`, `ResponseStarted`, `ResponseComplete`, `ResponseAborted`, and
`ResponseClientGone`. `State` reports the terminal condition first:
aborted, then client gone, then complete, then started, then idle.

The writer serializes its operations with its own mutex and mutates `Ctx` state
under `Ctx.mu`. The handler owns the writer for one request, so the extra mutex
only prevents interleaved bytes if a handler shares it across goroutines.

### Start, write, and flush

`WriteHeader` validates the status range, forwards informational `1xx`
responses without changing state, and otherwise marks the response started once.
A second final `WriteHeader` returns `ErrResponseStarted`.

`Write` and `Flush` start the response with `200` when idle. `Flush` delegates
to `http.NewResponseController(Ctx.W).Flush()`, which walks `Unwrap` and uses
the compression writer's `FlushError`. A handler therefore gets one behavior
whether or not compression is registered: the current chunk leaves the server,
and compression either committed identity on the first small flush or encodes
every chunk from then on.

`Close` starts an idle response with `200`, marks it complete, and flushes.
Calling `Close` again is a no-op. `WriteHeader` after completion returns
`ErrResponseComplete`; `Write` after completion returns `ErrResponseComplete`
and writes nothing.

### Client gone

A `Write` or `Flush` error means the client is gone. The writer stores the
error as sticky, sets `clientGone`, and adds `request.client_left` to the
request span. Later writes return the same error. `Ctx.finish` also records the
attribute when the stream's context is cancelled, matching what `Ctx.Stream`
does.

### Abort

`Abort(cause)` marks the response aborted and returns an error for the handler
to return:

- Before the response started, it returns the cause, so the normal error
  mapping sends a status response.
- After the response started, it returns the cause; `Ctx.handleError` sees a
  started response and panics with `http.ErrAbortHandler`, which closes the
  connection without a terminal chunk.

`Ctx.finish` also aborts a started response whose handler ignored an abort and
returned `nil`, so a partial body cannot be framed as complete. A `nil` cause
becomes `ErrResponseAborted`. `Write` after abort returns `ErrResponseAborted`.

### Exported errors

`errResponseStarted` becomes the exported `ErrResponseStarted`, and
`ErrResponseComplete` and `ErrResponseAborted` join it. The message strings stay
unchanged. Whole-body helpers and the SSE stream use the same started error.

### HEAD and length

`net/http` already discards body bytes for `HEAD` requests and frames chunked
responses when no length is known. The writer does not synthesize a length; a
handler that knows the size sets `Content-Length` before the first write. A
handler that sets a shorter length than it writes is subject to the standard
library's truncation behavior, which the tests document rather than duplicate.

### Compression interaction

No new compression code is needed. Every flush reaches the middleware's
`compressionWriter.FlushError`, which commits identity below the minimum size
or starts the encoder and flushes it. The writer never bypasses `Ctx.W` with a
raw `Flusher` assertion, so the chain stays intact.

## Risks / Trade-offs

- **Abort depends on returning the error** → `Ctx.finish` also aborts a started
  response marked aborted, so an ignored return cannot frame a partial body as
  complete.
- **Flush adds latency on every call** → the handler chooses when to flush; a
  buffered handler can call `Write` only.
- **Chunked framing changes cache behavior** → streamed responses have unknown
  length by definition; handlers that need a length set it before writing.
- **Compression buffers up to the minimum size** → the first small flush
  commits identity, which the spec records as the expected behavior.

## Migration Plan

Additive. Existing handlers and helpers are unchanged. A handler opts in by
calling `Ctx.StreamWriter` and committing to the writer for the rest of the
request.

## Open Questions

None.
