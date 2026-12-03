# Design

## Package layout

`security` and `redirect` are separate packages for the same reason `csrf` is:

- they stay optional and do not enlarge the root `stargo` API;
- `security` returns `func(http.Handler) http.Handler`, which satisfies
  `stargo.Middleware` without importing the root package;
- `redirect` imports only the standard library, so both the root package and
  `sse` can use it without an import cycle.

`Ctx.Redirect` and `sse.Stream.Navigate` share one implementation, because the
two paths must agree on what is safe. Duplicating the checks would let one path
accept a target the other rejects.

## Redirect target grammar

`redirect.Normalize` accepts three shapes:

1. An app-relative path beginning with `/`, including a `//host/path`
   network-path reference whose host is non-empty.
2. An absolute URL whose scheme is `http` or `https` and whose host is
   non-empty.
3. Nothing else. A bare relative path, `javascript:`, `data:`, `ftp:`, a URL
   with no host, an empty string, or a network path with no host is rejected.

Validation runs before encoding. The target must not contain an ASCII control
character (including CR and LF) or a backslash, because both can change how a
proxy, browser, or header value is interpreted. The scheme check runs after
parsing, so a fragment or query cannot smuggle a different scheme.

Encoding preserves the URL delimiters `:/%#?=@[]!$&'()*+,;` and the unreserved
characters letters, digits, `-._~`. It percent-encodes every other byte,
including spaces, quotes, and non-ASCII UTF-8. An existing `%` stays literal so
an already encoded target is not double-encoded.

Errors are sentinel values (`ErrControlCharacter`, `ErrBackslash`, and
`ErrUnsafeTarget`) so a caller can distinguish the reason without matching text.

## Security middleware

`security.Headers` and `security.SameOrigin` are configured once at startup.
Invalid options panic, matching `csrf` and route construction: a bad security
configuration must not start a server that silently omits protection.

### Headers

`Headers` sets `X-Content-Type-Options: nosniff` on every response. Frame and
referrer policy default to `DENY` and `strict-origin-when-cross-origin`; an
empty option disables either header. HSTS is absent unless
`WithHSTS(time.Duration)` is set, which emits
`Strict-Transport-Security: max-age=<seconds>; includeSubDomains`. Headers are
written before `next`, so a handler can replace them deliberately.

### Same-origin

The gate runs in this order:

1. `GET`, `HEAD`, `OPTIONS`, and `TRACE` pass.
2. A request under an exempt raw path prefix passes. The prefix matches
   `r.URL.EscapedPath()`, not the decoded path, so `/hooks%2Fx` does not become
   exempt through decoding. A prefix matches on a path boundary.
3. If `Sec-Fetch-Site` is present, `same-origin` and `none` pass;
   `same-site` passes only with `WithAllowSameSite`; every other value is
   cross-origin.
4. Otherwise, if `Origin` is present, its authority must equal the `Host`
   authority after lowercasing and stripping the default ports `80` and `443`.
   `null`, an invalid origin, or a mismatch is cross-origin.
5. If neither header is present, the request passes. A non-browser client such
   as curl or a server-side webhook carries no user cookies to misuse.

A cross-origin request passes only when its parsed `Origin` is exactly one of
`WithTrustedOrigins`, using scheme, host, and port with default ports stripped.
A trusted origin must be `http(s)://host[:port]` with no path, query, fragment,
or userinfo. The blocked response is `403` with a plain-text body and the next
handler is not called.

The gate is independent of `csrf`. It covers a cookie login without tokens on
browsers that send `Sec-Fetch-Site` or `Origin`; `csrf` stays the enforcement
for older browsers and for form fields. Both may run in either order, though the
example registers the header gate first so a cross-origin request is rejected
before the body is read.

## Example

`examples/auth` is the first cookie-authenticated application, the trigger named
in roadmap 6.6. It registers `security.Headers()` outermost, then the session,
then `security.SameOrigin()`, then `csrf.Middleware()`. Its tests assert the
default headers and a rejected cross-origin POST.
