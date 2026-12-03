# user-store Specification

## Purpose
Stores user accounts with hashed passwords and exposes registration,
authentication, and single-use password reset on top of that store.

## Requirements

### Requirement: Account store contract
The package SHALL define a store that keeps account records by id and by
normalized email. A record SHALL carry the id, email, name, roles, password
hash, creation and update times, and password-reset token hash and expiry. The
store SHALL support create, lookup by id, lookup by email, setting a reset
token, consuming a reset token with a new password hash, and delete, and SHALL
be safe for concurrent use.

#### Scenario: Create and load
- **WHEN** an account record is created and loaded by id and by email
- **THEN** both loads return the same record

#### Scenario: Normalized email lookup
- **WHEN** an account is created with a mixed-case email and loaded with the
  trimmed lowercase form
- **THEN** the lookup finds the account

#### Scenario: Duplicate email
- **WHEN** an account is created with an email that another account already uses
- **THEN** creation fails with a duplicate-email error

#### Scenario: Delete
- **WHEN** an account is deleted
- **THEN** later lookups report no account

#### Scenario: Reset token consume
- **WHEN** a live reset token is consumed with a new password hash
- **THEN** the record carries the new hash, the token is cleared, and a second
  consume reports no match

#### Scenario: Expired reset token
- **WHEN** a reset token is consumed after its expiry
- **THEN** the consume reports no match and the password hash is unchanged

### Requirement: In-memory account store
The package SHALL provide an in-memory account store with the same contract,
including case-insensitive unique emails, copied roles, and expiry-aware reset
tokens.

#### Scenario: Case-insensitive uniqueness
- **WHEN** two accounts are created with emails that differ only by case
- **THEN** the second creation fails with a duplicate-email error

#### Scenario: Copied record
- **WHEN** a loaded record's roles are changed by the caller
- **THEN** the stored record is unchanged

### Requirement: Account registration
The package SHALL register an account from an email, a display name, and a
password. It SHALL normalize and validate the email, reject a password shorter
than a configurable minimum with a default of eight bytes, default an empty
name to the email, hash the password with the existing argon2id helper, assign
an opaque random id, and return the account as `auth.User`.

#### Scenario: Successful registration
- **WHEN** a unique email, a name, and a password of at least the minimum length
  are registered
- **THEN** the account is stored with an argon2id hash and the returned user
  carries the id and name

#### Scenario: Invalid email
- **WHEN** registration receives an email that is not a bare mail address
- **THEN** it fails with an invalid-email error and stores nothing

#### Scenario: Weak password
- **WHEN** registration receives a password shorter than the configured minimum
- **THEN** it fails with a weak-password error and stores nothing

#### Scenario: Duplicate email
- **WHEN** registration receives an email that is already registered, ignoring
  case
- **THEN** it fails with a duplicate-email error

#### Scenario: Default name
- **WHEN** registration receives an empty name
- **THEN** the stored name is the normalized email

#### Scenario: Configurable minimum
- **WHEN** the manager is configured with another minimum password length
- **THEN** registration uses that length

### Requirement: Account authentication
The package SHALL authenticate an email and password by loading the normalized
email, verifying the password against its argon2id hash, and returning
`auth.User`. An unknown email and a wrong password SHALL return the same
invalid-credentials error. A malformed stored hash SHALL return an error.

#### Scenario: Correct credentials
- **WHEN** a registered email and its password are authenticated
- **THEN** the returned user carries the account id, name, and roles

#### Scenario: Wrong password
- **WHEN** a registered email and a wrong password are authenticated
- **THEN** it fails with the invalid-credentials error

#### Scenario: Unknown email
- **WHEN** an unregistered email is authenticated
- **THEN** it fails with the same invalid-credentials error

#### Scenario: Email normalization
- **WHEN** the email differs from the stored email only by case or surrounding
  whitespace
- **THEN** authentication finds the account

#### Scenario: Corrupt hash
- **WHEN** the stored password hash cannot be parsed
- **THEN** authentication returns an error instead of a credential decision

### Requirement: Password reset
The package SHALL issue a random single-use reset token for a registered email,
store only a hash of the token with an expiry, and replace the password when
the token is consumed. An unknown or invalid email SHALL return no token and no
error, so the result does not reveal whether an account exists.

#### Scenario: Request for a known account
- **WHEN** a reset is requested for a registered email
- **THEN** a non-empty token and an expiry are returned and only a hash is
  stored

#### Scenario: Request for an unknown account
- **WHEN** a reset is requested for an unknown or invalid email
- **THEN** the returned token is empty and no error is reported

#### Scenario: Complete reset
- **WHEN** a live token is used with a valid new password
- **THEN** the old password stops working and the new password authenticates

#### Scenario: Reused token
- **WHEN** a token is used a second time
- **THEN** it fails with an invalid-reset-token error

#### Scenario: Expired token
- **WHEN** a token is used after its expiry
- **THEN** it fails with an invalid-reset-token error

#### Scenario: Weak new password
- **WHEN** a token is used with a password shorter than the minimum
- **THEN** it fails with a weak-password error and the password is unchanged

### Requirement: Durable SQL account store
The package SHALL provide an account store backed by a SQL database that
persists records across restarts, encodes roles as JSON, stores timestamps as
Unix nanoseconds, and keeps a unique normalized email. It SHALL create its
schema idempotently, allow another table name and SQLite or Postgres
placeholders, and reject an unsafe table name.

#### Scenario: Save and reload
- **WHEN** an account is saved and loaded again before any reset
- **THEN** the loaded record matches the saved record

#### Scenario: Restart
- **WHEN** the database is closed and reopened and the store loads the account
- **THEN** the account still exists

#### Scenario: Unique email
- **WHEN** a second account uses the same normalized email
- **THEN** creation fails with a duplicate-email error

#### Scenario: Reset persistence
- **WHEN** a reset token is set, the database is reopened, and the token is
  consumed
- **THEN** the password changes and the token is cleared

#### Scenario: Configurable table
- **WHEN** the store is created with another table name
- **THEN** every read, write, delete, and schema statement uses that table

#### Scenario: Invalid table name
- **WHEN** the store is created with a table name that is not a plain SQL
  identifier
- **THEN** creation fails instead of building an unsafe query
