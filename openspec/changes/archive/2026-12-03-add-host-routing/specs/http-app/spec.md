# Spec Delta

## MODIFIED Requirements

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

## ADDED Requirements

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
