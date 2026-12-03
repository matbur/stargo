# Auth

Registration, password login, password reset, a durable SQLite-backed account
and session store, CSRF-protected forms, a protected page, and logout.
The demo account is `demo@example.com` with the password from `AUTH_PASSWORD`
(default `stargo-demo`).

The app registers `security.Headers` first, then the session middleware, then
`security.SameOrigin`, then `csrf.Middleware`. The protected home and logout
routes carry `auth.RequireUser` with a redirect to `/login`. Every form carries
a hidden field from `csrf.Field`. Handlers use `forms`, `accounts`, `auth`,
`csrf`, `flash`, and `session` directly.

`accounts.NewSQLStore` keeps users in a `stargo_accounts` table beside the
session table, so accounts and logins survive a restart. Registration validates
the email, hashes the password with argon2id, and signs the new user in.
Login normalizes the email, verifies the password, rotates the session id, and
adds a flash notice. A wrong password and an unknown email produce the same
message.

Password reset issues a single-use token and stores only its hash. The demo has
no email sender, so `/forgot` shows the reset link directly; a real application
sends that link by email instead. A successful reset destroys the current
session and returns to `/login`, where the new password signs in.

`security.Headers` adds `nosniff`, a `DENY` frame policy, and a strict referrer
policy. `security.SameOrigin` rejects a cross-origin POST from its
`Sec-Fetch-Site` or `Origin` header before the CSRF token is read. Token CSRF
stays enabled for browsers that send neither header.

The example is a separate Go module because SQLite must never become a
dependency of the framework, the same rule the chat-room example follows.

## Routes

| Route | Purpose |
|---|---|
| `GET /login` | Sign-in form; redirects to `/` when already signed in. |
| `POST /login` | Verify the email and password, then rotate the session. |
| `GET /register` | Registration form. |
| `POST /register` | Validate, hash, store, and sign in a new account. |
| `GET /forgot` | Email form for a reset token. |
| `POST /forgot` | Issue a reset token for a registered email. |
| `GET /reset?token=...` | New-password form. |
| `POST /reset` | Consume the token and replace the password. |
| `GET /` | Protected page; requires a session user. |
| `POST /logout` | Destroy the session. |

## Run

From the repository root:

```sh
make run-auth
```

Open <http://localhost:8080>. The root redirects to the login page until the
session carries a user. Register a new account or use the demo account. A POST
without the token from the same session is rejected with 403. Stop the app with
`Ctrl+C`.

The default database is in memory, so a restart starts clean. Keep accounts and
logins across restarts by pointing `AUTH_DB` at a file:

```sh
AUTH_DB=auth.db make run-auth
```

Set another password for the demo account on a fresh database:

```sh
AUTH_PASSWORD='change-me' make run-auth
```

`main` opens SQLite, creates both schemas, seeds the demo account, and passes
the managers to `newApp`. The session table is `stargo_sessions`; the account
table is `stargo_accounts`. Tests use the in-memory stores, while
`sqlstore_test.go` and `accounts_test.go` exercise the SQL stores against
SQLite: round trip, reopen, duplicate email, reset persistence, custom table,
expiry, delete, and sweep.

## Test

```sh
cd examples/auth
go test -race ./...
```
