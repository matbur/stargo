# Spec Delta

## ADDED Requirements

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
