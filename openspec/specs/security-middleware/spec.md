# security-middleware Specification

## Purpose

Adds baseline response security headers and a header-based same-origin gate for state-changing requests, complementing token CSRF protection.

## Requirements

### Requirement: Baseline security headers
The package SHALL provide middleware that sets baseline security response
headers before the wrapped handler runs. It SHALL always set
`X-Content-Type-Options: nosniff`. It SHALL set `X-Frame-Options` to `DENY` and
`Referrer-Policy` to `strict-origin-when-cross-origin` by default and SHALL
allow either to be disabled with an empty value. It SHALL omit
`Strict-Transport-Security` by default and SHALL add it only when an HSTS max
age is configured.

#### Scenario: Default headers
- **WHEN** a response is written through the header middleware with no options
- **THEN** it carries `X-Content-Type-Options: nosniff`, `X-Frame-Options: DENY`, and `Referrer-Policy: strict-origin-when-cross-origin`, and no HSTS header

#### Scenario: Custom frame and referrer
- **WHEN** the middleware is configured with `SAMEORIGIN` and `no-referrer`
- **THEN** those values replace the defaults

#### Scenario: HSTS opt-in
- **WHEN** the middleware is configured with an HSTS max age in seconds
- **THEN** the response carries `Strict-Transport-Security: max-age=<seconds>; includeSubDomains`

#### Scenario: Optional headers disabled
- **WHEN** the frame or referrer option is empty
- **THEN** that header is not set while `nosniff` remains

#### Scenario: Handler override
- **WHEN** the handler sets one of the headers itself
- **THEN** the handler's value reaches the client

#### Scenario: Invalid configuration
- **WHEN** the frame value is not `DENY` or `SAMEORIGIN`, or the HSTS max age is negative
- **THEN** construction panics instead of starting without the intended protection

### Requirement: Same-origin request gate
The package SHALL provide middleware that rejects an unsafe request whose
`Sec-Fetch-Site` or `Origin` header proves it came from another origin. Safe
methods SHALL pass. A request with neither header SHALL pass. A rejected
request SHALL receive `403` and SHALL NOT reach the next handler.

#### Scenario: Safe method
- **WHEN** a `GET`, `HEAD`, `OPTIONS`, or `TRACE` request arrives with a cross-origin header
- **THEN** the middleware calls the next handler

#### Scenario: Same-origin fetch site
- **WHEN** an unsafe request carries `Sec-Fetch-Site: same-origin` or `none`
- **THEN** the middleware calls the next handler

#### Scenario: Cross-site fetch site
- **WHEN** an unsafe request carries `Sec-Fetch-Site: cross-site`
- **THEN** the middleware answers `403` without calling the next handler

#### Scenario: Same-site default
- **WHEN** an unsafe request carries `Sec-Fetch-Site: same-site` and same-site is not allowed
- **THEN** the middleware answers `403`

#### Scenario: Same-site opt-in
- **WHEN** same-site requests are allowed and an unsafe request carries `Sec-Fetch-Site: same-site`
- **THEN** the middleware calls the next handler

#### Scenario: Matching origin
- **WHEN** an unsafe request has no `Sec-Fetch-Site` and its `Origin` authority matches the `Host` authority after lowercasing and stripping default ports
- **THEN** the middleware calls the next handler

#### Scenario: Mismatched origin
- **WHEN** an unsafe request has an `Origin` whose authority differs from `Host`
- **THEN** the middleware answers `403`

#### Scenario: Null or malformed origin
- **WHEN** an unsafe request has `Origin: null` or an origin that is not an http(s) authority
- **THEN** the middleware answers `403`

#### Scenario: No browser headers
- **WHEN** an unsafe request carries neither `Sec-Fetch-Site` nor `Origin`
- **THEN** the middleware calls the next handler

#### Scenario: Trusted origin
- **WHEN** a cross-origin unsafe request's `Origin` exactly matches a configured trusted origin
- **THEN** the middleware calls the next handler

#### Scenario: Trusted origin mismatch
- **WHEN** the configured trusted origin differs in scheme, host, or port, or the request has no `Origin`
- **THEN** the middleware answers `403`

#### Scenario: Invalid trusted origin
- **WHEN** a trusted origin has no http(s) scheme, no host, a path, a query, a fragment, userinfo, or is `null`
- **THEN** construction panics

#### Scenario: Exempt path prefix
- **WHEN** a cross-origin unsafe request targets an exempt prefix such as `/hooks` or `/hooks/github`
- **THEN** the middleware calls the next handler

#### Scenario: Exempt prefix boundary
- **WHEN** a cross-origin unsafe request targets `/hooksx`
- **THEN** the middleware answers `403`

#### Scenario: Exempt prefix uses the raw path
- **WHEN** a cross-origin unsafe request targets `/hooks%2Fx` while only `/hooks` is exempt
- **THEN** the middleware answers `403` because the decoded path is not used for the exemption

#### Scenario: Invalid exempt prefix
- **WHEN** an exempt prefix does not start with `/`
- **THEN** construction panics

### Requirement: Relationship to token CSRF
The package SHALL remain independent of token-based CSRF protection, and its
documentation SHALL state that the header gate complements rather than replaces
tokens for browsers that send neither header.

#### Scenario: Both middleware registered
- **WHEN** an application registers the same-origin gate and the token middleware
- **THEN** each performs its own check and neither disables the other

#### Scenario: Old browser
- **WHEN** a browser sends neither `Sec-Fetch-Site` nor `Origin`
- **THEN** the same-origin gate passes and token CSRF remains the protection for unsafe requests
