# Tasks

## 1. Route host patterns

- [x] 1.1 Parse `//host/path` targets in `route.New` and expose `Host` and
      `Target`; keep plain `/path` targets hostless.
- [x] 1.2 Parse exact, `{name}`, and terminal `{name...}` host labels, lowercase
      exact labels, validate malformed and duplicate placeholders, and count
      host placeholders in `HasParams`.
- [x] 1.3 Build `//host/path` hrefs from positional values, with host values
      first, and reject values that would alter the host structure.

## 2. Host-aware dispatch

- [x] 2.1 Group host-qualified handles into per-host muxes and record their
      canonical host and precedence.
- [x] 2.2 Dispatch an exact host before parameterized hosts and the hostless
      mux; try parameterized groups by precedence.
- [x] 2.3 Expose matched host placeholder values through request path values and
      strip the request port and lowercase the host.
- [x] 2.4 Fall back to hostless routes when no host group matches the path.

## 3. Example and documentation

- [x] 3.1 Register a tenant host route in `examples/hello` and link to it from
      the page.
- [x] 3.2 Test the example host route and its link.
- [x] 3.3 Document host patterns, dispatch precedence, fallback, and href
      shapes in `README.md`.
- [x] 3.4 Update `ROADMAP.md` 6.5 and the backlog status.

## 4. Verification

- [x] 4.1 Run `gofmt -l .`, `go vet ./...`, `go test ./...`, and
      `make test-examples`.
- [x] 4.2 Run `openspec validate add-host-routing --strict`.

## Workflow follow-up

- Sync the delta spec into the main `http-app` spec.
- Archive the change.
- Commit the implementation, example, specs, and roadmap updates.
