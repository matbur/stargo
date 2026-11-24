# Design

## Goal

A token that is unguessable, tied to one session, cheap to render into a form,
and accepted from either an HTML form or a Datastar request without breaking the
handler that reads the body afterwards.

## Token storage: session, not double-submit cookie

The roadmap calls for a "double-submit token bound to the session". A
double-submit cookie needs a second cookie, a parser, and a rule for a
cookie/header mismatch. The session already has an opaque id in an HttpOnly
cookie and a server-side data map, so the token lives there under
`csrf.token`.

Consequences:

- The token is not readable by scripts through a cookie, only through the page.
- `session.Rotate` keeps the data, so logging in keeps the token; `Destroy`
  removes it. A new session gets a new token.
- No cookie attributes, prefixes, or signing for the token itself.

Token format: 32 bytes from `crypto/rand`, encoded with
`base64.RawURLEncoding` (43 characters). Comparison uses
`subtle.ConstantTimeCompare`; lengths are compared implicitly by that function.

## API

```go
func Token(s *session.Session) (string, error)
func Field(s *session.Session) (g.Node, error)
func Middleware(opts ...Option) func(http.Handler) http.Handler
```

- `Token` returns the stored token, or generates and stores one on first use.
  It returns `ErrNoSession` for a nil session.
- `Field` renders `<input type="hidden" name="csrf_token" value="...">` with
  gomponents, so the value is escaped by the renderer. It returns the same error
  as `Token`.
- `Middleware` has the shape of `stargo.Middleware`, matching
  `auth.RequireUser`.

Options:

- `WithFailureHandler(handler)` — replaces the default 403 response.
- `WithMaxBytes(bytes)` — bounds the body the middleware reads, defaults to
  10 MiB, matching `forms.DefaultMaxBytes`.

The field and header names are fixed (`csrf_token` and `X-CSRF-Token`), so the
rendered helper and the middleware cannot disagree. An application that needs
another name uses `Token` and its own markup.

## Validation flow

1. `GET`, `HEAD`, `OPTIONS`, and `TRACE` pass through. Everything else is
   checked; the list is fixed rather than configurable, so a new method cannot
   silently become unsafe.
2. A missing session fails closed, because the token cannot be verified.
   Applications must register `session.Middleware` first. The failure handler
   runs, so a misconfiguration is visible as a rejected request.
3. The token is taken from the header when present. This is the Datastar path:
   the action embeds the token with `ds.WithHeaders`.
4. Otherwise the token is taken from the form field. The middleware reads only
   what it needs and leaves the body usable:
   - `application/x-www-form-urlencoded`: read up to the configured limit, parse
     the token, and replace `r.Body` with a fresh reader over the buffered
     bytes. `forms.Read` then sees the original body.
   - `multipart/form-data`: wrap the body with `http.MaxBytesReader`, call
     `r.ParseMultipartForm` with a 1 MiB memory threshold, and read the field.
     `r.MultipartForm` stays populated, so `forms.Read` reuses the parsed form
     and owns `Close`. The HTTP server removes temporary files after the
     handler.
   - Any other content type has no form field; the header must carry the token.
5. The submitted token is compared to the stored one in constant time. An empty
   stored token, an empty submitted token, a mismatch, a malformed body, or an
   oversized body all reject the request.

## Failure handling

The default failure handler answers `403 Forbidden` with a short text body.
`WithFailureHandler` lets an application render its own page or, for Datastar,
a patch that shows a message. The middleware does not log by itself: a rejected
request is normal traffic, and the application decides whether to record it.

## Scope

- Not included: per-request token rotation (it breaks parallel tabs and
  back-button resubmits), Origin/`Sec-Fetch-Site` checks (the token is the
  enforcement), and token expiry separate from the session.
- The token lives in the session data map, so a durable session store must
  serialize strings, which is already the documented contract.
- The chat-room example has no session and no authentication, so this change
  demonstrates CSRF in `examples/auth` and documents the Datastar header path.
