# Spec Delta

## ADDED Requirements

### Requirement: SQL trace destination
The tracer SHALL provide a destination that stores finished spans in a SQL table
through a caller-supplied `*sql.DB`.
The framework module SHALL NOT add a database driver dependency.
The destination SHALL be combinable with the file, TTY, collector, and OTLP
destinations without changing how they write spans.

#### Scenario: Caller supplies the database
- **WHEN** a caller builds a SQL trace destination from an existing `*sql.DB` and
  configures a tracer with it
- **THEN** finished spans are inserted into the configured table through that
  database

#### Scenario: Nil database
- **WHEN** a caller builds a SQL trace destination without a database
- **THEN** construction fails with an error

#### Scenario: Other destinations unchanged
- **WHEN** a SQL destination and another destination are configured together
- **THEN** both receive every finished span

### Requirement: SQL trace schema
The SQL destination SHALL create its table and trace index idempotently when the
caller runs schema setup.
The table SHALL store trace id, span id, parent id, name, kind, status, error,
start time, end time, and attributes and events as JSON columns.
The table name SHALL accept only a plain identifier and SHALL reject other input.

#### Scenario: Idempotent setup
- **WHEN** schema setup runs more than once
- **THEN** the table and index exist and no error is returned

#### Scenario: Invalid table name
- **WHEN** a table name contains spaces, dots, punctuation, or starts with a
  digit
- **THEN** construction fails instead of building a statement from that name

#### Scenario: Attribute and event storage
- **WHEN** a span with attributes and events is inserted and read back
- **THEN** the decoded attributes and events match the original values after
  JSON encoding

### Requirement: SQL batching and accounting
The SQL destination SHALL enqueue spans through a bounded queue and insert them
from a background goroutine in batches.
A full queue SHALL drop and count spans instead of blocking `Span.End`.
Serialization and insert failures SHALL increment an error counter and invoke an
optional error hook.

#### Scenario: Batch flush
- **WHEN** enough spans are enqueued to reach the batch size
- **THEN** they are inserted together in one statement

#### Scenario: Interval flush
- **WHEN** fewer than a batch size of spans arrive and the flush interval passes
- **THEN** the pending spans are inserted

#### Scenario: Insert failure
- **WHEN** the database rejects an insert
- **THEN** the error counter increases, the error hook receives the error, and
  the affected spans are counted as dropped

#### Scenario: Full queue
- **WHEN** spans arrive faster than they can be inserted
- **THEN** excess spans are dropped and counted and span completion continues

### Requirement: SQL trace queries
The SQL destination SHALL provide query helpers for recent traces and for the
spans of one trace, and SHALL document direct SQL for a recent trace and for a
span tree join.

#### Scenario: Recent traces
- **WHEN** a caller asks for recent traces
- **THEN** the helper returns trace summaries ordered by most recent start time

#### Scenario: Spans for one trace
- **WHEN** a caller asks for the spans of one trace id
- **THEN** the helper returns the decoded span records for that trace

### Requirement: SQL shutdown drain
Closing the tracer SHALL stop accepting spans, flush every pending batch within
a bounded time, and stop the insert goroutine.

#### Scenario: Close with pending spans
- **WHEN** the tracer closes with spans still queued or batched
- **THEN** those spans are inserted before close returns
