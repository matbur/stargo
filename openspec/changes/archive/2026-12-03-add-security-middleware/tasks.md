# Tasks

## 1. Redirect target normalization

- [x] 1.1 Add the `redirect` package with sentinel errors and `Normalize`.
- [x] 1.2 Accept app-relative paths, network-path references, and absolute
      http(s) URLs; reject control characters, backslashes, other schemes, bare
      relative paths, and missing hosts.
- [x] 1.3 Percent-encode unsafe bytes while preserving URL delimiters and
      existing `%` escapes.
- [x] 1.4 Test accepted shapes, encoding, and every rejected shape.

## 2. Response and navigation integration

- [x] 2.1 Make `Ctx.Redirect` normalize the target before writing `Location`,
      with no response started on error.
- [x] 2.2 Make `sse.Stream.Navigate` normalize the target before writing the
      script, with no event written on error.
- [x] 2.3 Test encoded and rejected redirects and navigation targets.

## 3. Security middleware

- [x] 3.1 Add `security.Headers` with defaults, configurable frame and referrer
      headers, HSTS opt-in, and handler overrides.
- [x] 3.2 Add `security.SameOrigin` with method, `Sec-Fetch-Site`, `Origin`,
      trusted-origin, and exempt raw-path prefix rules.
- [x] 3.3 Reject invalid header and same-origin options at construction.
- [x] 3.4 Test every header mode, every origin decision, trusted origins, exempt
      prefixes, and the blocked response.

## 4. Example, documentation, and roadmap

- [x] 4.1 Register both middleware in `examples/auth` in a documented order.
- [x] 4.2 Test the example security headers and a blocked cross-origin POST.
- [x] 4.3 Document the `security` and `redirect` APIs, the CSRF relationship,
      and safe redirect behavior in `README.md`.
- [x] 4.4 Update `ROADMAP.md` 6.6 and the backlog order.

## 5. Verification

- [x] 5.1 Run `gofmt -l .`, `go vet ./...`, `go test ./...`, and
      `make test-examples`.
- [x] 5.2 Run `openspec validate add-security-middleware --strict`.

## Workflow follow-up

- Sync the delta specs into the main specs.
- Archive the change.
- Commit the implementation, example, specs, README, and roadmap updates.
