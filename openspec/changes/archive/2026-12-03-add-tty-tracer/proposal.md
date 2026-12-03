# Proposal

## Why

Stargo exports spans to NDJSON and OTLP but has no live, human-readable view of
a request tree.
Developers must tail a file and run `jq` to see whether a request nested its
steps correctly, how long each step took, or which event carried a failure.
Stario provides a live TTY tracer for exactly this local debugging job, and
stargo should offer the same view without replacing the existing file,
collector, or OTLP destinations.

## What Changes

- Add a TTY trace destination that renders a compact live span tree with status,
  duration, name, selected attributes, and span events.
- Nest spans by trace and parent id, buffering a trace until its root span
  finishes so children appear under their parent.
- Render ANSI colors and Unicode tree glyphs on a terminal, with an automatic
  plain ASCII fallback for non-terminal writers and an explicit color option.
- Expose options for the writer, color, verbose attributes, an attribute
  allowlist, and a maximum line width.
- Read additive `STARGO_TRACE_TTY_*` environment variables, with explicit
  options winning over the environment.
- Keep the destination bounded and non-blocking: a bounded queue drops and
  counts spans instead of delaying `Span.End`, and pending traces are capped.
- Document the rendered shape, the completion-order fallback when a parent is
  unknown or arrives late, and how the sink combines with existing sinks.
- Add tests for nesting, durations, status and errors, attribute selection,
  ASCII fallback, concurrency, slow writers, and close draining.
- Demonstrate the sink in `examples/chat-room` through the existing environment
  path.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `tracing`: adds a live TTY destination, its configuration, its bounded
  buffering, and its rendering and fallback behavior.

## Impact

- `trace/`: a new TTY sink, options, and environment parsing; the writer,
  collector, OTLP, span, and sampling paths stay unchanged.
- `trace/doc.go` and `README.md`: documented output shape and configuration.
- `examples/chat-room`: an environment-gated live trace view.
- No new module dependency; terminal detection uses `os.File` mode and
  environment checks only.
