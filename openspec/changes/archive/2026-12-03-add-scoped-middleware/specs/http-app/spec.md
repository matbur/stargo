# Spec Delta

## ADDED Requirements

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
