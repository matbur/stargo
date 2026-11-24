# Tasks

## 1. Package and token

- [x] 1.1 Create `csrf/doc.go` with the package documentation and a usage
      example: render the field, register the middleware after the session
      middleware, send the header from a Datastar action.
- [x] 1.2 Create `csrf/csrf.go` with `ErrNoSession`, the session key, `Token`,
      and `Field`, generating 32 random bytes with `crypto/rand` and encoding
      them with `base64.RawURLEncoding`.

## 2. Middleware

- [x] 2.1 Create `csrf/middleware.go` with `Option`, `WithFailureHandler`,
      `WithMaxBytes`, and `Middleware`.
- [x] 2.2 Implement the safe-method list, the header-first lookup, the form
      lookup with body preservation for URL-encoded and multipart bodies, the
      body limit, and the constant-time comparison.
- [x] 2.3 Default the failure response to `403 Forbidden` and treat a missing
      session as a failure.

## 3. Tests

- [x] 3.1 Test token generation, reuse, session isolation, and `ErrNoSession`.
- [x] 3.2 Test the rendered hidden input and its error without a session.
- [x] 3.3 Test safe methods, missing, wrong, and cross-session tokens, the
      header path, and the custom failure handler.
- [x] 3.4 Test that a validated URL-encoded body is still readable, that a
      multipart body reaches `forms.Read` with fields and files, and that
      oversized and malformed bodies are rejected.
- [x] 3.5 Test that a safe request without a session still passes and an unsafe
      request without a session fails.
- [x] 3.6 Run `go test ./csrf/...` and `go test -race ./csrf/...`.

## 4. Example

- [x] 4.1 Register `csrf.Middleware()` after the session middleware in
      `examples/auth`.
- [x] 4.2 Render `csrf.Field` in the login and logout forms and keep the token
      present on a failed login.
- [x] 4.3 Update `examples/auth/main_test.go` to fetch the token, submit it, and
      cover a rejected login and logout without a token.
- [x] 4.4 Update `examples/auth/README.md`.

## 5. Documentation

- [x] 5.1 Add a CSRF section to `README.md` and update the "Not included" list.
- [x] 5.2 Update `ROADMAP.md`: mark the CSRF item done and describe what remains
      in 5.4.

## 6. Validation

- [x] 6.1 Run `go vet ./...`, `go test ./...`, and `go test -race ./...`.
- [x] 6.2 Run `openspec validate add-csrf-protection`.
