# Proposal

## Why

Roadmap item 6.6 is the last P0 security boundary in the parity backlog. An
application that does not add headers by hand ships none, a cookie login has no
header-only fallback to token CSRF, and redirect targets flow into `Location`
and `window.location` with only an emptiness check.

## What Changes

- Add a `security` package with `Headers` and `SameOrigin` middleware.
- `Headers` sets `nosniff` always, configurable frame and referrer headers, and
  opt-in HSTS with `includeSubDomains`; a handler may override any of them.
- `SameOrigin` rejects cross-origin unsafe requests from `Sec-Fetch-Site` and
  `Origin`, with opt-in `same-site` allowance, trusted origins, and exempt raw
  path prefixes.
- Add a `redirect` package whose `Normalize` validates and percent-encodes a
  target. It accepts app-relative paths, network-path references, and absolute
  http(s) URLs, and rejects control characters, backslashes, other schemes, and
  relative paths.
- Make `Ctx.Redirect` and `sse.Stream.Navigate` normalize their target, so both
  reject the same unsafe shapes and never emit them.
- Document the relationship to `csrf`: the header gate is not a replacement for
  tokens on browsers without `Sec-Fetch-Site`.
- Update the auth example, the README, and the roadmap.

## Capabilities

### New Capabilities

- `security-middleware`: baseline response headers and a header-based
  same-origin gate for unsafe requests.
- `safe-redirects`: shared redirect and navigation target validation with
  percent-encoding.

### Modified Capabilities

- `http-app`: the redirect response helper validates and encodes its target.
- `sse-streams`: the navigation helper validates and encodes its target.

## Impact

- New `security` package with middleware, options, and tests.
- New `redirect` package with normalization and tests.
- `ctx.go` imports `redirect` and rejects unsafe locations without starting a
  response.
- `sse/events.go` imports `redirect` and rejects unsafe navigation targets
  without writing an event.
- `examples/auth` registers both middleware and tests headers and a blocked
  cross-origin POST.
- `README.md` and `ROADMAP.md` 6.6 are updated.
