# Tasks

## 1. Scope registration and ordering

- [x] 1.1 Add the scope registry and `App.UseAt` with path validation and
      trailing-slash normalization; verify invalid patterns panic.
- [x] 1.2 Resolve matching scopes per request, sort them stably by prefix
      length, and apply them inside global middleware; verify nested and
      same-prefix ordering with tests.
- [x] 1.3 Verify the prefix boundary with a test where `/api` does not match
      `/apix`.

## 2. Route middleware

- [x] 2.1 Add a variadic middleware parameter to `App.Handle`,
      `App.HandleFunc`, and `App.HandleHTTP` and apply it inside every matching
      scope.
- [x] 2.2 Verify route middleware ordering and a middleware that rejects
      before the handler with tests.
- [x] 2.3 Verify existing registrations without middleware still compile and
      behave unchanged.

## 3. Documentation and example

- [x] 3.1 Add a scoped middleware to `examples/hello/app` and a test that
      observes it.
- [x] 3.2 Document scoped and route middleware in `README.md`.
- [x] 3.3 Update `ROADMAP.md` 6.4 and the backlog order.

## 4. Verification

- [x] 4.1 Run `gofmt -l .`, `go vet ./...`, `go test ./...`, `make
      test-examples`, and `openspec validate add-scoped-middleware --strict`.

## Workflow follow-up

- Sync the delta spec into the main `http-app` spec.
- Archive the change.
- Commit the implementation, example, specs, and roadmap updates.
