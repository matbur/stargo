# Proposal

## Why

After a redirect, a handler cannot tell the next page what happened: the auth
example sends "Invalid username or password" only when it re-renders the form
directly, and a successful login or logout lands on a page with no confirmation.
This completes the flash-message item that remains in roadmap section 5.4, so
one-shot notices survive exactly one redirect without a query parameter or a
second cookie.

## What Changes

- Add a `flash` package that stores a short, ordered queue of typed messages in
  the session data map under one JSON-friendly key.
- Add `flash.Add` with `Kind` values for info, success, warning, and error, and
  `flash.Read` that drains the queue so a refresh does not repeat the notice.
- Bound the queue so a handler loop cannot grow a session without limit.
- Render and consume messages in `examples/auth`: a success notice after login,
  shown once on the protected page.
- Document the package, the redirect flow, and the exactly-once behaviour in
  README, package docs, and ROADMAP.

## Capabilities

### New Capabilities

- `flash-messages`: a session-backed, one-shot message queue with typed kinds,
  a bounded size, and consume-on-read semantics.

### Modified Capabilities

None.

## Impact

- New `flash` package and tests; it depends on `session` and the standard
  library only.
- `examples/auth` handlers, views, tests, and README.
- `README.md` and `ROADMAP.md`.
- No new dependency. Flash values are JSON strings, so a durable store keeps
  working.
