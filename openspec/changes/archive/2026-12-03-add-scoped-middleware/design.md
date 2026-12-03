# Design

## Context

See `proposal.md` and the `http-app` delta spec.
`App` owns one `http.ServeMux`, a global middleware slice, and a lazily built
chain that wraps the mux.
`App.Handle`, `App.HandleFunc`, and `App.HandleHTTP` register handlers that
create a `Ctx` and record the request span.
Middleware type is `func(http.Handler) http.Handler`, so scoped middleware
still runs before the `Ctx` exists.

## Goals / Non-Goals

**Goals:**

- Keep global middleware and its current outermost position unchanged.
- Resolve scopes once per request from the registered prefix list.
- Keep existing route registration calls source compatible.

**Non-Goals:**

- Host-qualified scopes and host routing; that is roadmap item 6.5.
- Middleware groups or a router DSL beyond one prefix per registration.
- Reordering global middleware around scopes.

## Decisions

### API shape: `UseAt` plus variadic route middleware

`App.Use` keeps its signature for global middleware.
Scoped registration is `App.UseAt(pattern string, middleware ...Middleware)`.
Adding an overload is impossible in Go, and a variadic `any` signature would
lose compile-time checking for every existing caller.

`App.Handle`, `App.HandleFunc`, and `App.HandleHTTP` gain a trailing
`middleware ...Middleware` parameter.
Existing calls without middleware still compile.

### Scope matching

A scope pattern is a literal path prefix.
Registration validates that it starts with `/`, contains no whitespace, query,
or fragment, and normalizes a trailing slash except for `/`.
A scope matches when the request path equals the prefix or continues with `/`,
so `/api` matches `/api` and `/api/users` but not `/apix`.

Alternatives: registering scopes as `ServeMux` patterns with placeholders.
Rejected because middleware usually guards a tree, and a tree prefix is easier
to reason about and cheaper to sort.

### Ordering

Global middleware stays outside the mux.
Each registered route entry applies matching scopes around the route wrapper,
so the order for one request is:

1. global middleware, outermost;
2. scopes from shortest to longest prefix;
3. route middleware in registration order;
4. the handler.

Within one prefix, registration order sets the order and the first registered
middleware is outermost.
Scope resolution copies the matching middleware slices under the application
mutex, sorts a local list stably by prefix length, and wraps in reverse so the
request path does not run user middleware while the mutex is held.

### Route wrapper placement

The route wrapper that creates `Ctx` and starts the span stays inside scoped
middleware.
This matches the existing contract: middleware sees `http.Handler`, not `Ctx`.
A middleware that needs request state already uses the request context, and a
middleware that needs route values can read them after the mux matched.

## Risks / Trade-offs

- **Registration after serving starts** → scopes are read per request under the
  existing mutex, so a late registration is visible but still unsupported;
  documentation keeps asking for registration before serving.
- **Prefix scopes versus route patterns** → a scope follows the URL path, not
  the registered route pattern, so `/api/{tenant}` cannot be a scope. The
  tree-prefix rule covers the roadmap trigger and keeps matching predictable.
- **Per-request allocation** → a request with no matching scope allocates
  nothing beyond a copied slice header; resolution only builds a chain for
  matching scopes.

## Migration Plan

Additive.
No existing call changes meaning, and `Use` remains global.
New code opts in with `UseAt` or a trailing route middleware argument.
