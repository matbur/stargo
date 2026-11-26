# Design

## Context

See `proposal.md` for motivation. The existing `session.Store` contract is three
methods over `Record{Values map[string]any, Created, Expires}`. `MemoryStore`
already implements lazy expiry on `Load` and a bulk `Sweep`. The auth example
is the only session consumer and currently lives in the root module, whose
README promises two runtime dependencies.

The chat-room example is already a separate module precisely so SQLite never
enters the framework's module graph. The durable store follows the same rule.

## Goals / Non-Goals

**Goals:**

- A reusable `session.SQLStore` that any `*sql.DB` can back.
- SQL that works on SQLite, PostgreSQL, and MySQL without dialect-specific
  upsert syntax.
- Real SQL tests against SQLite without adding a driver to the root module.
- A runnable auth example whose logins survive a restart.

**Non-Goals:**

- Connection management, pooling, or opening the database for the application.
- Automatic migrations beyond creating the one table.
- Redis or other non-SQL stores.
- Changing session expiration, rotation, or cookie behavior.

## Decisions

### Portable update-then-insert instead of an upsert

`INSERT ... ON CONFLICT` works on SQLite and PostgreSQL but not MySQL;
`ON DUPLICATE KEY UPDATE` is MySQL-only. The store therefore runs
`UPDATE`, and only when no row changed runs `INSERT`. If the insert loses a
race with a concurrent writer, it retries the update once. This keeps one SQL
shape for every dialect and needs no dialect-specific statement text.

Alternative: a dialect enum that selects full statement text. Rejected because
it triples the statement strings for no behavioral gain.

### Dialect option only changes placeholders

SQLite and MySQL use `?`; PostgreSQL uses `$1`, `$2`, and so on. The store
keeps a placeholder function per dialect and rewrites the shared query text
before execution. Queries contain no `?` inside string literals, so a simple
left-to-right replacement is safe.

### JSON values and Unix-nanosecond timestamps

`Record.Values` is documented as JSON-friendly for durable stores, and `auth`
already stores its user as a JSON string. The store marshals the map into a
text column and unmarshals on load. Times become `int64` nanoseconds, which
every driver scans without a `time.Time` conversion. This means a loaded map
holds JSON-decoded values, not the original Go types; callers that need a
struct must decode it themselves, as `auth` does.

### Explicit schema creation

`NewSQLStore` does not touch the database. `EnsureSchema` runs an idempotent
`CREATE TABLE IF NOT EXISTS`, so an application controls when DDL happens and
startup failures stay explicit. The default table is `stargo_sessions` with
`id VARCHAR(255) PRIMARY KEY`, `data TEXT`, `created BIGINT`, and
`expires BIGINT`.

### Table names are validated identifiers

The table name is interpolated into DDL and DML, so `NewSQLStore` accepts only
`[A-Za-z_][A-Za-z0-9_]*`. Anything else is an error. This rules out qualified
names such as `schema.table`; an application that needs one can create a view.

### The auth example moves to its own module

The example opens SQLite, so it follows the chat-room precedent: its own
`go.mod` with a `replace` to the root module. The app accepts a `session.Store`
so tests keep using `MemoryStore`; `main` opens SQLite, calls `EnsureSchema`,
and passes the SQL store. The default database stays `:memory:` so behavior is
unchanged, and `AUTH_DB` points at a file to show persistence.

## Risks / Trade-offs

- **JSON round-trip loses Go types** → Documented on `Record` and in the
  README; `auth` already stores a JSON string, so the example is unaffected.
- **Update-then-insert costs two statements for new sessions** → New sessions
  are rarer than updates, and correctness beats a single round trip.
- **In-memory SQLite is per-connection** → The example sets one connection for
  `:memory:`, matching the chat-room helper.
- **No automatic expiry sweep** → `Load` drops an expired row and `Sweep` is
  available; a long-running process calls it periodically, like `MemoryStore`.
- **Table name restriction blocks schemas** → Accepted for safety; a view or a
  search path covers the rare case.
