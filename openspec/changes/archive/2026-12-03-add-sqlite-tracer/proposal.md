# Proposal

## Why

Stargo can write spans to NDJSON and ship them to an OTLP collector, but it
cannot keep traces in a local database that a developer or tool can query while
the process runs.
Answering "what did the last failed request do?" or "show this trace as a tree"
requires parsing a rotating text file, and a collector is a heavier dependency
than a local SQLite file.
Stario provides a SQLite tracer, and stargo should offer the same queryable local
store without adding a database driver to the framework module.

## What Changes

- Add a trace destination that stores finished spans in a SQL table through a
  caller-supplied `*sql.DB`.
- Create an idempotent schema with a validated table name, a trace index, and
  JSON columns for attributes and events.
- Batch inserts into one statement per batch, bound the queue, and count write
  and serialization errors without blocking `Span.End`.
- Expose options for the table name and prefix, batch size, flush interval,
  queue size, and an error hook.
- Expose the error count and last error for diagnostics.
- Add query helpers for recent traces and for the spans of one trace, with
  documented SQL examples for a recent trace and a span tree join.
- Add tests with a fake `database/sql` driver covering schema creation, inserts,
  batching, attribute and event round-trips, error counting, concurrent writes,
  and close draining.
- Document the schema, options, and query examples in the package docs and the
  README.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `tracing`: adds a SQL trace destination, its schema, batching and error
  accounting, and its query surface.

## Impact

- `trace/`: a new SQL store, options, query helpers, and tests; existing
  destinations are unchanged.
- `trace/doc.go` and `README.md`: schema and query documentation.
- `examples/chat-room`: an optional SQL destination on the example's existing
  SQLite database.
- No new module dependency: the caller supplies the `*sql.DB`.
