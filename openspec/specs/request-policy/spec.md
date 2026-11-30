# request-policy Specification

## Purpose

Defines the application-wide request policy for body size, body and header
timeouts, and server-timeouts, plus the helpers a handler uses to read a request
body with typed failures.

## Requirements

### Requirement: Request policy configuration
An application SHALL accept a request policy that sets maximum body bytes,
maximum header bytes, read-header timeout, body timeout, idle timeout, and
shutdown drain. A default policy SHALL apply when the application does not
provide one, and an explicit policy SHALL override the defaults.

#### Scenario: Default policy
- **WHEN** an application is created without a request policy
- **THEN** a default body, header, and timeout policy applies to served requests

#### Scenario: Explicit policy
- **WHEN** an application is created with a policy that limits bodies to 4 KiB
- **THEN** requests larger than 4 KiB fail before the handler receives their body

#### Scenario: Invalid policy
- **WHEN** a policy contains a negative limit or timeout
- **THEN** the application creation fails instead of accepting the invalid value

### Requirement: Server policy application
Serving an application SHALL apply the policy maximum header bytes, read-header
timeout, idle timeout, and shutdown drain to the underlying server. A server
option passed to the serve call SHALL override the matching policy value.

#### Scenario: Header limit
- **WHEN** a request carries more header bytes than the configured maximum
- **THEN** the server rejects the request before the handler runs

#### Scenario: Header timeout
- **WHEN** a client does not finish sending request headers within the configured timeout
- **THEN** the server closes the connection without running the handler

#### Scenario: Option override
- **WHEN** the application policy sets a 5-second idle timeout and the serve call passes a 30-second idle timeout
- **THEN** the server uses 30 seconds

#### Scenario: Shutdown drain
- **WHEN** shutdown begins
- **THEN** in-flight handlers receive the policy shutdown drain to finish before being cut off

### Requirement: Body size limit
Every served request body SHALL be bounded by the policy maximum body bytes,
including handlers that read the request body directly. A read past the limit
SHALL return a too-large error and SHALL NOT deliver more than the limit.

#### Scenario: Body under limit
- **WHEN** a request body is smaller than the configured maximum
- **THEN** the full body is readable

#### Scenario: Body over limit
- **WHEN** a handler reads a request body larger than the configured maximum
- **THEN** reading stops at the limit and returns a too-large error

#### Scenario: Direct read
- **WHEN** a handler reads the raw request body instead of a framework helper
- **THEN** the policy maximum still applies

#### Scenario: Known length
- **WHEN** a request declares a content length larger than the configured maximum
- **THEN** the body helper reports a too-large error before buffering the body

### Requirement: Body timeout
The policy SHALL apply a body timeout. A request body that takes longer than the
timeout to read SHALL return a timeout error, and a zero timeout SHALL disable
the limit.

#### Scenario: Stalled body
- **WHEN** a handler reads a body that sends no bytes within the body timeout
- **THEN** the read returns a timeout error

#### Scenario: Disabled timeout
- **WHEN** the policy body timeout is zero
- **THEN** a slow body is not cut off by a body timeout

### Requirement: Body helpers
The request context SHALL provide helpers to read the whole body and to decode
a JSON body, each with an effective maximum from the explicit call limit and the
policy cap. A body SHALL be readable once per request; a second read SHALL return
an error instead of blocking or returning an empty body.

#### Scenario: Whole body
- **WHEN** a handler calls the body helper on a request with a body under the limit
- **THEN** it receives the bytes and no error

#### Scenario: Explicit lower limit
- **WHEN** a handler passes an explicit limit smaller than the policy cap
- **THEN** the explicit limit governs the read

#### Scenario: Policy cap
- **WHEN** a handler passes an explicit limit larger than the policy cap
- **THEN** the policy cap governs the read

#### Scenario: Second read
- **WHEN** a handler reads the body twice
- **THEN** the second call returns a consumed-body error

#### Scenario: Empty body
- **WHEN** a request has no body bytes
- **THEN** the body helper returns an empty result without error

### Requirement: JSON body decoding
The JSON helper SHALL require a JSON media type and SHALL decode the body into
the caller's value. It SHALL return an unsupported-media-type error for another
media type and a malformed-body error for invalid JSON.

#### Scenario: JSON body
- **WHEN** a handler decodes a request with `application/json` and a valid object
- **THEN** the target value is populated

#### Scenario: JSON suffix
- **WHEN** a handler decodes a request with `application/vnd.api+json`
- **THEN** the body is accepted as JSON

#### Scenario: Wrong media type
- **WHEN** a handler decodes a request with `text/plain`
- **THEN** it receives an unsupported-media-type error

#### Scenario: Invalid JSON
- **WHEN** the body is not valid JSON
- **THEN** the handler receives a malformed-body error

### Requirement: Body error status mapping
A handler that returns a body error SHALL produce a matching HTTP status:
`413` for too large, `408` for a timeout, `415` for an unsupported media type,
and `400` for a malformed body. The underlying cause SHALL be recorded on the
request span.

#### Scenario: Too large
- **WHEN** a handler returns a too-large body error
- **THEN** the client receives `413`

#### Scenario: Timeout
- **WHEN** a handler returns a body timeout error
- **THEN** the client receives `408`

#### Scenario: Unsupported media type
- **WHEN** a handler returns an unsupported-media-type error
- **THEN** the client receives `415`

#### Scenario: Malformed body
- **WHEN** a handler returns a malformed-body error
- **THEN** the client receives `400`

#### Scenario: Cause traced
- **WHEN** a body error reaches the framework
- **THEN** the request span is marked failed with the underlying cause

### Requirement: Body reader adoption
Form and signal readers SHALL take their body cap from the request policy unless
the caller supplies a smaller explicit limit, so one policy bounds every body
reader.

#### Scenario: Form reader adopts policy
- **WHEN** the policy body cap is smaller than the form reader default and a form body exceeds it
- **THEN** the form reader returns its too-large error

#### Scenario: Signal reader adopts policy
- **WHEN** the policy body cap is smaller than the signals reader default and a signals payload exceeds it
- **THEN** the signals reader returns its too-large error

#### Scenario: Smaller explicit limit
- **WHEN** a caller passes a reader limit smaller than the policy cap
- **THEN** the smaller limit governs that read

#### Scenario: No policy in context
- **WHEN** a reader runs without a request policy, such as in a unit test
- **THEN** its own default limit still applies
