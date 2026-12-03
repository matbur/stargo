# Design

## Context

See `proposal.md` for motivation and the `tracing` delta for requirements.
The `trace` package already owns an unexported `sink` interface with a bounded
queue, a writer goroutine, `enqueue`, `close`, and a drop counter.
`Tracer` exposes destinations as `Option` values, and `FromEnv` builds
configuration from the environment before applying explicit options.
Spans finish in completion order, so a child normally reaches a sink before its
parent.
The terminal console logger already provides a precedent for `NO_COLOR`, `TERM`,
and `os.File` character-device detection without a dependency.

## Goals / Non-Goals

**Goals:**

- Reuse the existing sink contract, queue behavior, drop accounting, and close
  drain.
- Render a readable tree without changing the exported span record.
- Keep rendering off the span completion path.
- Keep memory bounded even when a trace never completes or a writer stalls.
- Make the environment additive so existing configurations are untouched.

**Non-Goals:**

- Reconstructing traces across processes, traces with an unknown remote parent,
  or spans that were sampled out.
- Interactive navigation, filtering keys, paging, or a TUI.
- Persisting the rendered output.
- Changing the NDJSON, collector, or OTLP record shape.

## Decisions

### The TTY destination is another `trace` sink

Add `trace.TTY(w io.Writer, opts ...TTYOption) Option` and an internal `ttySink`
implementing `sink`.
The sink owns a bounded `chan record`, one render goroutine, and an atomic drop
counter, matching the writer and OTLP sinks.
`enqueue` sends non-blockingly and counts a drop when the queue is full or the
sink is closed.
All tree state stays private to the render goroutine, so no mutex is needed for
the tree and a slow writer only blocks that goroutine.
Explicit `TTY` wins over an environment-configured destination because
`FromEnv` applies options after it reads the environment and the option replaces
the stored TTY configuration.

Alternative: render synchronously in `enqueue`.
Rejected because a slow terminal would then delay `Span.End`, which the spec
forbids.

Alternative: expose a standalone renderer that the caller drives.
Rejected because it would duplicate queue, drain, and drop behavior and make
configuration harder to combine with existing sinks.

### Buffer one trace until its root arrives

The sink keeps an ordered map of pending traces keyed by trace id.
Each trace keeps finished spans by span id plus arrival order.
A span with no parent id is the root: when it arrives the whole trace is rendered
and removed from the pending map.
Children typically arrive first, so this gives correct nesting without waiting
for a timer.

Alternative: render every span immediately.
Rejected because a child finishes before its parent and would appear before the
tree it belongs to, making the output unreadable.

Alternative: delay every span by a fixed timer.
Rejected because it adds latency and makes tests time-dependent without improving
nesting for normal requests.

### Bounded pending state and fallback

Two constants bound memory: at most 256 pending traces and at most 1024 spans per
trace.
When a trace exceeds the span cap, that trace is rendered immediately as a
fallback; when the trace cap is reached, the oldest pending trace is rendered.
Fallback rendering prints every span at the root with a note naming its parent
when the parent record is absent.
A span that ends after its parent was already rendered is rendered the same way.
This keeps output complete while documenting that completion order, not span
start order, decides late arrivals.

Alternative: drop pending traces on overflow.
Rejected because a lost line hides a span; rendering it with a parent note keeps
the information and only loses indentation.

### Rendering rules

Each line starts with a status marker, the span name, and a formatted duration.
Error spans add the error text; verbose mode also prints event attributes.
The status markers and tree glyphs are `ok`/`ERR` and `|--`/`` `-- `` in ASCII
mode, and `✓`/`✗` and `├─`/`└─` in colored mode.
Durations use `time.Duration` formatting, with `µs` rewritten to `us` in ASCII
mode so the plain fallback stays pure ASCII.
Attributes are sorted by key for stable output.
Control characters in span names, attribute keys and values, and event names are
escaped, so span data cannot inject terminal escape sequences or extra lines.
The default allowlist is `http.method`, `http.route`, `http.path`,
`http.status`, `request.client_left`, and `span.dropped_events`.
`TTYVerbose` prints all attributes and event attributes.
`TTYAttributes` replaces the allowlist; an explicitly empty list selects none.
`TTYMaxWidth` truncates the rendered line and defaults to 120.
Events render under their span with a timestamp relative to the span start.

Alternative: use a table or one line per span without a tree.
Rejected because the roadmap asks for a compact span tree and nesting is the
main information a live view adds.

### Color detection without a dependency

Color is a `*bool` in the TTY configuration.
An unset value means automatic: color when the writer is an `*os.File` whose mode
has `os.ModeCharDevice`, `TERM` is not `dumb`, and `NO_COLOR` is unset.
`TTYColor(bool)` and `STARGO_TRACE_TTY_COLOR` set it explicitly.
A non-terminal writer defaults to ASCII with no escape sequences.
Color and glyph style are coupled so the ASCII fallback is also free of ANSI.

Alternative: add a terminal-detection dependency.
Rejected because the existing package already avoids one and a character-device
check covers the common case.

### Environment variables are additive

`FromEnv` reads `STARGO_TRACE_TTY`, `STARGO_TRACE_TTY_COLOR`,
`STARGO_TRACE_TTY_VERBOSE`, `STARGO_TRACE_TTY_ATTRS`, and
`STARGO_TRACE_TTY_WIDTH` only to populate the TTY configuration.
`STARGO_TRACE_TTY=1`, `true`, or `on` enables stdout, `-` also means stdout, and
`0`, `off`, or `false` disables the TTY destination.
The existing `TRACE` and OTLP variables keep their current meaning.
A TTY destination counts as a configured destination, so `FromEnv` returns a
tracer when only a TTY variable is set.
Explicit options are applied last, so they win.

### Close drains pending and queued traces

`close` closes the queue under the sink mutex, waits for the render goroutine,
and returns a timeout error when the drain exceeds the shared `drainTimeout`.
The render goroutine drains the queue, then renders every pending trace in arrival
order before closing `done`.
`Close` on the tracer therefore leaves no buffered span unrendered unless the
writer itself blocks past the timeout.

## Risks / Trade-offs

- A trace whose root never ends stays pending until another trace overflows,
  the cap is reached, or the tracer closes.
  Mitigation: the pending caps bound memory and close drains it.
- A parent that ends after its root renders as a separate root line.
  Mitigation: the line carries a parent note, so the data is still visible; the
  common request tree is unaffected.
- Color detection can be wrong for wrapped writers or unusual terminals.
  Mitigation: `TTYColor` and the environment variable override detection.
- Truncation can hide a long attribute value.
  Mitigation: `TTYMaxWidth` raises the width, and verbose output keeps values on
  one line for scanning rather than wrapping.
- Rendering every attribute in verbose mode can be noisy.
  Mitigation: verbose is opt-in; the default allowlist stays small.

## Migration Plan

Add the sink, options, and environment parsing, then tests and documentation.
No existing destination changes, so rollback removes the option and the
environment block.
The example uses the existing environment path, so no code migration is required
for applications that only set variables.
