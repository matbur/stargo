# Spec Delta

## ADDED Requirements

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
