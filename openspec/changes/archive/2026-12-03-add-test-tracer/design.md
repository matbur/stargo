# Design

## Context

See `proposal.md` for motivation.
The current `trace` package owns an unexported `sink` interface and an unexported
`record` type.
`trace.Destination` exposes NDJSON, but the writer batches on a goroutine and
only flushes on a batch size or interval, so a test cannot query a span
deterministically right after a request.
The framework currently adopts incoming `traceparent` and can inject outgoing
request headers, but it does not write a `traceparent` response header.
This change corrects that gap because the response link depends on it.

## Goals / Non-Goals

**Goals:**

- Record finished spans synchronously for tests without touching the production
  writer or exporter paths.
- Keep the test API close to the exported NDJSON record so tests assert the same
  values that production writes.
- Make a missing span a clear test failure, not a zero value that silently
  passes an assertion.
- Provide a deterministic response-to-span link through W3C identifiers.

**Non-Goals:**

- A live span view, a span tree renderer, or sampling controls in the test
  helper.
- Replacing `trace.Destination` for production NDJSON output.
- Asserting spans that were sampled out, never ended, or never exported.
- Virtual time and a wire-level client; those remain separate roadmap items.

## Decisions

### A synchronous collector is a `trace` sink

Add `trace.Collector` implementing the existing private `sink` interface.
Its `enqueue` appends a copied `SpanRecord` under a mutex and never blocks,
queues, or drops; `close` marks it closed and `dropped` stays zero.
Add `trace.Collect(*Collector)` as an option and include collectors in the
default-destination check, so `trace.New(trace.Collect(c))` does not also open
`trace.ndjson`.

Alternative: parse `trace.Destination` NDJSON in the test helper.
Rejected because the writer is asynchronous, so queries need polling, and tests
would parse and decode what the collector can hand over directly.

Alternative: export the private `record` type and append it to `Tracer.sinks`
from `testing`.
Rejected because `sinks` stays private and a test helper must not edit tracer
internals.

### `SpanRecord` is an immutable copy

The collector exposes `trace.SpanRecord` and `trace.SpanEvent` values that mirror
the NDJSON fields.
`Records` deep-copies attribute maps and event slices before returning them, so
a test cannot mutate collector state and a later assertion sees a stable value.
This keeps the NDJSON shape and the collector shape aligned without exporting
the internal event type.

### Test tracer lookups wait briefly

`Span`, `FindSpan`, and the response link poll the collector until the expected
span appears or a configurable timeout expires.
The default timeout is one second, enough for a request goroutine to run its
deferred `End` after the client has read the response.
The timeout only affects a failing lookup; a present span returns immediately.
`WithSpanWait` shortens it in failure-path tests.

Alternative: require the caller to close the tracer before querying.
Rejected because closing stops the tracer and makes multi-request tests
impossible.

### Missing spans fail through `TB`

`Span` and `FindSpan` call `Fatalf` with the lookup key and the number of
recorded spans.
They do not return an empty record, because an empty record would let an
attribute assertion pass when the span never existed.
`HasEvent` and `HasAttribute` remain boolean queries over an already found span.

### Response context comes from the response header

Every request-span path writes `traceparent` with `trace.Inject` before the
handler runs: matched handlers, unmatched requests, and custom error handlers.
The test helper parses that header with `trace.ExtractContext` and matches the
full trace id plus the low eight bytes of the span id, which is the W3C form.
The matching rule is documented because NDJSON keeps the full UUID span id.

Alternative: match by route and path attributes.
Rejected because concurrent requests share those values, and the point of the
link is to identify one exact server span.

### Trust boundary

The test tracer reports only what the configured tracer actually recorded.
It cannot prove that tracing is enabled, that a sampler kept a span, or that a
production exporter delivered it.
Tests that need those guarantees must assert the configuration or the export
destination separately.

## Risks / Trade-offs

- An in-process collector has no bound and could grow during a long test.
  Mitigation: it is test-only and `Reset` clears it; production destinations
  keep their existing bounded queues.
- A one-second wait can slow a genuinely missing-span failure.
  Mitigation: `WithSpanWait` makes the wait explicit, and present spans do not
  wait.
- Writing an extra response header changes the wire response.
  Mitigation: the header is small, standard, and absent when tracing is off; no
  existing response header is replaced.
- Tests could confuse the full UUID and the W3C eight-byte span id.
  Mitigation: the helper compares the W3C suffix and documents the difference.

## Migration Plan

Add the collector and option, then the test helper, then the response header.
Existing tracer configuration keeps its behavior; callers opt into `Collect`
only in tests.
Rollback removes the option, the helper, and the response header, and restores
the previous example tests.
