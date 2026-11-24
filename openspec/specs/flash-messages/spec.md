# flash-messages Specification

## Purpose

Carries one-shot notices across a redirect by storing a short queue of typed
messages in the session, with consume-on-read semantics.

## Requirements

### Requirement: Adding messages
The package SHALL append a message with a kind and text to the session-backed
queue, preserving insertion order, and SHALL ignore an empty or whitespace-only
text.

#### Scenario: Add one message
- **WHEN** a handler adds a success message
- **THEN** a later read returns it with the success kind and the trimmed text

#### Scenario: Order preserved
- **WHEN** a handler adds three messages
- **THEN** reading returns them in the order they were added

#### Scenario: Empty text
- **WHEN** the text is empty or whitespace only
- **THEN** nothing is stored

#### Scenario: Missing session
- **WHEN** a message is added without a session
- **THEN** the package returns `ErrNoSession` and stores nothing

### Requirement: Reading messages
Reading SHALL return the pending messages in order and remove them from the
session, so the same notice is shown once.

#### Scenario: Read once
- **WHEN** a page reads the messages and the next request reads again
- **THEN** the first read returns the messages and the second returns none

#### Scenario: No messages
- **WHEN** a request without pending messages reads
- **THEN** the result is empty and the session is unchanged

#### Scenario: Missing session
- **WHEN** messages are read without a session
- **THEN** the result is empty and no error occurs

### Requirement: Bounded queue
The queue SHALL keep at most a fixed number of messages, dropping the oldest
when the limit is exceeded.

#### Scenario: Limit exceeded
- **WHEN** more messages are added than the queue holds
- **THEN** reading returns only the newest messages up to the limit

### Requirement: Session storage format
Messages SHALL be stored under one session key as a JSON string, so a store that
serializes session values preserves them.

#### Scenario: Stored value
- **WHEN** a message is added
- **THEN** the session holds a single string value under the flash key

#### Scenario: Malformed stored value
- **WHEN** the stored value is not valid JSON
- **THEN** reading reports no messages and removes the key instead of failing
