# Spec Delta

## ADDED Requirements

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
