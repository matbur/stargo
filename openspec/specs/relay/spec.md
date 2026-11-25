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
The relay SHALL deliver and replay only values published in one process. History SHALL be bounded and in memory, and the relay SHALL NOT provide durability or cross-process delivery.

#### Scenario: No persistence
- **WHEN** no subscriber exists at publish time and history is disabled
- **THEN** the value is discarded

#### Scenario: Retention is not durability
- **WHEN** the process restarts
- **THEN** previously retained events are unavailable for replay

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
