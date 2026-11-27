# Spec Delta

## MODIFIED Requirements

### Requirement: Process-local scope
The relay SHALL deliver and replay values published in one process by default. A relay MAY be constructed with a transport, in which case it SHALL forward local publications through that transport and inject matching remote events into its own cursors, history, and subscriptions. History SHALL remain bounded and in memory, and a relay without a transport SHALL NOT provide durability or cross-process delivery.

#### Scenario: No persistence
- **WHEN** no subscriber exists at publish time and history is disabled
- **THEN** the value is discarded

#### Scenario: No transport
- **WHEN** a relay has no transport and publishes a value
- **THEN** the value is delivered only to subscriptions in that process

#### Scenario: Retention is not durability
- **WHEN** the process restarts
- **THEN** previously retained events are unavailable for replay

#### Scenario: Transport forwards and injects
- **WHEN** a relay with a transport publishes a value and another relay on the same transport receives it
- **THEN** the receiving relay delivers the value to its own subscriptions and records it in its own history

## ADDED Requirements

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
