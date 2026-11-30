# Spec Delta

## MODIFIED Requirements

### Requirement: Size limit
The reader SHALL enforce a configurable maximum payload size and SHALL return an error when the payload exceeds it. The effective limit SHALL be the smaller of the reader limit and the request policy body cap.

#### Scenario: Payload too large
- **WHEN** a signals payload exceeds the configured limit
- **THEN** the reader returns an error and does not return partial data

#### Scenario: Default limit
- **WHEN** no limit is configured
- **THEN** a bounded default limit applies

#### Scenario: Policy body cap
- **WHEN** the request policy caps bodies below the signals reader limit and a payload exceeds that cap
- **THEN** the reader returns an error without returning partial data

#### Scenario: Smaller explicit limit
- **WHEN** a caller configures a reader limit smaller than the request policy cap
- **THEN** the smaller limit governs the read

#### Scenario: No policy in context
- **WHEN** the reader runs without a request policy, such as in a unit test
- **THEN** its own default limit still applies
