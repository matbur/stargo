# Spec Delta

## ADDED Requirements

### Requirement: Response trace context
The framework SHALL write the active request span's W3C `traceparent` header on the response, and SHALL write `tracestate` when the span carries one.
The header SHALL be present on matched, unmatched, and custom error responses.
When tracing is disabled or no request span exists, the framework SHALL write no trace header.

#### Scenario: Matched request
- **WHEN** tracing is enabled and a matched handler responds
- **THEN** the response carries the request span's trace id and span id in `traceparent`

#### Scenario: Unmatched request
- **WHEN** tracing is enabled and no route matches the request
- **THEN** the unmatched request span's context is written to the response header

#### Scenario: Tracing disabled
- **WHEN** tracing is disabled and a request completes
- **THEN** the response carries no `traceparent` header

### Requirement: In-process collector destination
The tracer SHALL provide an in-process destination that records finished spans synchronously in memory, without a queue, writer goroutine, or file.
The collector SHALL be safe for concurrent use, SHALL expose immutable span records, and SHALL support resetting and closing.
Using the collector SHALL NOT change how other destinations write spans.

#### Scenario: Synchronous recording
- **WHEN** a span ends and an in-process collector is a destination
- **THEN** the span record is available from the collector when `End` returns

#### Scenario: Concurrent finishes
- **WHEN** several request goroutines finish spans against the same collector
- **THEN** every span is recorded once without a data race

#### Scenario: Reset
- **WHEN** a caller resets a collector
- **THEN** later reads see no earlier spans while the tracer keeps working

#### Scenario: Other destinations unchanged
- **WHEN** a collector and an NDJSON destination are configured together
- **THEN** both receive every finished span
