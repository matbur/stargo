# Design

## Context

`Ctx.respond` writes the header and one body through `Ctx.W`. Middleware wraps
the mux, so a writer installed by middleware is the `Ctx.W` every handler sees.
`sse.Stream` already negotiates and compresses its own events, so the new layer
must not touch event streams. The testing and debug packages both wrap the
response writer, and the debug overlay buffers complete HTML responses.

## Approach

`stargo.Compress(opts...)` returns a `Middleware`. Its writer holds the
response until it can decide between identity and a selected encoder:

- `WriteHeader` records the status and checks eligibility from the method,
  status, `Content-Type`, `Content-Encoding`, and `Cache-Control`. Ineligible
  responses switch to pass-through immediately.
- `Write` buffers while the body is below the minimum size, then starts the
  encoder and drains the buffer through it.
- `Flush` commits an identity response when the buffer is below the minimum
  size, so a response never switches encoding after the first byte leaves. If
  compression already started, it flushes the encoder instead.
- After the handler returns, the middleware compresses a buffered eligible body
  or writes it identity.

The writer exposes `Header`, `Write`, `WriteHeader`, `Flush`, `FlushError`, and
`Unwrap`; it does not embed the underlying writer, so `Hijack` is not exposed
while a response is buffered. `Unwrap` returns nil while buffering and the
underlying writer in pass-through mode, so `http.ResponseController` cannot
commit a half-written buffered response. `text/event-stream` switches to
pass-through at `WriteHeader`, before `sse.Stream` writes, so stream flushing
and SSE compression keep working.

## Shared encoder seam

A new `internal/compress` package owns encoder construction, the
`Writer` interface (`Write`, `Flush`, `Close`), `Vary` handling, and the
`no-transform` directive check. `sse` keeps its `WithRequest` option,
negotiation list, and no-cache handling, and calls the shared factory with the
stream defaults. The root middleware calls the same factory with its configured
levels. This keeps one implementation of encoding names and encoder options.

## Eligibility and headers

The default content-type allowlist covers `text/*`, JSON, JavaScript, XML, SVG,
and WebAssembly. `text/event-stream` is always excluded even though it is a
text type. A configured allowlist replaces the default and supports exact media
types and a trailing `/*`. Media types are parsed before matching, so parameters
such as `charset` do not defeat the match.

A compressed response sets `Content-Encoding`, adds one `Vary` token, and
deletes `Content-Length`. An identity response leaves the header map untouched.

## Configuration

Options are `CompressionEnabled`, `CompressionMinSize`, `CompressionTypes`,
`CompressionGzipLevel`, `CompressionBrotliQuality`, `CompressionZstdLevel`, and
`CompressionZstdWindow`. Levels are clamped to the encoder range at construction
time; encoder creation at request time therefore cannot fail on configuration.

`STARGO_COMPRESSION` follows the `STARGO_DEBUG` convention: `1`, `true`, and
`on` enable; `0`, `false`, and `off` disable; anything else leaves the default,
which is enabled once the middleware is registered. Explicit enablement wins.
`STARGO_COMPRESSION_MIN_SIZE` accepts a positive byte count.

## Ordering

Compression must be registered before a middleware that buffers the final body,
such as the debug inspector, because the outer layer must see the finished
body. The example registers it first. SSE is unaffected because the stream
handles its own encoding.

## Alternatives considered

- **Compress at `Ctx.respond` only**: misses `http.Handler` routes, custom 404
  pages, and middleware-generated responses.
- **Decide from the first write without buffering**: cannot honor a minimum
  size or inspect the complete header set, and would compress tiny responses.
- **Compress from the SSE stream writer too**: the stream already does it and
  would double-encode.
