# Proposal

## Why

Sessions and authentication exist, but nothing ties a mutating request to the
browser that rendered the form. `SameSite=Lax` stops the common cross-site POST
and still leaves same-site subdomains and older clients open. This completes the
CSRF item of roadmap section 5.4, so applications stop writing token handling by
hand.

## What Changes

- Add a `csrf` package with a token generated from `crypto/rand` and stored in
  the session, so it survives requests and disappears with the session.
- Add a hidden-input helper for the gomponents views the examples use.
- Add `csrf.Middleware` that rejects unsafe methods without a matching token,
  read from the `X-CSRF-Token` header or the form field, in constant time.
- Preserve the request body for downstream handlers, including `forms.Read`, and
  bound how much the middleware reads.
- Support Datastar requests through the header path; no form body is needed.
- Protect the login and logout forms in `examples/auth` and update its tests and
  README.
- Document the package in README, the package docs, and the roadmap, and remove
  the "no CSRF" notes.

## Capabilities

### New Capabilities

- `csrf-protection`: session-bound tokens, a hidden-input helper, and
  middleware that rejects unsafe requests without a matching token.

### Modified Capabilities

- None.

## Impact

- New `csrf` package and tests.
- `examples/auth` handlers, views, tests, and README.
- `README.md` and `ROADMAP.md`.
- No new dependency; the hidden-input helper uses the existing gomponents
  dependency.
- `session.Middleware` must run before `csrf.Middleware`.
