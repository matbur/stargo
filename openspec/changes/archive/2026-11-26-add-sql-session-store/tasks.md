# Tasks

## 1. SQL store core

- [x] 1.1 Implement `SQLStore` with `Load`, `Save`, `Delete`, `EnsureSchema`, and `Sweep`, using JSON values and Unix-nanosecond timestamps; verify the update-then-insert retry and expiry-on-load paths with tests
- [x] 1.2 Add the table-name validator and `WithSQLTable`; verify valid identifiers pass and empty, spaced, dotted, and punctuation names fail
- [x] 1.3 Add the dialect option for `?` and `$N` placeholders; verify argument rewriting and that SQLite/MySQL stay unchanged
- [x] 1.4 Add package documentation for the store, schema, JSON caveat, and sweep; verify `go doc ./session` renders the new symbols

## 2. Auth example module

- [x] 2.1 Add `examples/auth/go.mod` and `go.sum` with a `replace` to the root module and SQLite, and verify `cd examples/auth && go build ./...` succeeds
- [x] 2.2 Change `newApp` to accept a `session.Store`, open SQLite in `main` from `AUTH_DB`, call `EnsureSchema`, and close the database; verify login, logout, and the protected page still pass
- [x] 2.3 Add SQLite integration tests for the SQL store inside the auth module: save/load round trip, restart with a reopened database, expired load, delete, sweep, and custom table; verify they pass under `-race`
- [x] 2.4 Update `examples/auth/README.md` with the durable store, `AUTH_DB`, restart persistence, and the separate-module rationale; verify the documented commands run

## 3. Documentation and roadmap

- [x] 3.1 Add a README "Sessions" subsection for the SQL store with schema, table option, dialect, and JSON caveat; verify snippets match the example
- [x] 3.2 Update the examples table and module note in `README.md`, plus `Makefile` `run-auth` and `test-examples` targets; verify `make run-auth` and `make test-examples`
- [x] 3.3 Update `ROADMAP.md` 5.4 and the status summary to mark the durable SQLite session store done; verify only cross-process relay transports remain

## 4. Integration

- [x] 4.1 Run `go test ./...`, `go vet ./...`, `go test -race ./session`, and the auth module gate; verify all pass
- [x] 4.2 Run `openspec validate add-sql-session-store --strict` and fix any spec warnings; verify it passes

## Workflow follow-up

- Archive the change with `openspec archive add-sql-session-store`.
- Sync the delta into the main `sessions` spec and verify the result.
- Commit the implementation, example, specs, and roadmap updates.
