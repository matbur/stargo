# streaming-responses Specification

## Purpose
Lets a handler produce a response body progressively, with explicit header,
flush, close, and abort control, while the framework keeps response state
consistent with whole-body helpers and compression.

## Requirements

### Requirement: Streaming writer
The request context SHALL provide a streaming response writer whose methods
send headers, write body chunks, flush buffered bytes, close the response, and
abort it. The writer SHALL expose the response header map before the response
starts.

#### Scenario: Progressive body
- **WHEN** a handler writes a chunk, flushes it, and writes another chunk
- **THEN** the client receives the first chunk before the handler returns

#### Scenario: Implicit status
- **WHEN** a handler writes or flushes before calling `WriteHeader`
- **THEN** the response starts with status `200`

#### Scenario: Custom status and headers
- **WHEN** a handler sets a header and calls `WriteHeader` with `201` before
  writing
- **THEN** the response has status `201`, carries that header, and streams the
  body

#### Scenario: Known length
- **WHEN** a handler sets `Content-Length` before the first write
- **THEN** the response keeps that length and does not stream a longer body

#### Scenario: Unknown length
- **WHEN** a handler streams without setting `Content-Length`
- **THEN** the response uses chunked framing

#### Scenario: HEAD request
- **WHEN** a handler streams an answer to a `HEAD` request
- **THEN** the response carries the status and headers but no body

### Requirement: Response states
The writer SHALL report whether it is idle, started, complete, aborted, or
disconnected because the client is gone. `Close` SHALL complete a started
response and SHALL start and complete an idle response with status `200`.

#### Scenario: State after start
- **WHEN** a handler calls `WriteHeader` or writes a chunk
- **THEN** the writer reports the started state

#### Scenario: State after close
- **WHEN** a handler calls `Close`
- **THEN** the writer reports the complete state

#### Scenario: Close before writing
- **WHEN** a handler calls `Close` without writing
- **THEN** the response has status `200` and an empty body, and the writer
  reports the complete state

#### Scenario: Client gone
- **WHEN** a write or flush fails because the client disconnected
- **THEN** the writer reports the client-gone state and the request span
  records that the client left

### Requirement: Write and completion rules
The writer SHALL reject a start after the response started, a write after the
response is complete or aborted, and a second `Close` SHALL be harmless. A
rejected operation SHALL return an error and SHALL NOT write response bytes.

#### Scenario: Second response
- **WHEN** a handler completes a whole-body response helper and then tries to
  stream
- **THEN** the streaming call returns an error

#### Scenario: Write after close
- **WHEN** a handler writes after `Close`
- **THEN** the write returns an error and no bytes reach the client

#### Scenario: Close twice
- **WHEN** a handler calls `Close` twice
- **THEN** the second call returns no error

### Requirement: Abort
The writer SHALL abort a response on demand. Aborting before the response
starts SHALL leave the handler free to return an error response. Aborting after
the response started SHALL close the connection without a complete body, so a
client does not accept a truncated response as complete.

#### Scenario: Abort after partial body
- **WHEN** a handler streams part of a body and then aborts
- **THEN** the client observes a failed or incomplete transfer, not a successful
  complete response

#### Scenario: Abort before start
- **WHEN** a handler aborts before writing and returns the abort error
- **THEN** the framework sends an error response using the normal error mapping

#### Scenario: Write after abort
- **WHEN** a handler writes after aborting
- **THEN** the write returns an error and no bytes reach the client

### Requirement: Compression interaction
A streamed response SHALL flush through the response writer chain so that
whole-response compression can compress and flush each chunk. A stream that
started identity SHALL NOT switch encoding mid-body.

#### Scenario: Compressed stream
- **WHEN** a handler streams several chunks through the compression middleware
  to a client that accepts brotli
- **THEN** the client receives the chunks as one brotli body that decodes to
  the written bytes and reaches the client progressively

#### Scenario: Early flush stays identity
- **WHEN** a handler flushes a body below the compression minimum size
- **THEN** the response stays identity for every later chunk

### Requirement: Request span
A streamed response SHALL record its final status in the request span. An abort
SHALL mark the span as failed, and a failed write or flush SHALL record the
client-gone condition.

#### Scenario: Status recorded
- **WHEN** a streamed response completes with status `201`
- **THEN** the request span carries `http.status` equal to `201`

#### Scenario: Abort recorded
- **WHEN** a handler aborts a started response
- **THEN** the request span carries the abort cause as a failure
