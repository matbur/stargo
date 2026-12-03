# Spec Delta

## ADDED Requirements

### Requirement: Custom not-found responses
The application SHALL allow a handler to answer unmatched paths for a path pattern, choosing the most specific registered pattern and falling back to the built-in `404 Not Found` when none matches.

#### Scenario: Application-wide not found
- **WHEN** a not-found handler is registered for `/` and a request reaches an unknown path
- **THEN** the handler runs and determines the `404` response body

#### Scenario: Scoped not found
- **WHEN** not-found handlers are registered for `/` and `/api/` and a request reaches `/api/missing`
- **THEN** the `/api/` handler runs instead of the `/` handler

#### Scenario: Placeholder not found
- **WHEN** a not-found handler is registered for `/rooms/{id}` and a request reaches `/rooms/42`
- **THEN** the handler runs with the `id` path value available to it

#### Scenario: No custom handler
- **WHEN** no not-found handler matches the request path
- **THEN** the client receives the built-in `404` response

### Requirement: Custom method-not-allowed responses
The application SHALL allow a handler to answer a method mismatch for a path pattern, provide the allowed methods to that handler, preserve the `Allow` header by default, and fall back to the built-in `405 Method Not Allowed` answer when no handler matches.

#### Scenario: Custom method answer
- **WHEN** only `GET /rooms/{id}` is registered, a method-not-allowed handler is registered for `/rooms/`, and a `POST` request reaches `/rooms/42`
- **THEN** the handler runs with `GET` and `HEAD` in its allowed methods and determines the `405` body

#### Scenario: Allow header preserved
- **WHEN** a custom method-not-allowed handler does not set `Allow`
- **THEN** the response still carries the allowed methods computed by the router

#### Scenario: No custom handler
- **WHEN** no method-not-allowed handler matches the request path
- **THEN** the client receives the built-in `405` response with its `Allow` header

### Requirement: Status-aware responses
The request context SHALL provide HTML, JSON, and text helpers that accept an explicit status so an error handler can send a body with `404`, `405`, or another intended status.

#### Scenario: HTML error page
- **WHEN** a handler sends HTML with status `404`
- **THEN** the response has status `404`, an HTML content type, and the rendered body

#### Scenario: Matched error span
- **WHEN** a custom error handler answers a request
- **THEN** the request span records the final status and the `unmatched` name
