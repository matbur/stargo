# Design

## Context

See `proposal.md` for motivation. The relevant current state:

- `App.ServeHTTP` builds one chain from middleware registered with `Use`, so a
  middleware sees every request before the mux.
- `Ctx.HTML` sets `Content-Type: text/html; charset=utf-8` and writes the whole
  body in one call. `Ctx.Stream` writes SSE directly and marks the span kind
  `stream`.
- `trace.SpanFromContext` returns the active span or `nil` when tracing is off;
  `Span.ID` and `Span.TraceID` are exported.
- `relay.Relay` keeps subscriptions in an internal map keyed by subscription
  pointer, and each subscription holds its pattern.
- `stargo` must not import `debug`; `debug` may import `stargo`, which keeps the
  dependency one-way.

## Goals / Non-Goals

**Goals:**

- One overlay type that the examples wire with two closures: route inventory and
  relay subjects.
- Zero behaviour change when disabled.
- No dependency on gomponents, assets, or a browser build step.
- Bounded, predictable interaction with SSE and non-HTML responses.

**Non-Goals:**

- A general HTML rewriting pipeline for production.
- Live refresh of the overlay contents; it renders per HTML request.
- Persisting overlay state, preferences, or drag position across reloads.
- Inspecting spans beyond the current request's trace and span ids.
- Replacing the trace file; the overlay is a development aid.

## Decisions

### Middleware injects, component renders

The overlay is built by an unexported renderer and injected by
`Inspector.Middleware`. A standalone gomponents component would force every
view to pass debug data and would miss pages that forget it; the middleware
covers every HTML handler, including the standard-library ones. The renderer is
plain HTML strings, so the package does not depend on the view library.

Alternative rejected: a component the example calls in its page. It cannot see
`http.Request.Pattern` or the response status, which are the useful parts.

### Buffer only complete HTML

The wrapper response writer observes `WriteHeader`. It switches to buffering
only when the status is `200`, the content type is `text/html`, no
`Content-Encoding` is set, and the handler has not started a stream. Everything
else passes through untouched, and `Flush` is forwarded in pass-through mode.

On completion the overlay is inserted before the last `</body>` (ASCII
case-insensitive), or appended when there is no such tag. `Content-Length` is
removed so `net/http` recomputes it.

Alternative rejected: streaming injection through a rewriting writer. HTML tags
can split across writes, and every write would need a state machine for one
development aid.

### Enablement resolved once at construction

`New` resolves the enabled flag: explicit `Enabled(bool)` wins, otherwise
`FromEnv` (`STARGO_DEBUG` equal to `1` or `true`) decides, otherwise off. A
disabled inspector returns the next handler unchanged, so there is no wrapper
allocation and no buffering.

The build-time story is the default: nothing is injected unless an application
opts in, and the package has no `init`, no global state, and no external
requests. Production builds keep the code but never run it; applications that
want it gone can omit the `Use` call behind a build tag.

### Route inventory owned by `App`

`App` records `RouteInfo{Method, Pattern}` when `Handle`, `HandleFunc`, or
`HandleHTTP` registers a pattern. `Routes()` returns a copy in registration
order. The existing `App.mu` guards the slice, so reads during serving are safe.

Alternative rejected: reflecting over `http.ServeMux`. It has no enumeration
API; parsing `http.DefaultServeMux` is not possible for an app-owned mux.

### Relay inventory is subscription-based

`Relay.Subjects()` takes a read lock, collects distinct subscription patterns,
sorts them, and returns a copy. It does not touch pending values. Published
subjects without subscribers are not listed, because the overlay shows what the
process is currently listening to, which is what explains a waking handler.

Alternative rejected: listing retained history subjects. That is a replay view,
not a live subscription view, and would duplicate `relay` docs.

### Data sources are closures

`WithRoutes(func() []stargo.RouteInfo)` and `WithRelay(func() []string)` keep
the package independent of how an application builds its routes or relay. The
overlay calls them after the handler returns, once per HTML response.

## Risks / Trade-offs

- [Whole-page buffering delays time to first byte and holds the page in memory]
  → The overlay is development-only; pages that are streamed or non-HTML are
  excluded. Keep the injection path simple rather than add a size cap that
  changes output silently.
- [A proxy compresses HTML outside the app, so appending after compression would
  corrupt output] → Skip injection whenever `Content-Encoding` is present.
- [Injection changes the body length and can affect a stored ETag]
  → Inject only on `200` HTML, and remove `Content-Length`; development pages do
  not rely on byte-exact caching.
- [Debug data leaks request paths or subjects into the page] → Escaping covers
  markup; the overlay stays off by default and the README states it must not be
  enabled in production.

## Migration Plan

No migration. Applications opt in by constructing an inspector and registering
its middleware. Removing the `Use` call and the dependency restores the previous
behaviour.
