# Design

## Context

See `proposal.md` for motivation and the `tracing` delta for requirements.
The `trace` package already has an unexported `sink` interface, a bounded queue
pattern, and a `drainTimeout` shared by the writer and OTLP sinks.
The `relay` and `session` packages already accept a caller-owned `*sql.DB`,
validate table identifiers, and create idempotent schemas.
The root module deliberately has no database driver, and the chat-room example
already opens SQLite with `modernc.org/sqlite`.

## Goals / Non-Goals

**Goals:**

- Reuse the existing sink and queue conventions.
- Keep the schema small enough to read and query directly.
- Make the destination safe when the caller's database is slow or failing.
- Keep the framework module free of driver dependencies.
- Provide just enough query helpers to make the store useful from Go.

**Non-Goals:**

- A replacement for OTLP or NDJSON.
- Cross-process trace assembly or span tree reconstruction beyond helper access.
- Schema migrations, retention policies, sampling, or pruning.
- PostgreSQL support in this change.
- A database connection pool or DSN parsing; the caller owns the database.

## Decisions

### The SQL destination is a caller-constructed `trace` sink

Add `trace.NewSQLStore(db *sql.DB, opts ...SQLStoreOption) (*SQLStore, error)` and
`trace.SQL(store *SQLStore) Option`.
`SQLStore` implements the private `sink` interface and owns the queue, batching,
and insert goroutine.
The constructor validates the database and table name, because the existing
`Option` type cannot return an error.
The log destination, TTY, and OTLP APIs keep their current shape.
`FromEnv` treats a configured SQL store as an enabled destination, so a SQL-only
tracer does not return nil or open the default NDJSON file.

Alternative: a `SQLite(db) Option` constructor that panics on a bad table name.
Rejected because the existing `relay` and `session` stores return errors from
constructors, and a panic in a configuration path is harder to handle.

### One table with JSON columns

The default table is `stargo_spans`.
Columns are `span_id`, `trace_id`, `parent_id`, `name`, `kind`, `status`, `error`,
`start_ns`, `end_ns`, `duration_ns`, `attributes`, and `events`.
`span_id` is the primary key, `attributes` and `events` are `TEXT` JSON, and a
`trace_id` index supports tree queries.
`CREATE TABLE IF NOT EXISTS` and `CREATE INDEX IF NOT EXISTS` make setup
idempotent.
The table name and prefix are validated with the same plain-identifier rule used
by the relay and session stores before being interpolated into SQL.

Alternative: separate span and event tables.
Rejected because events are always read with their span and the roadmap asks for
a JSON events column; one table keeps writes and tree queries simple.

Alternative: store times as text.
Rejected because nanosecond integers sort and compare without parsing and match
the existing span record.

### Batched multi-row insert in one statement

The insert goroutine collects up to `batchSize` records, then builds one
`INSERT INTO table (...) VALUES (...), (...)` statement and executes it with
`ExecContext`.
A single statement is atomic in SQLite without an explicit transaction, keeps the
SQL statement count low, and is easy to test with a fake driver.
`batchSize` defaults to 128, `flushInterval` to one second, and `queueSize` to
4096.
The queue is bounded and `enqueue` is non-blocking, so a slow database cannot
delay `Span.End`.

Alternative: a transaction with a prepared statement per row.
Rejected because it needs begin, prepare, and commit paths in the fake driver and
does not improve correctness for this write pattern.

### Accounting through a counter and a hook

Serialization failures and insert failures increment an atomic error counter and
call the optional `WithSQLErrorHook` function.
The affected records also increase the sink drop counter, so `Tracer.DroppedSpans`
sees them like any other destination.
`Errors()` exposes the error count and `LastError()` exposes the most recent
error for diagnostics.
The store keeps the last error under a small mutex, because an `error` value
is not safely stored in an atomic pointer without extra allocation.
A hook that panics is not recovered; the hook contract says it must be quick and
must not panic.

Alternative: return errors from `Span.End`.
Rejected because `End` is fire-and-forget and the existing sinks never return an
error there.

### Query helpers decode the same record shape

`RecentTraces(ctx, limit)` groups by trace id, orders by the earliest start time
descending, and reports the trace id, start, end, span count, and error status.
`SpansForTrace(ctx, traceID)` selects rows for one trace ordered by start time and
decodes attributes and events into `SpanRecord` values.
Both helpers accept a context, use `?` placeholders, and return wrapped errors.
They are conveniences over the documented SQL, not a complete query language.

Alternative: only document SQL and provide no helpers.
Rejected because Go tools and tests should not reimplement JSON decoding and row
scanning for the common two queries.

### Close drains through the existing timeout

`close` closes the queue, waits for the goroutine, and returns a timeout error
after `drainTimeout`.
The goroutine drains the queue and inserts any remaining batch before closing
`done`.
Insert errors during the final flush are counted and sent to the hook, not
returned, so a database outage does not make shutdown fail after spans were
already lost.

## Risks / Trade-offs

- A caller can pass a database that is already closed or misconfigured.
  Mitigation: inserts count errors and invoke the hook; construction does not
  attempt a connection.
- One multi-row statement can exceed a driver's parameter limit for a large
  batch.
  Mitigation: the batch size is configurable and defaults to 128; lower it when a
  driver has a small parameter limit.
- JSON columns are not queryable without SQLite JSON functions.
  Mitigation: the common queries use indexed columns; the README shows JSON
  extraction for attribute queries.
- The caller can forget `EnsureSchema`.
  Mitigation: inserts then fail visibly through the error counter and hook, and
  the docs state the setup order.
- A slow database fills the queue and drops spans.
  Mitigation: drops are counted and the queue size is configurable; `Span.End`
  never blocks.
- A table name prefix can collide with an existing table.
  Mitigation: the caller controls the name and prefix; setup is idempotent but
  does not alter an existing incompatible table.

## Migration Plan

Add the store, options, query helpers, and tests, then document and wire the
example.
No existing destination changes, so rollback removes the new option and leaves
NDJSON, TTY, collector, and OTLP behavior untouched.
Applications opt in by constructing a store and calling `EnsureSchema` before
serving traffic.
