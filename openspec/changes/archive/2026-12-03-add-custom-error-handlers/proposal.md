# Proposal

## Why

The standard library answers unmatched requests with plain-text `404` and `405`
responses, so an application cannot show a branded error page or include the
allowed methods in a `405` page.
Roadmap item 6.4 includes this gap next to scoped middleware.

## What Changes

- Add `App.NotFound(pattern, handler)` and
  `App.MethodNotAllowed(pattern, handler)` with path patterns that accept
  placeholders and catch-alls.
- Select the most specific error handler using the standard mux precedence,
  and keep the built-in answer when no custom handler matches.
- Pass the captured `Allow` header to a custom `405` handler and preserve it
  when the handler does not override it.
- Add status-aware response helpers (`HTMLStatus`, `JSONStatus`, `TextStatus`)
  so a custom handler can render a body with the intended status.
- Trace a custom error response as one `unmatched` request span.
- Cover scoped and unscoped `404` and `405` handlers, pattern precedence, and
  the default fallback with tests.
- Update the `examples/hello` application, the README, and the roadmap.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `http-app`: unknown-path and method-mismatch responses become customizable,
  and the response helpers gain explicit status variants.

## Impact

- `app.go` gains error-handler registries and an unmatched request path that
  captures the default answer before deciding.
- `ctx.go` gains status-aware helpers and a default status for handlers that
  write no body.
- New tests exercise `404`, `405`, precedence, and fallback behavior.
- `examples/hello/app` renders branded error pages.
- `README.md` and `ROADMAP.md` 6.4 and its backlog order are updated.
