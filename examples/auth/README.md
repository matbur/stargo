# Auth

Password login with a durable server-side session, CSRF-protected forms, a
protected page, and logout. The demo account is `demo` with the password from
`AUTH_PASSWORD` (default `stargo-demo`).

The app registers `security.Headers` first, then the session middleware, then
`security.SameOrigin`, then `csrf.Middleware`, and finally `auth.RequireUser`
with a redirect to `/login`. The login and logout forms carry a hidden field
from `csrf.Field`. The login and logout handlers use `forms`, `auth`, `csrf`,
`flash`, and `session` directly; there is no user database or registration.

`security.Headers` adds `nosniff`, a `DENY` frame policy, and a strict referrer
policy. `security.SameOrigin` rejects a cross-origin POST from its
`Sec-Fetch-Site` or `Origin` header before the CSRF token is read. Token CSRF
stays enabled for browsers that send neither header.

Sessions live in SQLite through `session.SQLStore`, so a login can survive a
restart. The example is a separate Go module because SQLite must never become a
dependency of the framework, the same rule the chat-room example follows.

A successful login adds a `flash` success notice before redirecting to `/`, and
the protected page reads and renders it once. Because reading drains the queue,
a reload does not repeat the notice. Logout destroys the session, so it cannot
carry a flash; a failed login re-renders the form with an inline error because
no redirect happens.

## Run

From the repository root:

```sh
make run-auth
```

Open <http://localhost:8080>. The root redirects to the login page until the
session carries a user. A POST without the token from the same session is
rejected with 403. Stop the app with `Ctrl+C`.

The default database is in memory, so a restart starts clean. Keep logins
across restarts by pointing `AUTH_DB` at a file:

```sh
AUTH_DB=auth.db make run-auth
```

Set another password for the demo account:

```sh
AUTH_PASSWORD='change-me' make run-auth
```

`main` opens SQLite, calls `session.SQLStore.EnsureSchema`, and passes the store
to `newApp`. The table is `stargo_sessions` and holds JSON values plus Unix
nanosecond timestamps. Tests use `session.MemoryStore`, while
`sqlstore_test.go` exercises the SQL store against SQLite: round trip, reopen,
expiry, delete, sweep, and a custom table.

## Test

```sh
cd examples/auth
go test -race ./...
```
