# Spec Delta

## ADDED Requirements

### Requirement: Test tracer lifecycle
The test helpers SHALL provide a tracer that records finished spans in memory and SHALL expose that tracer for binding to an application under test.
The recorded set SHALL be resettable, and the tracer SHALL be closable and cleaned up when the test finishes.

#### Scenario: Finished span recorded
- **WHEN** an application bound to the test tracer finishes a request
- **THEN** the tracer reports one finished span for that request

#### Scenario: Reset between assertions
- **WHEN** a caller resets the tracer after one request
- **THEN** a later query does not see spans from the earlier request

#### Scenario: Cleanup
- **WHEN** the test finishes without closing the tracer
- **THEN** the registered cleanup closes it without a leak or panic

### Requirement: Span queries
The test tracer SHALL answer span lookups by name and by trace and span id, and SHALL return the full recorded span record.
A missing span SHALL fail the test through the test interface instead of returning a zero value.

#### Scenario: Find by name
- **WHEN** a request span named `GET /rooms` is finished and the caller searches for that name
- **THEN** the query returns the recorded span with its attributes and timing

#### Scenario: Find by id
- **WHEN** a caller looks up the trace and span id from a recorded span
- **THEN** the query returns the same span

#### Scenario: Missing span
- **WHEN** a caller looks up a span that was not recorded
- **THEN** the test fails with a message naming the lookup key and the number of recorded spans

### Requirement: Event and attribute queries
The test tracer SHALL answer whether a recorded span has a named event or an attribute with an expected value.
Attribute comparison SHALL use exact Go value equality, and a nil expected value SHALL test only for presence.

#### Scenario: Event present
- **WHEN** a span records an `exception` event and the caller queries that event name
- **THEN** the query reports true and lists the event with its attributes

#### Scenario: Event absent
- **WHEN** a span has no event with the queried name
- **THEN** the query reports false

#### Scenario: Attribute value
- **WHEN** a span has `http.status` set to `200` and the caller queries that value
- **THEN** the query reports true

#### Scenario: Attribute presence
- **WHEN** a caller queries an attribute key with a nil expected value
- **THEN** the query reports whether the key exists, regardless of its value

### Requirement: Response span link
A buffered client response SHALL expose the W3C span context from its `traceparent` header, and the test tracer SHALL resolve that context to the recorded server span by trace and span id.

#### Scenario: Linked response
- **WHEN** a traced request returns a response with a `traceparent` header and the caller resolves it through the test tracer
- **THEN** the resolved span is the request span that produced the response

#### Scenario: Missing trace context
- **WHEN** a response has no valid `traceparent` header and the caller resolves it through the test tracer
- **THEN** the test fails with a message saying the response carries no valid trace context

### Requirement: Concurrent span queries
Test tracer queries SHALL be safe while several requests finish at the same time, and lookups SHALL wait briefly for the expected span to finish.

#### Scenario: Concurrent requests
- **WHEN** several traced requests run concurrently and the test waits for all responses
- **THEN** every request has one recorded span and no query races or drops a span

#### Scenario: Late finish
- **WHEN** a caller queries a span immediately after reading a response
- **THEN** the query waits for the span to finish instead of failing spuriously
