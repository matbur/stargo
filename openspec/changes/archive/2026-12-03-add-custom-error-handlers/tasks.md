# Tasks

## 1. Error handler registration

- [x] 1.1 Add not-found and method-not-allowed muxes with
      `App.NotFound(pattern, handler)` and
      `App.MethodNotAllowed(pattern, handler)`, rejecting nil handlers and
      non-path patterns.
- [x] 1.2 Add the buffered default response, dispatch-time unmatched detection,
      and fallback replay that preserves status, headers, and body.
- [x] 1.3 Carry allowed methods into the custom `405` adapter and preserve the
      `Allow` header when the handler leaves it untouched.
- [x] 1.4 Apply matching scoped middleware around a custom error handler and
      keep exactly one `unmatched` request span with the final status.

## 2. Response helpers

- [x] 2.1 Add `Ctx.HTMLStatus`, `Ctx.JSONStatus`, and `Ctx.TextStatus`.
- [x] 2.2 Add a default status so an error handler that writes nothing still
      answers `404` or `405` instead of `204`.

## 3. Tests

- [x] 3.1 Cover application-wide and scoped `404` handlers, precedence, a
      placeholder pattern with a path value, and the built-in fallback.
- [x] 3.2 Cover a custom `405` handler that receives allowed methods, the
      preserved `Allow` header, and the built-in fallback.
- [x] 3.3 Cover status-aware helpers and the unmatched span status.

## 4. Documentation and example

- [x] 4.1 Render branded `404` and `405` pages in `examples/hello/app` and add
      tests for both.
- [x] 4.2 Document custom error handlers in `README.md`.
- [x] 4.3 Update `ROADMAP.md` 6.4 and the backlog order.

## 5. Verification

- [x] 5.1 Run `gofmt -l .`, `go vet ./...`, `go test ./...`, `make
      test-examples`, and `openspec validate add-custom-error-handlers
      --strict`.

## Workflow follow-up

- Sync the delta spec into the main `http-app` spec.
- Archive the change.
- Commit the implementation, example, specs, and roadmap updates.
