# relay Specification

## Purpose

Defines the in-process publish/subscribe used to wake live page handlers when shared state changes, with bounded, coalescing delivery, cursor-stamped events, and replay for reconnecting clients.

## Requirements

### Requirement: Subject publication
A publisher SHALL publish a value to an exact dotted subject, and publication SHALL NOT block on slow subscribers.

#### Scenario: Publish returns immediately
- **WHEN** a subscriber is not reading and a publisher publishes
- **THEN** the publish call still returns without waiting for that subscriber

#### Scenario: Multiple subscribers
- **WHEN** two subscriptions match a published subject
- **THEN** both observe the value

### Requirement: Subscription patterns
A subscription SHALL match an exact subject, a trailing wildcard `prefix.*`, or the global wildcard `*`.

#### Scenario: Exact match
- **WHEN** a subscription uses `room.7.message` and that subject is published
- **THEN** the subscription receives the value

#### Scenario: Prefix match
- **WHEN** a subscription uses `room.7.*` and `room.7.typing` is published
- **THEN** the subscription receives the value

#### Scenario: Prefix boundary
- **WHEN** a subscription uses `ab.*` and `abc.x` is published
- **THEN** the subscription receives nothing

#### Scenario: Global match
- **WHEN** a subscription uses `*` and any subject is published
- **THEN** the subscription receives the value

### Requirement: Per-subject coalescing
A subscription SHALL hold at most one pending value per subject, and a newer value for the same subject SHALL replace the older pending one.

#### Scenario: Latest value wins
- **WHEN** two values are published to the same subject before the subscriber reads
- **THEN** the subscriber reads only the newer value

#### Scenario: Distinct subjects kept
- **WHEN** values are published to two different subjects before the subscriber reads
- **THEN** the subscriber reads both

### Requirement: Bounded pending values
A subscription SHALL support a maximum number of pending subjects, dropping the oldest pending subject when the limit is exceeded and counting the drop.

#### Scenario: Limit exceeded
- **WHEN** the pending limit is `1` and values arrive for two subjects
- **THEN** only the newest subject remains pending and the drop counter increases

### Requirement: Subscription lifecycle
A subscription SHALL be closable and SHALL stop receiving values after it is closed.

#### Scenario: Closed subscription
- **WHEN** a subscription is closed and its subject is published
- **THEN** the closed subscription receives nothing and does not block the publisher

### Requirement: Read waits for work
Reading from a subscription SHALL block until a value is pending or the caller's context is cancelled.

#### Scenario: Context cancellation
- **WHEN** the caller's context is cancelled while a read is waiting
- **THEN** the read returns immediately with the context error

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

### Requirement: Event cursors
The relay SHALL assign a monotonically increasing cursor to every published value, starting at `1`, and SHALL return the cursor from `Publish`. A cursor SHALL be comparable and stable for the lifetime of the relay.

#### Scenario: Cursor per publish
- **WHEN** two values are published in sequence
- **THEN** the second cursor is exactly one greater than the first

#### Scenario: Cursor returned to the publisher
- **WHEN** a value is published
- **THEN** `Publish` returns the cursor assigned to that value

#### Scenario: Cursor string form
- **WHEN** an event's string form is requested
- **THEN** it is the decimal representation of the cursor, suitable as an SSE event id

### Requirement: Opt-in bounded history
A relay SHALL retain the most recent published events only when history is enabled at construction, keeping at most the configured number of events in publication order across all subjects.

#### Scenario: History disabled by default
- **WHEN** a relay is created without history options and a resuming subscription asks for an older cursor
- **THEN** the relay reports `ErrHistoryEvicted`

#### Scenario: Bounded retention
- **WHEN** more events are published than the configured history size
- **THEN** only the newest configured number of events remain available for replay

#### Scenario: Order preserved
- **WHEN** retained events are replayed
- **THEN** they arrive in publication order

### Requirement: Resuming a subscription
`SubscribeFrom` SHALL atomically register a subscription and queue the retained events matching its pattern that were published after the given cursor, before any live delivery. A cursor of `0` SHALL mean no replay. A cursor at or beyond the newest published cursor SHALL replay nothing and continue live.

#### Scenario: Gap replayed
- **WHEN** a subscription resumes after a cursor and three retained events match its pattern
- **THEN** the three events are delivered in publication order before any newer live event

#### Scenario: No cursor
- **WHEN** a subscription resumes with cursor `0`
- **THEN** no retained event is replayed and only live values are delivered

#### Scenario: Already current
- **WHEN** a subscription resumes with the newest cursor
- **THEN** no retained event is replayed

#### Scenario: Pattern filter
- **WHEN** retained events belong to subjects outside the subscription's pattern
- **THEN** only the matching retained events are replayed

#### Scenario: No gap between replay and live
- **WHEN** a value is published while a resuming subscription is being registered
- **THEN** the value is delivered exactly once, either in the replay or as a live value

### Requirement: Replay cursor eviction
When the requested cursor is older than the retained history, or history is disabled, the relay SHALL fail the resume with `ErrHistoryEvicted` and register no subscription, so the caller can render the full state and subscribe live.

#### Scenario: Cursor older than history
- **WHEN** resuming from a cursor that was already evicted
- **THEN** `SubscribeFrom` returns `ErrHistoryEvicted` and no subscription

#### Scenario: Recovery
- **WHEN** the caller receives `ErrHistoryEvicted` and subscribes without replay
- **THEN** live delivery starts from the next published value

### Requirement: Replay delivery semantics
Replayed events SHALL be delivered losslessly and in order; live delivery SHALL keep per-subject coalescing. Replay SHALL be at most once per subscription and MAY repeat a value whose subject also has a live value pending, so consumers SHALL apply patches idempotently.

#### Scenario: Replay not coalesced
- **WHEN** retained events for the same subject are replayed
- **THEN** every retained event is delivered rather than only the newest

#### Scenario: Live coalescing unchanged
- **WHEN** live values for one subject arrive faster than the subscriber reads
- **THEN** only the newest live value for that subject is delivered

### Requirement: Subscription inventory
A relay SHALL expose the distinct subscription patterns that currently have at
least one active subscription, sorted for stable display.

#### Scenario: Active patterns listed
- **WHEN** subscriptions for `room.7.message`, `room.7.*`, and `room.7.*` are active
- **THEN** the inventory lists `room.7.*` and `room.7.message` once each in sorted order

#### Scenario: Closed subscription removed
- **WHEN** the only subscription for a pattern is closed
- **THEN** that pattern no longer appears in the inventory

#### Scenario: No subscriptions
- **WHEN** the relay has no active subscriptions
- **THEN** the inventory is empty rather than nil

#### Scenario: Inventory does not replay
- **WHEN** the inventory is read
- **THEN** it does not consume, drop, or reorder any pending value

### Requirement: Transport contract
A transport SHALL publish an event, receive events matching a pattern until its context is cancelled or it is closed, and close its resources. Receive SHALL call its delivery callback sequentially for each event.

#### Scenario: Publish and receive
- **WHEN** an event is published to a transport and a receiver subscribes to a matching pattern
- **THEN** the receiver's callback is called once with that event

#### Scenario: Pattern filtering
- **WHEN** a receiver subscribes to `room.7.*` and events are published to `room.7.message` and `room.8.message`
- **THEN** the callback receives only the `room.7.message` event

#### Scenario: Context cancellation
- **WHEN** the receiver's context is cancelled
- **THEN** receive returns without calling the callback again

### Requirement: Transport construction and origin
A relay SHALL accept a transport at construction and SHALL stamp every locally published event with an origin. The origin SHALL be explicit through an option or generated uniquely when a transport is present.

#### Scenario: Explicit origin
- **WHEN** a relay is constructed with origin `node-a`
- **THEN** events it publishes carry origin `node-a`

#### Scenario: Generated origin
- **WHEN** a relay with a transport is constructed without an origin
- **THEN** it has a non-empty origin and events it publishes carry it

### Requirement: Echo suppression
A relay with a transport SHALL ignore a received event whose origin equals its own, so a transport that echoes an event back to its publisher does not produce a second local delivery.

#### Scenario: Own event echoed
- **WHEN** a relay publishes an event and the transport echoes it back
- **THEN** the relay's subscriptions receive the event once

#### Scenario: Remote event accepted
- **WHEN** a relay receives an event whose origin differs from its own
- **THEN** the event is injected and delivered

### Requirement: Relayed publication
A relay SHALL expose a way to publish an event with an explicit origin, so a transport can relay another process's event without claiming it locally. Such a publication SHALL be forwarded like a local publication.

#### Scenario: Hub preserves the publisher origin
- **WHEN** a hub receives an event with origin `node-b` and relays it
- **THEN** the relayed event keeps origin `node-b`

### Requirement: Remote injection semantics
A received event SHALL be assigned a fresh local cursor, recorded in local history when enabled, and delivered under the same coalescing and replay rules as a local publication. Received cursors SHALL NOT be reused as local cursors.

#### Scenario: Local cursor assigned
- **WHEN** a relay receives an event carrying cursor `42` from another process and its newest local cursor is `7`
- **THEN** the injected event carries cursor `8`

#### Scenario: Injected events are replayable locally
- **WHEN** a relay with history receives an event and a subscription later resumes from an earlier cursor
- **THEN** the injected event is replayed like a locally published one

#### Scenario: Coalescing applies
- **WHEN** two remote events for the same subject arrive before the subscriber reads
- **THEN** the subscriber reads only the newer one

### Requirement: In-memory transport
The relay package SHALL provide an in-memory transport that fans out events to matching receivers without waiting for a slow receiver, dropping for that receiver when its buffer is full.

#### Scenario: Fan-out
- **WHEN** two receivers subscribe to a memory transport and an event is published
- **THEN** both callbacks receive it

#### Scenario: Slow receiver
- **WHEN** a receiver does not read and its buffer fills
- **THEN** publication still returns and later events for that receiver may be dropped

### Requirement: HTTP transport
The relay package SHALL provide an HTTP transport with a hub handler and a client. The handler SHALL accept a JSON publication and stream matching events as Server-Sent Events. The client SHALL implement the transport contract and reconnect until its context is cancelled or it is closed.

#### Scenario: Round trip over HTTP
- **WHEN** a node publishes an event through an HTTP client and another node is subscribed to the hub
- **THEN** the other node receives the event

#### Scenario: Invalid publication rejected
- **WHEN** the hub receives a publication with an invalid subject or malformed JSON
- **THEN** it answers `400` and publishes nothing

#### Scenario: Invalid pattern rejected
- **WHEN** the hub receives a subscription with an invalid pattern
- **THEN** it answers `400` and registers no subscription

### Requirement: Transport lifecycle
A relay constructed with a transport SHALL stop forwarding, stop receiving, and close the transport when closed. Closing SHALL be safe to call more than once and SHALL return after the transport goroutines stop.

#### Scenario: Close stops delivery
- **WHEN** a relay with a transport is closed
- **THEN** it stops forwarding local publications and stops injecting remote events

#### Scenario: Repeated close
- **WHEN** close is called twice
- **THEN** the second call is harmless

### Requirement: Cross-process delivery semantics
Cross-process delivery SHALL be at most once for the in-memory and HTTP transports. Ordering SHALL be preserved within a subject as delivered by the transport, and SHALL NOT be promised across subjects or across processes. Cursors SHALL remain relay-local and SHALL NOT be compared across processes.

#### Scenario: Cursors are local
- **WHEN** two processes publish to the same subject
- **THEN** each process's cursor sequence reflects only the events it published or received locally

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
