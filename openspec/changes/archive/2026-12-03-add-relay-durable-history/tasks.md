# Tasks

## 1. History store contract and relay reload

- [x] 1.1 Add `relay.HistoryStore`, `relay.StoredEvent`, and `relay.WithPersistentHistory`, and verify the relay package compiles
- [x] 1.2 Add `relay.Open` and `relay.OpenWithTransport`, reload the retained window at construction, and verify a restart test replays retained events and continues cursors
- [x] 1.3 Append local and injected events to the store with the configured retention bound, and verify replay after a restart still returns ordered events
- [x] 1.4 Count append failures and expose the last error without failing delivery, and verify a failing store still delivers and reports the failure
- [x] 1.5 Reject a persistent store without a positive history size and verify construction returns an error

## 2. SQL history store

- [x] 2.1 Add `relay.SQLHistoryStore` with SQLite and Postgres dialects, table and scope options, and validation, and verify constructor and query-formatting tests
- [x] 2.2 Add the idempotent schema, scoped append with retention pruning, and ordered load, and verify scoped round-trip behavior with a store test double or driver-level test
- [x] 2.3 Document the schema and multi-process scope rule in package docs, and verify `go doc` renders the new contract

## 3. Chat-room example

- [x] 3.1 Add the relay scope configuration and construct the chat-room relay on durable SQLite history, and verify the example builds
- [x] 3.2 Add a restart test that publishes, reopens the relay against the same database, and verifies replay, and verify it passes with `go test -race`
- [x] 3.3 Update the chat-room README with persistence, scope, and cluster notes, and verify the documented commands match the configuration

## 4. Documentation and verification

- [x] 4.1 Update `README.md` and `ROADMAP.md` for durable relay history, and verify the status text no longer lists the change as remaining
- [x] 4.2 Run `go test ./...`, `go vet ./...`, and `openspec validate add-relay-durable-history --strict`, and fix any failures
- [x] 4.3 Run the chat-room example tests and build, and verify no new dependency reached the framework module

## Workflow follow-up

- Archive the change after implementation and verification.
- Sync the delta spec into the main relay spec.
- Commit the change when the user asks for it.
