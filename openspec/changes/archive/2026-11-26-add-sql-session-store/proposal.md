# Proposal

## Why

Sessions survive requests but not a process restart, because the only shipped
store is in memory. Roadmap item 5.4 still lists a durable session store, and
the auth example currently loses every login when the process stops. A small
SQL store over `database/sql` closes that gap without making SQLite a
dependency of the framework.

## What Changes

- Add `session.SQLStore`, a `Store` implementation over `*sql.DB` that keeps
  values as JSON and timestamps as Unix nanoseconds.
- Add `EnsureSchema` for the default table, a configurable table name, and a
  dialect option for `?` and `$N` placeholders.
- Add `Sweep` for bulk expiry, and lazy expiry on `Load` like `MemoryStore`.
- Move `examples/auth` into its own Go module and back it with SQLite, so the
  framework module keeps its two runtime dependencies.
- Persist logins across restarts in the auth example through `AUTH_DB`.
- Update `README.md`, the auth example README, `Makefile`, and `ROADMAP.md`.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `sessions`: the store contract gains a reusable SQL implementation with
  schema creation, dialect-aware placeholders, and bulk expiry.

## Impact

- New `session/sqlstore.go` and unit tests.
- `examples/auth` becomes a separate Go module that depends on
  `modernc.org/sqlite`; its app accepts a `session.Store` and its main opens
  SQLite.
- SQL integration tests run inside the auth example module, so the root module
  still has no database driver dependency.
- `Makefile`, root `README.md`, `examples/auth/README.md`, and `ROADMAP.md`.
