# Tasks

## 1. Inventories

- [x] 1.1 Add `RouteInfo` and `App.Routes()` in the root package, recording patterns in `Handle`, `HandleFunc`, and `HandleHTTP`; verify with `go test ./... -run TestRoutes` covering order, raw patterns, empty inventory, and snapshot isolation
- [x] 1.2 Add `Relay.Subjects()` returning sorted distinct active patterns; verify with `go test ./relay` covering duplicates, closure, empty, and no pending-value disturbance

## 2. Inspector package

- [x] 2.1 Create `debug` with `New`, `Option`, `Enabled`, `FromEnv`, `WithRoutes`, `WithRelay`, and a disabled pass-through middleware; verify option-over-environment precedence with table tests
- [x] 2.2 Implement the buffering response writer and overlay injection before `</body>` with append fallback, escaped values, and preserved status and headers; verify HTML, no-body-close, JSON, redirect, 206, and `Content-Encoding` cases with `httptest`
- [x] 2.3 Render the self-contained overlay (request data, trace and span ids, route table, relay subjects, placeholders, `data-ignore-morph`, inline CSS and drag script) and verify required fields, placeholders, escaping, and no external references with tests

## 3. Example and documentation

- [x] 3.1 Enable the inspector in `examples/hello` behind `STARGO_DEBUG`, wiring `app.Routes` and `hub.Subjects`; verify `go test ./examples/hello/...` and a manual HTML request shows the overlay only when enabled
- [x] 3.2 Add a README "Debug inspector" section with the wiring snippet, enablement, and the production warning; verify the documented code compiles in the example
- [x] 3.3 Update `ROADMAP.md` 5.6 status to record the debug inspector as implemented and list the filesystem helpers as remaining

## 4. Integration

- [x] 4.1 Run `go test ./...`, `go vet ./...`, and `go test -race ./relay ./debug .`; verify all pass and SSE requests are never buffered

## Workflow follow-up

- Archive the change with `openspec archive add-debug-inspector`.
- Sync/verify main specs and commit the result.
