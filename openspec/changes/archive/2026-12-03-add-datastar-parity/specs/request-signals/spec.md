# request-signals

## ADDED Requirements

### Requirement: Datastar request detection
The package SHALL report whether an HTTP request was sent by Datastar by checking for the `Datastar-Request` header, so one handler can branch between an SSE answer and a page or redirect.

#### Scenario: Datastar request
- **WHEN** a request carries a non-empty `Datastar-Request` header
- **THEN** detection reports true

#### Scenario: Plain request
- **WHEN** a request does not carry the header
- **THEN** detection reports false

#### Scenario: Missing request
- **WHEN** detection receives a nil request
- **THEN** it reports false instead of panicking

#### Scenario: Header name casing
- **WHEN** the header name is supplied with different ASCII casing
- **THEN** detection still reports true because HTTP header names are case-insensitive
