# Proposal

## Why

Stargo tests can assert HTTP responses but cannot assert what tracing recorded.
A handler test cannot prove that a span exists, that it carries an attribute,
that it nested a child correctly, or that it recorded a failure event.
The only current option is to export NDJSON to a buffer, close the tracer, and
parse the file by hand, which is asynchronous, verbose, and brittle.
Stario offers `TestTracer` queries for exactly this job, and stargo should match
that testing ergonomics without changing production export behavior.

## What Changes

- Add an in-process trace collector: a synchronous `trace` sink that keeps
  finished span records in memory and can be reset.
- Add `stargotest.NewTracer`, a test tracer built on that collector, exposing
  `Span`, `FindSpan`, `FindSpans`, `Events`, `HasEvent`, `HasAttribute`, `Spans`,
  `Reset`, and `Close`.
- Make missing spans a test failure through the supplied `TB` instead of
  returning ambiguous zero values; span lookups wait briefly for a concurrent
  request to finish.
- Link a client response to its recorded server span by reading the W3C
  `traceparent` response header, matching trace and span ids.
- Write the request span's `traceparent` header on every response, including
  custom error handlers and unmatched routes, so the link has a stable source.
- Document the API and its trust boundary: the test tracer reflects what the
  tracer under test recorded, so it cannot validate tracing that was disabled,
  sampled out, or never exported.
- Update `examples/hello-world` tests to use the test tracer.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `testing-helpers`: adds a test tracer with span, event, and attribute queries
  and a response-to-span link.
- `tracing`: adds the `traceparent` response header written for every request
  span, and the in-process collector destination used by tests.

## Impact

- `trace/`: a new collector sink and option; existing writers and OTLP sinks are
  unchanged.
- `testing/`: a new test tracer and response trace context helper.
- `app.go`: response `traceparent` injection on matched, unmatched, and custom
  error responses.
- `testing/doc.go`, `README.md`, and `examples/hello-world` tests.
- No new module dependency.
- Span export shape, sampling, and queue behavior are unchanged.
