# Spec Delta

## ADDED Requirements

### Requirement: Persistent history store contract
A relay SHALL accept a history store that loads retained events and appends one
encoded event with a retention bound. The store SHALL be independent of the
relay's value type, so the caller encodes and decodes values.

#### Scenario: Append on publish
- **WHEN** a relay with a history store publishes a value
- **THEN** the store receives one record with the local cursor, subject, origin,
  and encoded value

#### Scenario: Retention bound
- **WHEN** the store already holds the configured number of retained events and
  another event is appended
- **THEN** the store removes the oldest event so the bound holds

#### Scenario: Load in publication order
- **WHEN** the store is asked for events after a cursor
- **THEN** it returns the matching retained events in ascending cursor order

### Requirement: Durable history reload
A relay constructed with a history store SHALL load the retained events before
accepting publications, fill its replay window from them, and continue cursors
after the newest stored event.

#### Scenario: Cursor continuity
- **WHEN** a relay with retained events up to cursor `10` starts again with the
  same store
- **THEN** its next published event has cursor `11`

#### Scenario: Replay after restart
- **WHEN** a client resumes from a cursor inside the stored window after a
  restart
- **THEN** `SubscribeFrom` replays the retained events published after that
  cursor

#### Scenario: Evicted cursor after restart
- **WHEN** a client resumes from a cursor older than the oldest stored event
- **THEN** `SubscribeFrom` returns `ErrHistoryEvicted` and registers nothing

#### Scenario: Load failure
- **WHEN** the store cannot load its records
- **THEN** construction fails instead of starting with a silently truncated
  window

### Requirement: Persistence failure reporting
A relay with a history store SHALL keep delivering events when a store append
fails, and SHALL expose the failure count and the most recent error so an
operator can detect a broken store.

#### Scenario: Delivery continues
- **WHEN** the store rejects an append
- **THEN** local subscribers still receive the event

#### Scenario: Failure visible
- **WHEN** the store rejects an append
- **THEN** the relay reports one more failure and returns the last error

### Requirement: SQL history store
The relay package SHALL provide a `database/sql` history store with SQLite and
Postgres dialects, an idempotent schema, a configurable table, and a scope that
separates relays sharing one table.

#### Scenario: Scoped rows
- **WHEN** two stores with different scopes share one table
- **THEN** each loads and prunes only its own records

#### Scenario: Schema is idempotent
- **WHEN** the schema is applied twice
- **THEN** the second application succeeds

#### Scenario: Invalid configuration
- **WHEN** the database is nil, the table name is not a plain identifier, or the
  scope is empty
- **THEN** constructing the store fails

#### Scenario: Encoded value round trip
- **WHEN** an event is appended and loaded again
- **THEN** the returned payload decodes to the original value

## MODIFIED Requirements

### Requirement: Process-local scope
The relay SHALL deliver and replay values published in one process by default. A relay MAY be constructed with a transport, in which case it SHALL forward local publications through that transport and inject matching remote events into its own cursors, history, and subscriptions. A relay MAY be constructed with a history store, in which case retained events SHALL also survive a restart. History SHALL remain bounded, and a relay without a history store SHALL NOT provide durability.

#### Scenario: No persistence
- **WHEN** no subscriber exists at publish time and history is disabled
- **THEN** the value is discarded

#### Scenario: No transport
- **WHEN** a relay has no transport and publishes a value
- **THEN** the value is delivered only to subscriptions in that process

#### Scenario: Retention is not durability
- **WHEN** a relay has in-memory history and no history store, and the process
  restarts
- **THEN** previously retained events are unavailable for replay

#### Scenario: Retention with durability
- **WHEN** a relay has a history store and the process restarts
- **THEN** the retained window and its cursors are available for replay

#### Scenario: Transport forwards and injects
- **WHEN** a relay with a transport publishes a value and another relay on the same transport receives it
- **THEN** the receiving relay delivers the value to its own subscriptions and records it in its own history
