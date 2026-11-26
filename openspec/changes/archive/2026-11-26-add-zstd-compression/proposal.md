# Proposal

## Why

SSE compression supports brotli and gzip. Roadmap item 5.2 lists gzip, zstd,
and brotli, so zstd is the last missing encoding. zstd compresses repeated HTML
and JSON patches better than gzip at comparable CPU cost, and current browsers
advertise it in `Accept-Encoding`.

## What Changes

- Negotiate `zstd` next to `br` and `gzip`, with the server preference `br`,
  then `zstd`, then `gzip`, matching static assets.
- Add a zstd compressor through the existing compressor seam, bounded to one
  encoder concurrency and a fixed streaming window per response.
- Keep the safety rules, `Content-Encoding`, `Vary`, and per-event flush
  behaviour unchanged.
- Add `github.com/klauspost/compress` as a direct dependency and update the
  example modules.
- Demonstrate zstd negotiation in the chat-room example.
- Update the SSE spec, README, package docs, and roadmap.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `sse-streams`: stream compression now covers brotli, zstd, and gzip with
  q-value negotiation and a documented server preference.

## Impact

- `sse/compression.go`, `sse/stream.go`, compression tests, and package docs.
- `go.mod`, `go.sum`, and the example module `go.mod`/`go.sum` files.
- `examples/chat-room` gains a negotiation test.
- `README.md`, `examples/chat-room/README.md`, and `ROADMAP.md`.
