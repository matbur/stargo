# Proposal

## Why

Roadmap item 5.4 leaves registration and password reset as the last account
gap.
`auth` verifies passwords and stores a user in the session, and `session`
persists the session, but an application still has to invent an account table,
validation, and reset flow itself.

## What Changes

- Add an `accounts` package with a store contract, an in-memory store, and a
  SQL store.
- Register an account with a normalized email, a display name, and an argon2id
  password hash; reject invalid emails, weak passwords, and duplicate emails.
- Authenticate an email and password, with the same answer for an unknown
  account and a wrong password.
- Request a password reset token and consume it once to replace the password;
  store only a hash of the token with an expiry.
- Keep `auth.User` as the session identity and return it from registration and
  authentication, so a caller can pass it straight to `auth.Login`.
- Update `examples/auth` to seed the demo account in the store, register new
  accounts, and complete a password reset without an email sender.
- Update the README, the example README, and the roadmap.

## Capabilities

### New Capabilities

- `user-store`: account records, credential storage, registration,
  authentication, and password reset.

### Modified Capabilities

None.

## Impact

- New `accounts` package with the store contract, memory and SQL stores, a
  manager, options, and tests.
- No new dependency: the SQL store uses `database/sql` and the existing
  `auth` hashing.
- `examples/auth` gains registration, forgot-password, and reset routes, views,
  and tests.
- `README.md`, `examples/auth/README.md`, and `ROADMAP.md` 5.4 are updated.
