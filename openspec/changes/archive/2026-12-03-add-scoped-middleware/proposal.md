# Proposal

## Why

Middleware can only wrap the whole application.
A guard for `/api` or `/admin` must therefore inspect the path in every
middleware, and a route cannot carry its own check.
Roadmap item 6.4 is the next P0 parity gap for route-level control.

## What Changes

- Add `App.UseAt(pattern, middleware...)` to scope middleware to a path prefix.
- Apply scoped middleware in longest-prefix order, inside global middleware and
  outside route middleware.
- Accept per-route middleware on `App.Handle`, `App.HandleFunc`, and
  `App.HandleHTTP` without breaking existing calls.
- Define path-prefix boundary rules so `/api` does not match `/apix`, and
  document the order of global, scoped, and route middleware.
- Cover ordering, nested scopes, prefix boundaries, and a route middleware that
  rejects before the handler with tests.
- Update the `examples/hello` application, the README, and the roadmap.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `http-app`: middleware registration gains path scope and routes gain
  registration-time middleware with a defined application order.

## Impact

- `app.go` gains the scope registry, dispatch-time scope resolution, and
  variadic route middleware parameters.
- `app_test.go` gains ordering and rejection tests.
- `examples/hello/app` registers a scoped middleware on a live route.
- `README.md` and `ROADMAP.md` 6.4 and its backlog order are updated.
