# Proposal

## Why

Whole responses are always written as identity bytes. `Ctx.HTML`, `Ctx.JSON`,
and `Ctx.Text` pay full wire cost even when the client advertises brotli, zstd,
or gzip, while only the SSE stream compresses. Roadmap item 6.1 is the highest
remaining wire-cost gap and is a required seam for streamed responses (6.2) and
live files (6.11).

## What Changes

- Add `stargo.Compress(opts...)`, an opt-in middleware that compresses whole
  responses with brotli, zstd, or gzip.
- Negotiate from `Accept-Encoding` with q-values, explicit `q=0` refusal, and
  the server preference `br`, then `zstd`, then `gzip`, matching the SSE path.
- Skip responses that must stay identity: `HEAD`, `1xx`/`204`/`304`/`206`,
  already encoded responses, `Cache-Control: no-transform`, non-allowlisted
  content types, and bodies below the minimum size.
- Set `Content-Encoding` and `Vary: Accept-Encoding`, drop `Content-Length`
  when compressing, and keep cache headers and `Content-Type` intact.
- Keep a response that starts uncompressed from switching mid-body when a
  handler flushes early.
- Add options for enablement, minimum size, content-type allowlist, gzip level,
  brotli quality, zstd level, and zstd window, with `STARGO_COMPRESSION` and
  `STARGO_COMPRESSION_MIN_SIZE` environment defaults that explicit options
  override.
- Move encoder construction and encoding header helpers into one internal seam
  shared with `sse`, so both paths agree on encodings and levels.
- Use the middleware in `examples/hello` and cover negotiation and skipping in
  tests.
- Update the README, package docs, and roadmap.

## Capabilities

### New Capabilities

- `response-compression`: negotiation, eligibility, headers, flushing, and
  configuration for whole-response compression.

### Modified Capabilities

None. The SSE stream keeps its existing behavior; only its encoder construction
moves behind a shared internal package.

## Impact

- New `compress.go` and tests in the root package; new `internal/compress`
  package.
- `sse/compression.go` and `sse/stream.go` adopt the shared encoder factory;
  SSE behavior and headers stay the same.
- `examples/hello` installs the middleware and gains a compressed-response test.
- `README.md`, `doc.go` if needed, and `ROADMAP.md` 6.1 and its order list.
