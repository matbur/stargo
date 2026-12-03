# Spec Delta

## MODIFIED Requirements

### Requirement: Response helpers
The request context SHALL provide helpers to send HTML, JSON, text, an empty response, a redirect, a Server-Sent Events stream, and a progressive response writer. The redirect helper SHALL validate and percent-encode its target before writing the `Location` header.

#### Scenario: HTML response
- **WHEN** a handler sends HTML
- **THEN** the response has status `200` and `Content-Type: text/html; charset=utf-8`

#### Scenario: JSON response
- **WHEN** a handler sends a JSON value
- **THEN** the response has status `200` and `Content-Type: application/json`

#### Scenario: Redirect response
- **WHEN** a handler redirects with status `307`
- **THEN** the response has status `307`, an empty body, and a `Location` header

#### Scenario: Encoded redirect target
- **WHEN** a handler redirects to a target containing a space or another unsafe character
- **THEN** the `Location` header carries the percent-encoded target

#### Scenario: Unsafe redirect target
- **WHEN** a handler redirects to a target with CR/LF, a backslash, a non-http(s) scheme, or no leading slash
- **THEN** the helper returns an error and writes no response

#### Scenario: Second response attempt
- **WHEN** a handler attempts to send a second complete response on the same request
- **THEN** the framework returns an error instead of writing again

#### Scenario: Streaming response
- **WHEN** a handler writes and flushes body chunks through the streaming writer
- **THEN** the client receives each chunk as it is flushed and the response completes when the handler returns
