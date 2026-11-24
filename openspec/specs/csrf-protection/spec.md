# csrf-protection Specification

## Purpose
Protects unsafe requests with an unguessable token bound to the server-side
session, rendered into forms and accepted from a header for Datastar requests.

## Requirements

### Requirement: Session-bound token
The package SHALL generate a cryptographically random token and store it in the
session, returning the same token for later calls in that session.

#### Scenario: First use
- **WHEN** a token is requested for a session without one
- **THEN** the package generates a random token, stores it in the session, and returns it

#### Scenario: Later use
- **WHEN** a token is requested again for the same session
- **THEN** the package returns the stored token without generating another

#### Scenario: Missing session
- **WHEN** a token is requested without a session
- **THEN** the package returns `ErrNoSession` and generates nothing

#### Scenario: Session boundary
- **WHEN** a new session is created and a token is requested
- **THEN** the new session's token differs from another session's token

### Requirement: Hidden input helper
The package SHALL render the token as a hidden form input with an escaped value.

#### Scenario: Rendered field
- **WHEN** a handler renders the field for a session
- **THEN** the output is a hidden input with the field name and the session token as its value

#### Scenario: Rendering without a session
- **WHEN** the field is rendered without a session
- **THEN** the package returns `ErrNoSession` and renders no input

### Requirement: Protection middleware
The middleware SHALL reject an unsafe request unless it carries a token that
matches the session token, and SHALL pass safe requests through.

#### Scenario: Safe method
- **WHEN** a `GET`, `HEAD`, `OPTIONS`, or `TRACE` request arrives without a token
- **THEN** the middleware calls the next handler

#### Scenario: Unsafe method without a token
- **WHEN** a `POST`, `PUT`, `PATCH`, or `DELETE` request arrives without a token
- **THEN** the middleware answers `403` and does not call the next handler

#### Scenario: Matching form token
- **WHEN** an unsafe request carries the session token in the form field
- **THEN** the middleware calls the next handler

#### Scenario: Matching header token
- **WHEN** an unsafe request carries the session token in the `X-CSRF-Token` header
- **THEN** the middleware calls the next handler without reading a form body

#### Scenario: Wrong token
- **WHEN** an unsafe request carries a token from another session or a modified value
- **THEN** the middleware rejects the request

#### Scenario: Missing session
- **WHEN** the middleware runs without a session
- **THEN** it rejects the unsafe request instead of allowing it

#### Scenario: Custom failure response
- **WHEN** a failure handler is configured and the token is missing or wrong
- **THEN** the middleware invokes that handler instead of the default `403`

### Requirement: Body preservation and limits
The middleware SHALL leave a validated form body readable by the handler and
SHALL bound what it reads.

#### Scenario: URL-encoded body
- **WHEN** the middleware validates a token from a URL-encoded body
- **THEN** the handler can still read every submitted field

#### Scenario: Multipart body
- **WHEN** the middleware validates a token from a multipart body
- **THEN** the handler can still read the fields and files through the forms package

#### Scenario: Oversized body
- **WHEN** the body exceeds the configured limit
- **THEN** the middleware rejects the request

#### Scenario: Malformed body
- **WHEN** the form body cannot be parsed
- **THEN** the middleware rejects the request
