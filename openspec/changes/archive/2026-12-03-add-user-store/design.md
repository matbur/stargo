# Design

## Context

See `proposal.md`.
`auth` already owns argon2id hashing, `auth.User` is what the session stores,
and `session` owns durable persistence for sessions.
`examples/auth` currently holds one hardcoded password hash and uses the
session SQL store.
The new account store is independent of session storage and only needs
`database/sql` from the standard library.

## Goals / Non-Goals

**Goals:**

- Keep account, credential, and reset behavior in one package with no new
  dependency.
- Reuse `auth.HashPassword`, `auth.VerifyPassword`, and `auth.User`.
- Keep the store contract small enough for Redis or another database later.
- Make registration, authentication, and reset usable without a framework
  handler wrapper, so examples and applications choose their own pages.

**Non-Goals:**

- Email delivery, email verification, account lockout, rate limiting, or
  password change from a signed-in session.
- A second session model or automatic session rotation on reset.
- User management pages beyond the example.

## Decisions

### Package and API shape

The package is `accounts`, with a `Manager` for behavior and a `Store` for
records.
`Manager` methods take a `context.Context` and return plain errors, so they are
usable from handlers, jobs, and tests.
`Registration` carries email, name, and password.
`ResetToken` carries the plaintext token and expiry; it is never persisted.

Alternative: extend `auth` with the store.
Rejected because `auth` is the session-login layer and should not force a
database-shaped API on every application that only verifies a password.

Alternative: put handler helpers in the package.
Rejected because the failure responses, redirects, and pages are application
decisions; the example shows one complete flow.

### Record and `auth.User` boundary

`accounts.Record` is the store-level value and contains the password hash and
reset-token fields.
`Record.User()` converts it to `auth.User`, copying roles so the caller cannot
mutate stored slices.
The session never carries the hash or reset token.

Alternative: add email and hash fields to `auth.User`.
Rejected because `auth.User` is serialized into the session and should hold only
identity data.

### Email normalization and validation

Every public manager method trims surrounding whitespace and lowercases the
email.
Registration additionally requires a bare address from `net/mail.ParseAddress`,
so a display name such as `Alice <alice@example.com>` is rejected.
Stores normalize the same way before writing and looking up, so direct store
users cannot create case variants.

Alternative: accept display-name forms.
Rejected because the example takes a separate name field and one value per
column keeps uniqueness and lookup predictable.

### Password rules and hashing

Passwords are hashed only with `auth.HashPassword`.
The default minimum length is eight bytes, configurable with
`WithMinPasswordLength`; a non-positive minimum is rejected when the manager is
created.
Registration checks for an existing email before hashing to avoid unnecessary
argon2id work, then relies on the store to enforce uniqueness under a race.
Authentication returns the same invalid-credentials error for an unknown email
and a wrong password, and verifies a fixed dummy hash for an unknown email so
the two paths do the same expensive work.
A malformed stored hash is returned as an error.

Alternative: compare password length in runes.
Rejected because the limit is a byte bound on the input to the hash and byte
length is what the hash sees.

### Reset tokens

A reset request generates 32 random bytes encoded as unpadded base64url.
The database stores the lowercase hex SHA-256 hash and an expiry, never the
token.
The default lifetime is one hour, configurable with `WithResetTokenTTL`.
Consumption is a single store operation that matches the hash, checks the
expiry, and replaces the password hash while clearing the token.
An unknown or invalid email returns an empty token and no error.

Alternative: store the plaintext token.
Rejected because a database read would then be enough to take over an account.

Alternative: issue a signed token without storage.
Rejected because single use and current-password invalidation need server-side
state.

### SQL store

The SQL store mirrors the session store: one table, JSON roles, Unix-nanosecond
timestamps, idempotent schema creation, a configurable table name, and SQLite
or Postgres placeholders.
The default table is `stargo_accounts`.
Create maps a duplicate insert to the duplicate-email error by looking up the
email after the insert fails, which avoids driver-specific error inspection.
Reset consumption runs in a transaction: select the live token, update the
password by id and token hash, and commit only when the update changed a row.

Alternative: reuse `session.SQLStore`.
Rejected because account fields and lifecycle differ, and coupling the two
tables would complicate either schema.

## Risks / Trade-offs

- **Timing on unknown emails** → the fixed dummy hash keeps the verify path
  comparable; the fixed hash is public, so it is only a timing measure.
- **No rate limiting** → registration, login, and reset requests are still
  application-level throttling concerns; documentation states it.
- **Reset does not end other sessions** → the session store does not index
  sessions by user; the design keeps that as a later feature.
- **Email delivery is out of scope** → the example shows the reset link on the
  page instead of sending it, which is explicitly a demo.
- **SQL duplicate detection is a follow-up query** → two concurrent creates
  still conflict on the unique index; the follow-up maps the common case and
  the index preserves correctness.

## Migration Plan

Additive.
Existing `auth` and `session` callers are unchanged.
`examples/auth` switches its hardcoded credential to a seeded account; a
database that already contains only session rows gains the account table on the
next startup.
