# Proposal

## Why

Route handles cannot describe a host.
A multi-tenant or subdomain application must fall back to a raw `http.ServeMux`
pattern, which has no matching route handle and therefore no link builder.
Roadmap item 6.5 is the next parity gap that shapes application code.

## What Changes

- Accept `//host/path` targets in `route.New`, keeping plain `/path` targets
  hostless.
- Parse host patterns made of exact labels, `{name}` labels, and one terminal
  `{name...}` label; lowercase exact labels and validate each label at
  construction.
- Add `Route.Host` and `Route.Target`, include the host in `Pattern`, and count
  host placeholders in `HasParams`.
- Register host-qualified handles in per-host muxes and dispatch a request by
  host before the hostless mux.
- Document precedence: exact host, then parameterized hosts by specificity,
  then hostless routes as the fallback when no host route matches the path.
- Expose host placeholder values through the request path values.
- Update the hello example, the README, and the roadmap.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `http-app`: route handles gain host patterns, and the application gains
  host-aware registration, dispatch, and link building.

## Impact

- `route/route.go` and `route/route_test.go` gain host parsing, matching, and
  URL building.
- `app.go` gains host route groups, host extraction, precedence, and dispatch
  fallback.
- `app_test.go` or a new `host_routing_test.go` gains host precedence,
  parameter, catch-all, fallback, and round-trip tests.
- `examples/hello` registers a tenant host route and links to it.
- `README.md` and `ROADMAP.md` 6.5 are updated.
