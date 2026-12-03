# Proposal

## Why

Roadmap item 5.5 leaves one replay gap: `relay.WithHistory` keeps events in
memory, so a restart erases the replay window and a browser that reconnects
after a deploy falls back to a full render. The relay already owns cursors and
the `SubscribeFrom` contract; what is missing is a seam that reloads the window
and continues the cursor sequence from storage.

## What Changes

- Add `relay.HistoryStore`, a small non-generic contract for loading retained
  event records and appending one encoded record with a retention bound.
- Add `relay.WithPersistentHistory` and `relay.Open` /
  `relay.OpenWithTransport`; construction reloads the retained window,
  continues cursors after the newest stored event, and records every local or
  injected publication.
- Add `relay.SQLHistoryStore` over `database/sql`, with SQLite and Postgres
  dialects, an idempotent schema, a configurable table, and a scope so several
  relays can share one table.
- Surface persistence failures on the relay without blocking delivery, so a
  broken store degrades to in-memory replay instead of failing publishes.
- Run the chat-room example on durable history: its SQLite database keeps the
  relay window, and clustered processes use distinct scopes.
- Update the relay spec, package docs, README, chat-room README, and roadmap.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `relay`: history can be loaded from and appended to a store, cursors continue
  after a restart, persistence failures are observable, and the SQL adapter's
  schema, dialects, and scope rules are defined.

## Impact

- New `relay/historystore.go`, `relay/sqlstore.go`, and tests.
- `relay/relay.go`, `relay/doc.go`, and relay tests for construction, reload,
  restart, eviction, and write failure.
- `examples/chat-room`: configuration, relay construction, README, and a
  restart test.
- `README.md` and `ROADMAP.md`.
- No new framework dependency; the SQL adapter uses `database/sql` only, and
  the example already carries the SQLite driver.
