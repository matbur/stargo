# Proposal

## Why

The framework has grown enough moving parts that the trace file is no longer a
quick way to answer local questions: which route matched, what the current
request's trace is, which routes exist, and which relay subjects are live. A
small in-process overlay answers those without leaving the browser, and it costs
no production dependency.

## What Changes

- Add a `debug` package with an HTML overlay component that renders a route
  table, the matched route, request method and path, the trace id, the request
  duration, and the active relay subscription patterns.
- Overlay injection happens in a middleware that buffers `text/html` responses
  only, appends the overlay before `</body>`, and leaves SSE and non-HTML
  responses untouched.
- The overlay is draggable, bottom-right anchored, and styled with inline CSS
  and a small inline script. `data-ignore-morph` keeps Datastar from removing
  it during patches.
- Enablement is off by default. `debug.FromEnv()` reads `STARGO_DEBUG`, and an
  explicit `debug.Enabled(true)` wins. The package compiles only the overlay
  code, so a production build has no debug behaviour unless an application
  opts in.
- Add `App.Routes()` so the overlay can list registered patterns without the
  application maintaining a second copy.
- Add `Relay.Subjects()` so the overlay can list the patterns that currently
  have subscribers.

## Capabilities

### New Capabilities

- `debug-inspector`: development overlay component and middleware that exposes
  the route table, request details, trace identity, and relay subjects.

### Modified Capabilities

- `http-app`: the application exposes its registered route patterns.
- `relay`: the relay exposes the patterns of its active subscriptions.

## Impact

- New package `debug`, with tests; no new module dependency.
- `App` gains `Routes()` and a small route registry filled by `Handle`,
  `HandleFunc`, and `HandleHTTP`.
- `relay.Relay` gains `Subjects()`.
- `examples/hello` enables the overlay for local runs.
- README gains a debug inspector section; ROADMAP marks 5.6's debug part done.
