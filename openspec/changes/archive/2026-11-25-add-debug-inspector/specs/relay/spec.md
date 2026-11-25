# Spec Delta

## ADDED Requirements

### Requirement: Subscription inventory
A relay SHALL expose the distinct subscription patterns that currently have at
least one active subscription, sorted for stable display.

#### Scenario: Active patterns listed
- **WHEN** subscriptions for `room.7.message`, `room.7.*`, and `room.7.*` are active
- **THEN** the inventory lists `room.7.*` and `room.7.message` once each in sorted order

#### Scenario: Closed subscription removed
- **WHEN** the only subscription for a pattern is closed
- **THEN** that pattern no longer appears in the inventory

#### Scenario: No subscriptions
- **WHEN** the relay has no active subscriptions
- **THEN** the inventory is empty rather than nil

#### Scenario: Inventory does not replay
- **WHEN** the inventory is read
- **THEN** it does not consume, drop, or reorder any pending value
