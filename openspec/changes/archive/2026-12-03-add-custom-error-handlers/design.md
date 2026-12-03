# Design

## Context

See `proposal.md` and the `http-app` delta spec.
`http.ServeMux` owns matching and writes the default `404` or `405` answer.
`ServeMux.Handler` returns the selected handler and pattern, but a direct call
would skip the mux's path-value population, so the request still has to pass
through `ServeMux.ServeHTTP`.
`Ctx` tracks response state and renders error bodies from handler errors, but
its whole-body helpers always send `200`.

## Goals / Non-Goals

**Goals:**

- Reuse the standard mux's pattern precedence instead of writing a second
  matcher for error handlers.
- Keep the built-in answer byte-for-byte when no custom handler matches.
- Let a custom handler use path values and scoped middleware.

**Non-Goals:**

- Customizing errors raised by a handler that already wrote a response.
- Replacing the `HTTPError` path; typed handler errors keep their mapping.
- Host-qualified error patterns; that follows host routing later.

## Decisions

### Separate muxes for custom error handlers

`App` gets one `http.ServeMux` for not-found handlers and one for
method-not-allowed handlers.
`App.NotFound(pattern, handler)` and `App.MethodNotAllowed(pattern, handler)`
register adapters into those muxes.

Using a mux means placeholders, catch-alls, exact matches, subtree matches, and
"most specific wins" all follow the standard library rules already used for
routes.
It also gives path values to a custom handler without a new matcher.
Alternative: a custom sorted pattern list. Rejected because it would duplicate
precedence and path-value parsing.

### Unmatched detection and default capture

`dispatch` asks `mux.Handler` for the selected pattern.
A non-empty pattern means the request matched a route, so `mux.ServeHTTP`
runs normally and populates path values and `Request.Pattern`.

An empty pattern means no route matched.
The mux then serves its built-in answer into a small buffered writer.
A `404` or `405` status looks for a custom handler; any other status (for
example a `301` subtree redirect) is replayed unchanged.
Replaying the buffer preserves the exact built-in body, status, and headers.

### Allowed methods and handler context

The buffered `405` answer carries the `Allow` header.
Before dispatch runs the custom mux, it stores the parsed methods in the
request context and copies the header to the real response.
The not-found key or method-not-allowed key is read by the adapter, which calls
the application's shared `Ctx` runner.
The adapter applies matching scoped middleware around the runner, so a custom
error page sees the same guards as the tree it belongs to.

### Default status and status-aware helpers

`Ctx` gains a `defaultStatus` field used only when a handler wrote nothing.
A custom not-found or method-not-allowed runner sets it to `404` or `405`, so a
handler that renders no body still answers with the right status instead of the
normal `204`.

`Ctx.HTMLStatus`, `Ctx.JSONStatus`, and `Ctx.TextStatus` reuse `Ctx.respond`
with the caller's status.
Alternative: requiring every custom handler to write headers directly.
Rejected because it bypasses response-state tracking and the span status.

### Tracing

An unmatched request keeps the existing `unmatched` span name.
The dispatch path creates one span, either for the custom runner or for the
replayed built-in answer, and records method, path, and final status.
A custom not-found handler is therefore not double-spanned.

## Risks / Trade-offs

- **Buffering the built-in answer** → the default bodies are short and
  constant; only unmatched requests pay for the buffer, and custom `404`/`405`
  paths discard it.
- **Custom pattern conflicts** → a conflicting registration panics at startup,
  matching the mux behavior for routes.
- **Pattern without a matching custom handler** → a subtree redirect from the
  error mux is not treated as a match, so the built-in answer wins; this avoids
  surprising `301`s from error registration.
- **Handler error inside a custom error page** → normal error mapping applies
  and may turn `404` into `500`, which is the expected behavior for a broken
  error handler.

## Migration Plan

Additive.
Applications without `NotFound` or `MethodNotAllowed` keep the built-in
answers.
