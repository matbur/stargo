# Tasks

## 1. SQL store and schema

- [x] 1.1 Add `SQLStore`, `DefaultSQLTable`, the table name and prefix options, the database and identifier validation, and the `SQL` tracer option; verify with tests for nil databases, invalid names, defaults, and combining the destination with another sink.
- [x] 1.2 Add idempotent table and index creation with JSON attribute and event columns; verify with a fake driver test that setup runs the expected statements and repeats without error.
- [x] 1.3 Add the `database/sql` fake driver in the test package with exec hooks, error injection, and query rows; verify the helper itself by inserting and querying a row.

## 2. Batching and accounting

- [x] 2.1 Implement the bounded queue, batch and flush-interval options, multi-row insert, and non-blocking enqueue; verify with tests for batch-size flush, interval flush, dropped spans on a full queue, and concurrent writes.
- [x] 2.2 Serialize attributes and events to JSON and populate every schema column; verify with a test that inspects inserted arguments and decodes the JSON back to the original values.
- [x] 2.3 Add the error counter, last error, and error hook, and count failed or dropped records; verify with a test that injects an insert failure and checks the counter, hook, and dropped spans.
- [x] 2.4 Implement close draining and the bounded drain timeout; verify with a test that closes with queued and batched spans and observes every row inserted.

## 3. Query helpers and docs

- [x] 3.1 Add `RecentTraces` and `SpansForTrace` with JSON decoding and deterministic ordering; verify with fake-driver tests for both helpers and for malformed JSON.
- [x] 3.2 Document the schema, options, setup order, and SQL examples for a recent trace and a span tree join in `trace/doc.go` and the README tracing section; verify the documented statements match the implemented columns.

## 4. Example and verification

- [x] 4.1 Wire the chat-room example so an optional environment setting stores traces in its existing SQLite database while the TTY destination still works from the environment; verify the example vets, tests, and builds.
- [x] 4.2 Run `gofmt -l .`, `go vet ./...`, and `go test -count=1 ./...` from the repository root; verify gofmt is silent and every test passes.
- [x] 4.3 Run `gofmt -l .`, `go vet ./...`, and `go test -race -count=1 ./trace`; verify the race run passes.
- [x] 4.4 Run `gofmt -l .`, `go vet ./...`, and `go test ./...` in `examples/chat-room`; verify gofmt is silent and every test passes.
- [x] 4.5 Run `openspec validate add-sqlite-tracer --strict`; verify it passes.

## Workflow follow-up

- Sync the delta spec into the main tracing spec.
- Archive the change.
- Do not commit; leave the work for review.
