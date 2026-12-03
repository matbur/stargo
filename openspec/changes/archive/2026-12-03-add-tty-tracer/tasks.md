# Tasks

## 1. TTY sink and options

- [x] 1.1 Add the `ttyConfig`, `TTY`, `TTYColor`, `TTYVerbose`, `TTYAttributes`, and `TTYMaxWidth` options, store the configuration on the tracer config, and include it in the default-destination checks; verify with tests that a TTY-only tracer does not also open `trace.ndjson` and that explicit options replace the defaults.
- [x] 1.2 Implement the bounded `ttySink` with a non-blocking `enqueue`, an atomic drop counter, one render goroutine, and a close path that drains the queue and pending traces within `drainTimeout`; verify with tests for drops, concurrent finishes, and close draining.
- [x] 1.3 Implement pending-trace assembly keyed by trace and span ids, root-triggered rendering, the 256-trace and 1024-span caps, and the unknown or late parent fallback; verify with tests for nesting, orphan parents, and overflow.

## 2. Rendering

- [x] 2.1 Render status, error text, duration, name, allowlisted or verbose attributes, and events with relative timestamps and stable key order; verify with tests for status, error, duration, attribute selection, verbose output, and events.
- [x] 2.2 Add Unicode and ANSI rendering for terminal writers and a pure ASCII fallback selected by explicit color control or automatic detection; verify with tests for ASCII output containing no escape sequences and for colored glyphs when color is forced.
- [x] 2.3 Enforce the maximum line width with deterministic truncation; verify with a test that a long name or attribute is shortened and the line still renders.

## 3. Environment

- [x] 3.1 Parse `STARGO_TRACE_TTY`, `STARGO_TRACE_TTY_COLOR`, `STARGO_TRACE_TTY_VERBOSE`, `STARGO_TRACE_TTY_ATTRS`, and `STARGO_TRACE_TTY_WIDTH` in `FromEnv`, let explicit options win, and treat a TTY destination as an enabled tracer; verify with environment tests for enable, disable, width, attributes, color, and explicit precedence.
- [x] 3.2 Extend the tracing environment test cleanup so the new variables cannot leak between tests; verify the existing environment tests still pass.

## 4. Documentation and example

- [x] 4.1 Document the rendered shape, default attributes, color and ASCII behavior, bounds, fallback, and sink composition in `trace/doc.go` and the README tracing section; verify the documented option and environment examples match the code.
- [x] 4.2 Wire the chat-room example so an environment variable shows the live TTY view alongside its other destinations; verify the example vets, tests, and builds.

## 5. Verification

- [x] 5.1 Run `gofmt -l .`, `go vet ./...`, and `go test -count=1 ./...` from the repository root; verify gofmt is silent and every test passes.
- [x] 5.2 Run `gofmt -l .`, `go vet ./...`, and `go test -race -count=1 ./trace`; verify the race run passes.
- [x] 5.3 Run `gofmt -l .`, `go vet ./...`, and `go test ./...` in `examples/chat-room`; verify gofmt is silent and every test passes.
- [x] 5.4 Run `openspec validate add-tty-tracer --strict`; verify it passes.

## Workflow follow-up

- Sync the delta spec into the main tracing spec.
- Archive the change.
- Do not commit; leave the work for review.
