# tracing Specification

## Purpose

Defines request tracing: every request is a span in a tree, and finished spans are exported as newline-delimited JSON for local querying.

## Requirements

### Requirement: Request spans
The framework SHALL open one span per request and close it when the handler finishes, is cancelled, or panics.

#### Scenario: Successful request
- **WHEN** a request completes successfully
- **THEN** the exported span contains route pattern, method, path, status, start time, end time, and duration

#### Scenario: Client disconnect
- **WHEN** a client disconnects during a live stream
- **THEN** the span ends with attribute `request.client_left` and is not marked as failed

#### Scenario: Handler failure
- **WHEN** a handler returns an error or panics
- **THEN** the span is marked as failed, carries the error message, and records an `exception` or `panic` event

### Requirement: Span kinds
Every span SHALL carry a kind of `request`, `stream`, or `startup`.

#### Scenario: Live handler kind
- **WHEN** a handler owns a long-lived SSE response
- **THEN** its span kind is `stream` so query results can separate it from short requests

### Requirement: Nested steps
A span SHALL create child spans, and a child SHALL reference its parent and trace.

#### Scenario: Child span
- **WHEN** a handler opens a step named `db.load` inside a request span
- **THEN** the exported child has the same trace id and the parent's span id

#### Scenario: Step on closed span
- **WHEN** a step is created from a span that already ended
- **THEN** the call returns an error instead of creating an orphan

#### Scenario: Unclosed step
- **WHEN** a step is never ended
- **THEN** it is not exported

### Requirement: Attributes and events
Spans SHALL accept attributes and timestamped events, with events nested inside the span record on export.

#### Scenario: Attribute export
- **WHEN** an attribute is set on a span
- **THEN** it appears under `attributes` in the exported record

#### Scenario: Event export
- **WHEN** an event is recorded
- **THEN** it appears under `events` with its name, timestamp, and optional attributes

### Requirement: Event cap
A span SHALL keep at most 1000 events and SHALL record the number of dropped events as attribute `span.dropped_events`.

#### Scenario: Event overflow
- **WHEN** more than 1000 events are recorded on one span
- **THEN** only the first 1000 are exported and `span.dropped_events` holds the remainder

### Requirement: NDJSON export
Finished spans SHALL be written as one JSON object per line, one line per span.

#### Scenario: Record shape
- **WHEN** a span is exported
- **THEN** the line contains `span_id`, `trace_id`, `name`, `kind`, `start_ns`, `end_ns`, `duration_ns`, and `status`, plus optional `parent_id`, `error`, `attributes`, and `events`

#### Scenario: Parseability
- **WHEN** the output file is read line by line
- **THEN** every complete line parses as a JSON object

### Requirement: Batched non-blocking writer
Export SHALL enqueue spans to a bounded queue and write them in batches from one writer goroutine. A full queue SHALL drop spans and count the drops instead of blocking a handler.

#### Scenario: Batch flush
- **WHEN** spans are enqueued and the batch size or flush interval is reached
- **THEN** the pending lines are written and flushed together

#### Scenario: Queue full
- **WHEN** the queue is full
- **THEN** the new span is dropped, the drop counter increases, and the handler continues

### Requirement: Configuration and default off
Tracing SHALL be off by default and SHALL be enabled through environment configuration. When off, span operations SHALL be no-ops.

#### Scenario: Tracing disabled
- **WHEN** no tracing environment variable is set
- **THEN** no file is written and span calls have no observable effect

#### Scenario: File destination
- **WHEN** tracing is enabled with a file path
- **THEN** spans are appended to that file

#### Scenario: Stdout destination
- **WHEN** the destination is `-`
- **THEN** spans are written to standard output

### Requirement: Shutdown drain
Closing the tracer SHALL stop accepting new spans, drain queued spans within a bounded time, flush, and close the destination.

#### Scenario: Clean shutdown
- **WHEN** the process shuts down normally
- **THEN** queued spans are written before the destination is closed

### Requirement: Rotation opt-in
File rotation SHALL be off by default and configurable by maximum size and file count.

#### Scenario: Rotation enabled
- **WHEN** rotation is configured with a size of 64 MiB
- **THEN** the writer starts a new file after the current file exceeds that size and keeps the configured number of files

### Requirement: OTLP/HTTP JSON export
The tracer SHALL export finished spans to an OpenTelemetry collector over OTLP/HTTP using a JSON payload and the `application/json` content type.

#### Scenario: Span delivered to the collector
- **WHEN** tracing is configured with an OTLP endpoint and a request completes
- **THEN** the collector receives a POST to the traces path whose payload contains that span with hexadecimal trace, span, and parent ids, name, kind, start and end times in nanoseconds, attributes, and status

#### Scenario: Kind mapping
- **WHEN** a request span, a live stream span, or a startup span is exported
- **THEN** the request and stream spans use the OTLP server kind and the startup span uses the internal kind

#### Scenario: Error mapping
- **WHEN** a span is marked as failed
- **THEN** the exported span has an error status carrying the recorded error message

#### Scenario: Event mapping
- **WHEN** a span carries events
- **THEN** each event is exported with its name, nanosecond timestamp, and attributes

### Requirement: OTLP batching
The OTLP exporter SHALL batch finished spans and send them in one request per batch, flushing when the batch size or the flush interval is reached.

#### Scenario: Batch flush
- **WHEN** several spans finish within one flush interval
- **THEN** the collector receives them in a single request

#### Scenario: Shutdown flush
- **WHEN** the tracer is closed with spans still queued
- **THEN** the remaining spans are sent before shutdown completes

### Requirement: OTLP retry and drop accounting
The OTLP exporter SHALL retry transient delivery failures within a bounded number of attempts and SHALL count spans that cannot be delivered as dropped without blocking the handler that produced them.

#### Scenario: Transient failure then success
- **WHEN** the collector answers with a retryable status and later succeeds
- **THEN** the spans are retried and delivered, and the drop counter does not increase

#### Scenario: Permanent failure
- **WHEN** the collector rejects the payload with a non-retryable status
- **THEN** the spans are not retried and the drop counter increases by the number of spans in the batch

#### Scenario: Full queue
- **WHEN** spans are produced faster than they can be exported
- **THEN** excess spans are dropped, counted, and the request continues without waiting

### Requirement: Multiple export destinations
The tracer SHALL support an OTLP destination and a local NDJSON destination at the same time.

#### Scenario: Both destinations configured
- **WHEN** a span finishes while both an OTLP endpoint and a file destination are configured
- **THEN** the span reaches the collector and is appended to the NDJSON file

### Requirement: Incoming W3C trace context
The framework SHALL adopt a valid W3C `traceparent` header from an incoming request, continuing that trace with its trace id, parent span id, and sampled flag. An absent or invalid header SHALL start a new trace.

#### Scenario: Valid traceparent
- **WHEN** a request arrives with a valid `traceparent` header
- **THEN** the request span uses the incoming trace id, names the incoming span as its parent, and inherits its sampled flag

#### Scenario: Invalid traceparent
- **WHEN** a request arrives with a malformed, zero, or unsupported `traceparent` header
- **THEN** the request span starts a new trace instead of failing the request

#### Scenario: Trace state preserved
- **WHEN** a request arrives with a `tracestate` header
- **THEN** the trace state is kept on the request span and emitted with outgoing context

### Requirement: Outgoing context injection
The framework SHALL expose the active span context so a handler can write `traceparent` and `tracestate` into outgoing request headers.

#### Scenario: Handler propagates context
- **WHEN** a handler injects the current context into a downstream request
- **THEN** the downstream request carries the same trace id and the current span id as its parent

#### Scenario: No active span
- **WHEN** tracing is disabled and a handler injects context
- **THEN** no trace headers are added

### Requirement: Sampling
The tracer SHALL support always-on, always-off, trace-id ratio, and parent-based sampling. A span that is not sampled SHALL keep its identifiers but SHALL NOT be exported.

#### Scenario: Always off
- **WHEN** the always-off sampler is configured and requests complete
- **THEN** no span is exported while span identifiers remain available to the handler

#### Scenario: Trace-id ratio
- **WHEN** the trace-id ratio sampler is configured with a ratio
- **THEN** the sampling decision is derived deterministically from the trace id and the configured ratio

#### Scenario: Parent-based sampling
- **WHEN** a parent-based sampler receives an incoming trace context marked as not sampled
- **THEN** the request span and its children are not exported

### Requirement: OTLP resource attributes
OTLP export SHALL attach resource attributes describing the service and runtime.

#### Scenario: Service identity
- **WHEN** the application has a name from its configuration or from `OTEL_SERVICE_NAME`
- **THEN** the exported resource carries that value as the service name

#### Scenario: Runtime details
- **WHEN** spans are exported
- **THEN** the resource carries the host name, the runtime name and version, and the service version when it is known

### Requirement: OTLP environment configuration
Tracing SHALL read the standard OpenTelemetry environment variables for the endpoint, headers, service name, and sampler, with explicit options taking precedence.

#### Scenario: Endpoint enables tracing
- **WHEN** no tracer is supplied and an OTLP endpoint variable is set
- **THEN** tracing is enabled and exports to that endpoint without requiring the local tracing variables

#### Scenario: Base endpoint path
- **WHEN** the base endpoint variable is set without a signal path
- **THEN** the exporter appends the traces path to it

#### Scenario: Explicit traces endpoint
- **WHEN** the traces endpoint variable is set
- **THEN** the exporter uses that value unchanged

#### Scenario: Headers
- **WHEN** the OTLP headers variable contains key-value pairs
- **THEN** every pair is sent as a request header

#### Scenario: Explicit option precedence
- **WHEN** an explicit tracing option and an environment variable configure the same setting
- **THEN** the explicit option wins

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

#### Scenario: Existing header
- **WHEN** middleware sets a `traceparent` response header before the handler runs
- **THEN** the framework leaves that value in place

#### Scenario: Tracing disabled
- **WHEN** tracing is disabled and a request completes
- **THEN** the response carries no `traceparent` header

#### Scenario: Unsampled request
- **WHEN** the sampler drops a request span
- **THEN** the response carries a valid `traceparent` with the sampled flag clear and no span is exported

### Requirement: In-process collector destination
The tracer SHALL provide an in-process destination that records finished spans synchronously in memory, without a queue, writer goroutine, or file.
The collector SHALL be safe for concurrent use, SHALL expose copied span records whose attribute maps and event slices callers cannot mutate, and SHALL support resetting and closing.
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

#### Scenario: Caller mutation
- **WHEN** a caller changes an attribute map or event slice in a returned record
- **THEN** a later read still returns the recorded values

#### Scenario: Other destinations unchanged
- **WHEN** a collector and an NDJSON destination are configured together
- **THEN** both receive every finished span

### Requirement: Live TTY destination
The tracer SHALL provide a destination that renders finished spans to a writer
as a live, human-readable trace tree.
The destination SHALL be combinable with the file, collector, and OTLP
destinations.
Adding it SHALL NOT change how other destinations write spans.

#### Scenario: TTY destination enabled
- **WHEN** a tracer is configured with the TTY destination and a request with
  child steps completes
- **THEN** the writer receives a rendered line for the request and its steps
  without affecting any other configured destination

#### Scenario: No terminal
- **WHEN** the destination writer is not a terminal
- **THEN** the renderer uses a plain ASCII form instead of ANSI color and
  Unicode glyphs

### Requirement: Compact span tree rendering
A rendered span SHALL show its status, duration, name, selected attributes, and
any span events.
Child spans SHALL be indented under their parent using span and parent ids.
A trace SHALL be buffered until its root span finishes so children render under
the parent even though they end first.
Rendered text SHALL escape terminal control characters in span names, attribute
keys and values, and event names so span data cannot inject escape sequences or
extra lines.

#### Scenario: Nested tree
- **WHEN** a request span opens two child steps and all spans end
- **THEN** the output shows the request once and both steps indented under it
  with their own durations

#### Scenario: Control characters
- **WHEN** a span name, attribute, or event name contains terminal control
  characters
- **THEN** the rendered output shows them as escaped text and contains no raw
  escape sequences from span data

#### Scenario: Status and error
- **WHEN** a span ends with status `error` and an error message
- **THEN** the rendered line marks the span as failed and includes the message

#### Scenario: Events
- **WHEN** a span carries events
- **THEN** each event is rendered under the span with its name and a timestamp
  relative to the span start

#### Scenario: Attribute selection
- **WHEN** a span carries attributes beyond the selected set
- **THEN** the default rendering shows only the allowlisted attributes, and
  verbose mode shows all attributes

#### Scenario: Unknown or late parent
- **WHEN** a span's parent record is unknown, or it ends after its parent was
  already rendered
- **THEN** the span is rendered at the root with a note naming the missing
  parent instead of being dropped or nested under the wrong span

### Requirement: TTY configuration
The tracer SHALL expose options for the writer, color, verbose rendering, an
attribute allowlist, and a maximum line width.
It SHALL also read additive `STARGO_TRACE_TTY*` environment variables.
An explicit option SHALL win over an environment value.

#### Scenario: Environment enables the destination
- **WHEN** `STARGO_TRACE_TTY` enables the destination and no explicit TTY option
  is supplied
- **THEN** tracing starts with a terminal destination even when `TRACE` is not
  set

#### Scenario: Explicit option wins
- **WHEN** an environment variable and an explicit TTY option configure the same
  setting
- **THEN** the explicit option's value is used

#### Scenario: Color control
- **WHEN** color is explicitly disabled or set through the environment
- **THEN** the output contains no ANSI escape sequences

#### Scenario: Existing tracing unchanged
- **WHEN** no TTY variable is set
- **THEN** the existing file, stdout, collector, and OTLP configuration behaves
  exactly as before

### Requirement: Bounded TTY buffering
The TTY destination SHALL enqueue spans through a bounded queue and SHALL render
from one goroutine so a slow writer never blocks `Span.End`.
When the queue fills, the destination SHALL drop and count spans instead of
waiting.
Pending traces and spans per trace SHALL be bounded, and overflow SHALL render
the oldest pending trace instead of growing without limit.

#### Scenario: Slow writer
- **WHEN** the writer blocks while spans keep ending
- **THEN** span completion returns promptly and excess spans are counted as
  dropped

#### Scenario: Pending bound
- **WHEN** many traces never receive a root span
- **THEN** pending traces are flushed in arrival order and memory stays bounded

#### Scenario: Concurrent completion
- **WHEN** several goroutines finish spans against one TTY destination
- **THEN** every rendered span appears once without a data race

### Requirement: TTY shutdown drain
Closing the tracer SHALL stop accepting spans, render every pending trace and
queued span within a bounded time, and flush the writer.

#### Scenario: Close drains pending traces
- **WHEN** the tracer closes while a trace is still missing its root span
- **THEN** the pending spans are rendered before close returns

### Requirement: SQL trace destination
The tracer SHALL provide a destination that stores finished spans in a SQL table
through a caller-supplied `*sql.DB`.
The framework module SHALL NOT add a database driver dependency.
The destination SHALL be combinable with the file, TTY, collector, and OTLP
destinations without changing how they write spans.

#### Scenario: Caller supplies the database
- **WHEN** a caller builds a SQL trace destination from an existing `*sql.DB` and
  configures a tracer with it
- **THEN** finished spans are inserted into the configured table through that
  database

#### Scenario: Nil database
- **WHEN** a caller builds a SQL trace destination without a database
- **THEN** construction fails with an error

#### Scenario: Other destinations unchanged
- **WHEN** a SQL destination and another destination are configured together
- **THEN** both receive every finished span

### Requirement: SQL trace schema
The SQL destination SHALL create its table and trace index idempotently when the
caller runs schema setup.
The table SHALL store trace id, span id, parent id, name, kind, status, error,
start time, end time, and attributes and events as JSON columns.
The table name SHALL accept only a plain identifier and SHALL reject other input.

#### Scenario: Idempotent setup
- **WHEN** schema setup runs more than once
- **THEN** the table and index exist and no error is returned

#### Scenario: Invalid table name
- **WHEN** a table name contains spaces, dots, punctuation, or starts with a
  digit
- **THEN** construction fails instead of building a statement from that name

#### Scenario: Attribute and event storage
- **WHEN** a span with attributes and events is inserted and read back
- **THEN** the decoded attributes and events match the original values after
  JSON encoding

### Requirement: SQL batching and accounting
The SQL destination SHALL enqueue spans through a bounded queue and insert them
from a background goroutine in batches.
A full queue SHALL drop and count spans instead of blocking `Span.End`.
Serialization and insert failures SHALL increment an error counter and invoke an
optional error hook.

#### Scenario: Batch flush
- **WHEN** enough spans are enqueued to reach the batch size
- **THEN** they are inserted together in one statement

#### Scenario: Interval flush
- **WHEN** fewer than a batch size of spans arrive and the flush interval passes
- **THEN** the pending spans are inserted

#### Scenario: Insert failure
- **WHEN** the database rejects an insert
- **THEN** the error counter increases, the error hook receives the error, and
  the affected spans are counted as dropped

#### Scenario: Full queue
- **WHEN** spans arrive faster than they can be inserted
- **THEN** excess spans are dropped and counted and span completion continues

### Requirement: SQL trace queries
The SQL destination SHALL provide query helpers for recent traces and for the
spans of one trace, and SHALL document direct SQL for a recent trace and for a
span tree join.

#### Scenario: Recent traces
- **WHEN** a caller asks for recent traces
- **THEN** the helper returns trace summaries ordered by most recent start time

#### Scenario: Spans for one trace
- **WHEN** a caller asks for the spans of one trace id
- **THEN** the helper returns the decoded span records for that trace

### Requirement: SQL shutdown drain
Closing the tracer SHALL stop accepting spans, flush every pending batch within
a bounded time, and stop the insert goroutine.

#### Scenario: Close with pending spans
- **WHEN** the tracer closes with spans still queued or batched
- **THEN** those spans are inserted before close returns
