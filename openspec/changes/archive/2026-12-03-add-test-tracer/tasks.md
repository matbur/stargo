# Tasks

## 1. Trace collector

- [x] 1.1 Add `trace.SpanRecord`, `trace.SpanEvent`, and `trace.Collector` with a synchronous `enqueue`, a closed state, `Records`, `Reset`, and `Close`; verify with a unit test that a finished span is recorded before `End` returns and that concurrent finishes are safe.
- [x] 1.2 Add `trace.Collect(*Collector)` and include collectors in the default-destination checks so a collector-only tracer does not open `trace.ndjson`; verify with tests for collector only and collector plus a destination.

## 2. Response trace context

- [x] 2.1 Write `traceparent` and optional `tracestate` on matched, unmatched, and custom error responses before the handler runs; verify with tests for each path and for tracing disabled.
- [x] 2.2 Add `Response.SpanContext` that parses the response `traceparent` and reports whether it is valid; verify with a client test against a traced app and a missing-header test.

## 3. Test tracer

- [x] 3.1 Add `stargotest.NewTracer`, `Tracer()`, `Close`, `Reset`, `Spans`, `WithSpanWait`, and cleanup registration; verify the tracer binds to an app and records a finished request span.
- [x] 3.2 Add `Span`, `FindSpan`, and `FindSpans` with bounded waiting and `Fatalf` on a missing span; verify found spans, nested child spans, missing-span failure through `fakeTB`, and concurrent requests.
- [x] 3.3 Add `Events`, `HasEvent`, and `HasAttribute` with exact value equality and nil-for-presence semantics; verify attributes, events, a false event query, and an attribute mismatch.
- [x] 3.4 Add `SpanForResponse` using the response trace context and the W3C span-id suffix rule; verify the linked span matches the request span and that a response without trace context fails.

## 4. Documentation and example

- [x] 4.1 Document the test tracer API, lookup waiting, missing-span behavior, response link, and trust boundary in `testing/doc.go` and `README.md`; verify the documented example compiles as written.
- [x] 4.2 Update `examples/hello-world` tests to bind a test tracer and assert a request span; run the example tests and verify they pass.

## 5. Verification

- [x] 5.1 Run `gofmt -l .`, `go vet ./...`, and `go test ./...` from the repository root; verify gofmt is silent and every test passes.
- [x] 5.2 Run `gofmt -l .`, `go vet ./...`, and `go test ./...` in `examples/hello-world`; verify gofmt is silent and every test passes.
- [x] 5.3 Run `openspec validate add-test-tracer --strict`; verify it passes.

## Workflow follow-up

- Sync the delta specs into the main specs.
- Archive the change.
- Do not commit; leave the work for review.
