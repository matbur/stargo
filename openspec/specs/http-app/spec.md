# http-app Specification

## Purpose

Defines how requests enter the framework: route registration, the handler contract, response helpers, and how failures become HTTP responses.

## Requirements

### Requirement: Route registration
The application SHALL register routes by method and path pattern, using the standard library pattern syntax where `{name}` denotes a path segment and `{name...}` a trailing remainder.

#### Scenario: Method and path match
- **WHEN** a route is registered for `GET /rooms/{id}` and a request arrives for `GET /rooms/42`
- **THEN** the handler receives a context whose path value for `id` is `42`

#### Scenario: Method mismatch
- **WHEN** only `GET /rooms/{id}` is registered and a `POST` request arrives for that path
- **THEN** the framework responds `405 Method Not Allowed`

#### Scenario: Unknown path
- **WHEN** no registered pattern matches the request path
- **THEN** the framework responds `404 Not Found`

### Requirement: Handler contract
A handler SHALL be a function that takes a request context and returns an error. Returning `nil` SHALL mean the handler is finished and the response is complete or intentionally left empty.

#### Scenario: Handler returns nil
- **WHEN** a handler writes a response and returns `nil`
- **THEN** the framework performs no further writes to that response

#### Scenario: Handler returns no response
- **WHEN** a handler returns `nil` without writing any response
- **THEN** the framework responds `204 No Content`

### Requirement: Error to status mapping
A handler error SHALL become an HTTP error response. Errors carrying an HTTP status SHALL use that status; any other error SHALL become `500 Internal Server Error`.

#### Scenario: Typed HTTP error
- **WHEN** a handler returns an error whose HTTP status is `404`
- **THEN** the client receives `404` and the request span is marked as failed with that message

#### Scenario: Unclassified error
- **WHEN** a handler returns an error with no HTTP status
- **THEN** the client receives `500` and the request span is marked as failed

#### Scenario: Error after response started
- **WHEN** a handler has already started a response and then returns an error
- **THEN** the connection is aborted without framing the response as complete, and the span is marked as failed

### Requirement: Panic recovery
A panic inside a handler SHALL NOT terminate the process. The framework SHALL recover it, mark the request span, and respond with `500` unless the response already started.

#### Scenario: Panic before response
- **WHEN** a handler panics before writing a response
- **THEN** the client receives `500` and the span records a `panic` event

#### Scenario: Panic inside a live stream
- **WHEN** a handler panics after the response started
- **THEN** the connection is aborted and the span is marked as failed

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

### Requirement: Route handles
Routes SHALL be declarable once as immutable values carrying a method, a host template, a path template, and a combined pattern. Registering a route handle SHALL dispatch on that pattern and SHALL use it as the request span name.

#### Scenario: Single declaration
- **WHEN** a route handle is registered and a matching request arrives
- **THEN** the handler runs and the request span name equals the handle's pattern

#### Scenario: Methodless handle
- **WHEN** a route handle declares no method
- **THEN** requests with any method match that handle

#### Scenario: Immutable value
- **WHEN** a caller reads the method, host, target, path, or pattern of a route handle
- **THEN** those values cannot be changed after creation

#### Scenario: Host-qualified declaration
- **WHEN** a caller declares `GET //{tenant}.example.com/rooms/{id}`
- **THEN** the handle carries the host template `{tenant}.example.com`, the path template `/rooms/{id}`, and the pattern `GET //{tenant}.example.com/rooms/{id}`

#### Scenario: Exact host labels are lowercased
- **WHEN** a caller declares `//API.Example.COM/rooms`
- **THEN** the canonical host template is `api.example.com`

#### Scenario: Malformed host
- **WHEN** a host pattern has an empty label, a mixed placeholder label, a catch-all label outside the first position, or a duplicate placeholder name shared with the path
- **THEN** construction panics

### Requirement: URL building from routes
A route handle SHALL build a URL by substituting values for its placeholders, percent-encoding each value so it cannot alter the host or path structure. A host-qualified route SHALL produce a network-path reference that starts with `//`. Query parameters and a fragment SHALL be appendable.

#### Scenario: Placeholder substitution
- **WHEN** a handle for `/rooms/{id}` is built with value `42`
- **THEN** the result is `/rooms/42`

#### Scenario: Host placeholder substitution
- **WHEN** a handle for `//{tenant}.example.com/rooms/{id}` is built with values `acme` and `42`
- **THEN** the result is `//acme.example.com/rooms/42`

#### Scenario: Positional order includes the host
- **WHEN** a host template and a path template both contain placeholders
- **THEN** positional values fill the host placeholders first, from left to right, then the path placeholders

#### Scenario: Escaped value
- **WHEN** a value contains a character that would change the host or path structure
- **THEN** the character is percent-encoded or rejected so it does not become a new label or segment

#### Scenario: Wrong value count
- **WHEN** the number of values does not match the number of placeholders
- **THEN** the call fails instead of returning a partial or malformed URL

#### Scenario: Values on a static route
- **WHEN** values are passed to a handle whose host and path have no placeholders
- **THEN** the call fails

#### Scenario: Query and fragment
- **WHEN** query parameters and a fragment are supplied
- **THEN** they are appended encoded after the path

### Requirement: Application lifecycle
The framework SHALL provide entry points that start an HTTP server and shut it down cleanly: request contexts SHALL be cancelled before the server stops accepting connections, in-flight handlers SHALL be given a bounded time to finish, and tracing SHALL be drained before the entry point returns.

#### Scenario: Clean shutdown ends live streams
- **WHEN** shutdown begins while a live stream handler is running
- **THEN** the handler's request context is cancelled, the handler returns, and the entry point returns without error

#### Scenario: Shutdown timeout
- **WHEN** a handler ignores context cancellation and exceeds the shutdown timeout
- **THEN** the entry point returns a deadline error after the timeout instead of hanging

#### Scenario: Signals
- **WHEN** the process receives an interrupt or termination signal
- **THEN** the framework performs the same clean shutdown sequence

#### Scenario: Server failure
- **WHEN** the listener fails to bind or the server returns an error
- **THEN** the entry point returns that error without waiting for a signal

#### Scenario: Custom listener
- **WHEN** an application supplies its own listener and a root context
- **THEN** the framework serves on that listener, treats context cancellation as shutdown, and does not install signal handling

#### Scenario: Trace drain ordering
- **WHEN** the entry point returns after a clean shutdown
- **THEN** request spans produced before shutdown are already written

### Requirement: Stream-safe server defaults
The default server configuration SHALL NOT apply a write timeout, SHALL apply a read-header timeout, and SHALL allow those defaults to be overridden through options.

#### Scenario: Write timeout disabled
- **WHEN** a long-lived response writes after the default read-header timeout has elapsed
- **THEN** the write still succeeds because no write timeout applies

#### Scenario: Options override
- **WHEN** an application sets a custom shutdown timeout
- **THEN** that value governs how long shutdown waits for handlers

### Requirement: Request span exposure
The request context SHALL expose the request span so handlers can add attributes and events without knowing where spans are exported.

#### Scenario: Handler adds attributes
- **WHEN** a handler adds an attribute to the request span
- **THEN** the attribute appears in the exported span record for that request

### Requirement: HTTP/2 streaming preset
The framework SHALL provide a server option that configures HTTP/2 for many concurrent long-lived streams, including a higher concurrent stream limit, larger receive buffers, health-check pings, and a bounded write-byte timeout.

#### Scenario: Preset applied
- **WHEN** an application serves with the HTTP/2 streaming preset
- **THEN** the underlying server has non-zero concurrent stream, receive buffer, ping, and write-byte timeout settings

#### Scenario: Individual override
- **WHEN** the generic server option runs after the preset
- **THEN** it can replace individual HTTP/2 fields without losing the rest of the preset

#### Scenario: HTTP/1.1 unaffected
- **WHEN** a client connects without HTTP/2 negotiation
- **THEN** the server still serves normal HTTP/1.1 responses

### Requirement: Standard handler mounting
The application SHALL register a standard `http.Handler` on a raw pattern while keeping the request span, route attributes, incoming trace context, and status recording that `Ctx` handlers receive.

#### Scenario: Mounted handler
- **WHEN** an application mounts an `http.Handler` on `/assets/`
- **THEN** the handler writes the response and the request span carries the pattern, method, path, and status

#### Scenario: Existing trace
- **WHEN** a request with a valid `traceparent` reaches a mounted handler
- **THEN** the request span continues that trace

#### Scenario: Status recorded
- **WHEN** a mounted handler answers 404
- **THEN** the span status attribute is 404

### Requirement: Route inventory
The application SHALL expose a snapshot of its registered route patterns, with
the HTTP method when the registration named one, in registration order.

#### Scenario: Registered routes listed
- **WHEN** an application registers `GET /`, `POST /command`, and a raw `/assets/` pattern
- **THEN** the inventory lists those three patterns in that order, with an empty method for the raw pattern

#### Scenario: No routes registered
- **WHEN** an application has registered no routes
- **THEN** the inventory is empty rather than nil

#### Scenario: Snapshot isolation
- **WHEN** the caller modifies the returned slice
- **THEN** the application's own registrations are unchanged

### Requirement: Scoped middleware
The application SHALL allow middleware to be registered for a path prefix and SHALL apply every matching scope to a request in longest-prefix order, inside global middleware and outside route middleware.

#### Scenario: Nested scopes
- **WHEN** middleware is registered for `/api` and for `/api/admin`, and a request reaches `/api/admin/users`
- **THEN** the `/api` middleware runs first, then the `/api/admin` middleware, then the handler

#### Scenario: Global middleware is outer
- **WHEN** global and scoped middleware are both registered for a matching request
- **THEN** global middleware runs before every scoped middleware

#### Scenario: Prefix boundary
- **WHEN** middleware is registered for `/api` and a request reaches `/apix`
- **THEN** the `/api` middleware does not run

#### Scenario: Same prefix order
- **WHEN** two middleware are registered for the same prefix
- **THEN** they run in registration order with the first registered outermost

### Requirement: Route middleware
Route registration SHALL accept middleware that runs after every matching scope and before the handler.

#### Scenario: Route middleware runs
- **WHEN** a route is registered with middleware and a request matches it
- **THEN** the route middleware runs before the handler

#### Scenario: Route middleware rejects
- **WHEN** route middleware writes a response and does not call the next handler
- **THEN** the handler does not run and the middleware response is sent

#### Scenario: Existing registration remains valid
- **WHEN** a route is registered without middleware
- **THEN** the handler runs with only global and scoped middleware applied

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

### Requirement: Host-aware dispatch
The application SHALL dispatch a request against host-qualified route handles using the request host without its port, compared case-insensitively. An exact host SHALL take precedence over a parameterized host, and a parameterized host SHALL take precedence over a catch-all host. A host-qualified route that matches the path SHALL take precedence over a hostless route for the same path.

#### Scenario: Exact host dispatch
- **WHEN** `GET //api.example.com/health` is registered and a request for `api.example.com/health` arrives
- **THEN** the handler runs

#### Scenario: Port is ignored
- **WHEN** a request arrives with host `api.example.com:8080`
- **THEN** it matches a route registered for `api.example.com` and not for `api.example.com:8080`

#### Scenario: Host label case is ignored
- **WHEN** a request arrives with host `API.Example.COM`
- **THEN** it matches a route registered for `api.example.com`

#### Scenario: Parameter extraction
- **WHEN** `//{tenant}.example.com/rooms/{id}` is registered and a request for `acme.example.com/rooms/42` arrives
- **THEN** the handler reads `tenant` as `acme` and `id` as `42` from the request path values

#### Scenario: Catch-all host
- **WHEN** `//{sub...}.example.com/` is registered and a request for `a.b.example.com/` arrives
- **THEN** the handler reads `sub` as `a.b`

#### Scenario: Host precedence
- **WHEN** exact, parameterized, and catch-all host routes all match the same host and path
- **THEN** the exact host handler runs, otherwise the parameterized host handler, otherwise the catch-all handler

#### Scenario: Hostless fallback
- **WHEN** a host-qualified route does not match the request path
- **THEN** a matching hostless route still serves the request

#### Scenario: Hostless route does not shadow a host route
- **WHEN** a hostless route and a host-qualified route both match the same host, path, and method
- **THEN** the host-qualified route wins

### Requirement: Named route values
A route handle SHALL build a URL from named placeholder values as an alternative to positional values. Named values SHALL cover host and path placeholders. The call SHALL fail when a name is repeated, unknown, or missing, or when the arguments are not name/value pairs.

#### Scenario: Named substitution
- **WHEN** a handle for `/rooms/{id}` is built from the pair `id`, `42`
- **THEN** the result is `/rooms/42`

#### Scenario: Named host and path substitution
- **WHEN** a handle for `//{tenant}.example.com/rooms/{id}` is built from the pairs `tenant`, `acme` and `id`, `42`
- **THEN** the result is `//acme.example.com/rooms/42`

#### Scenario: Missing value
- **WHEN** a handle has placeholders and a named build omits one
- **THEN** the call fails instead of returning a partial or malformed URL

#### Scenario: Unknown value
- **WHEN** a named build supplies a name that the host and path do not declare
- **THEN** the call fails

#### Scenario: Duplicate value
- **WHEN** a named build supplies the same name twice
- **THEN** the call fails

#### Scenario: Odd argument count
- **WHEN** a named build receives an odd number of arguments
- **THEN** the call fails because the arguments are not name/value pairs

#### Scenario: Named values keep the URL builder
- **WHEN** a named build is followed by query parameters and a fragment
- **THEN** both are appended exactly as they are for a positional build

#### Scenario: Positional form remains available
- **WHEN** a caller passes positional values to a route handle
- **THEN** the existing behavior is unchanged
