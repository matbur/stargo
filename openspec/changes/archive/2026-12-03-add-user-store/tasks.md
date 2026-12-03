# Tasks

## 1. Account store contract and memory store

- [x] 1.1 Add the `accounts` package with `Record`, `Record.User`, the `Store`
      contract, and sentinel errors.
- [x] 1.2 Add `MemoryStore` with unique normalized emails, copied roles,
      reset-token set and consume, delete, and expiry handling.
- [x] 1.3 Test create, lookup, duplicate email, normalization, reset consume,
      expiry, delete, and record copying.

## 2. SQL account store

- [x] 2.1 Add `SQLStore` with schema creation, a configurable table, SQLite and
      Postgres placeholders, and table-name validation.
- [x] 2.2 Implement create, lookup, reset-token set, transactional consume, and
      delete.
- [x] 2.3 Map duplicate inserts to the duplicate-email error.
- [x] 2.4 Test round trip, restart, duplicate email, reset persistence, custom
      table, dialect placeholders, and invalid table names.

## 3. Manager behavior

- [x] 3.1 Add `Manager`, `Registration`, `ResetToken`, and the password and
      reset-lifetime options.
- [x] 3.2 Implement registration with email validation, password rules, name
      default, random id, and argon2id hashing.
- [x] 3.3 Implement authentication with normalization, dummy verification for
      unknown emails, and one invalid-credentials error.
- [x] 3.4 Implement reset request and single-use reset with hashed tokens.
- [x] 3.5 Test registration, every validation error, authentication paths, reset
      request, completion, reuse, expiry, and weak passwords.

## 4. Example, documentation, and roadmap

- [x] 4.1 Seed the demo account in `examples/auth` and switch login to the
      account manager.
- [x] 4.2 Add registration, forgot-password, and reset routes, views, and tests.
- [x] 4.3 Add an example SQL account store test against SQLite.
- [x] 4.4 Document the `accounts` API and the demo reset flow in `README.md`
      and `examples/auth/README.md`.
- [x] 4.5 Update `ROADMAP.md` 5.4 and the recommended order.

## 5. Verification

- [x] 5.1 Run `gofmt -l .`, `go vet ./...`, `go test ./...`, and
      `make test-examples`.
- [x] 5.2 Run `openspec validate add-user-store --strict`.

## Workflow follow-up

- Sync the delta spec into the main specs.
- Archive the change.
- Commit the implementation, example, specs, README, and roadmap updates.
