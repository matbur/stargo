# Design

## Negotiation

The supported list becomes `br`, `zstd`, `gzip`, ordered by server preference.
The shared `internal/encoding` selector already handles q-values, explicit
refusal, the wildcard, and the `x-gzip` alias, so nothing changes there. A tie
between equal qualities resolves to the earlier entry: brotli before zstd
before gzip. This matches the precompressed asset preference.

## Compressor seam

`zstd.Encoder` satisfies the same write, flush, and close interface as the
brotli and gzip writers. Each response owns one encoder for its lifetime, and
each event writes through it, flushes it, and then flushes the connection.

The encoder is created with `WithEncoderConcurrency(1)` and
`WithEncoderLevel(SpeedFastest)`. Concurrency above one allocates worker
buffers per stream, which is unacceptable when many SSE responses stay open.
A fixed `WithWindowSize` bounds memory and still captures the repeated patch
pattern within one page.

`zstd.NewWriter` can return an error while the other constructors cannot, so
`newCompressor` returns `(compressor, error)`. The fixed options make the error
unreachable, but the stream refuses to advertise an encoding it cannot produce.

## Dependency

`github.com/klauspost/compress` is pure Go and already the reference zstd
implementation in the Go ecosystem. Only the `zstd` subpackage is imported. It
becomes the third direct dependency of the framework module, and the example
modules pick it up indirectly.

## Risks

- zstd encoders allocate more memory than gzip. Per-stream concurrency of one
  and a bounded window keep the footprint predictable.
- Older clients may not accept zstd; negotiation simply falls back to brotli,
  gzip, or identity.
- The library error path is unreachable with fixed options, but the code keeps
  it explicit so a future option change cannot silently send identity bytes
  under a `Content-Encoding: zstd` header.
