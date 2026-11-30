# Spec Delta

## MODIFIED Requirements

### Requirement: Form limits
The reader SHALL enforce a body limit, a field-count limit, a field-size limit, a file-count limit, and an optional per-file limit. The effective body limit SHALL be the smaller of the reader limit and the request policy body cap.

#### Scenario: Default limits
- **WHEN** no options are supplied
- **THEN** the body limit is 10 MiB, the field limit is 1000, the field-size limit is 1 MiB, and the file limit is 10

#### Scenario: Body over limit
- **WHEN** the body exceeds the configured body limit
- **THEN** the reader returns a too-large error without returning a form

#### Scenario: Too many fields
- **WHEN** the form contains more text fields than the configured limit
- **THEN** the reader returns a too-large error

#### Scenario: File over limit
- **WHEN** an upload exceeds a configured per-file limit
- **THEN** the reader returns a too-large error

#### Scenario: Custom limit
- **WHEN** a caller raises the body limit up to the request policy cap for an upload route
- **THEN** a body within the raised limit is accepted

#### Scenario: Policy body cap
- **WHEN** the request policy caps bodies below the form reader default and a form body exceeds that cap
- **THEN** the reader returns a too-large error

#### Scenario: Smaller explicit limit
- **WHEN** a caller passes a body limit smaller than the request policy cap
- **THEN** the smaller limit governs the read
