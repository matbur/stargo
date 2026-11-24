# Tasks

## 1. Package

- [x] 1.1 Create `flash/doc.go` with the redirect usage example and the
      consume-on-read rule.
- [x] 1.2 Create `flash/flash.go` with `Kind`, the kind constants, `Message`,
      `MaxMessages`, `ErrNoSession`, `Add`, and `Read`, storing one JSON string
      under the flash key.
- [x] 1.3 Bound the queue by dropping the oldest message and treat malformed
      stored JSON as empty while deleting the key.

## 2. Tests

- [x] 2.1 Test add and read round trip, order, kinds, trimming, and the empty
      text case.
- [x] 2.2 Test that a read drains the queue.
- [x] 2.3 Test the missing-session error on add and the nil result on read.
- [x] 2.4 Test the `MaxMessages` bound.
- [x] 2.5 Test that messages survive a redirect through a real session manager
      and memory store, and that the second request sees none.
- [x] 2.6 Test the stored value shape and a malformed value.
- [x] 2.7 Run `go test ./flash/...` and the same with `-race`.

## 3. Example

- [x] 3.1 Add a success flash on login before the redirect.
- [x] 3.2 Render and consume flashes on the protected page and the login page.
- [x] 3.3 Update `examples/auth/main_test.go` for the notice shown once.
- [x] 3.4 Update `examples/auth/README.md`.

## 4. Documentation

- [x] 4.1 Add a flash section to `README.md` near sessions and auth.
- [x] 4.2 Update `ROADMAP.md`: mark flash messages done and leave the durable
      session store in 5.4.

## 5. Validation

- [x] 5.1 Run `go vet ./...`, `go test ./...`, and `go test -race ./...`.
- [x] 5.2 Run `openspec validate add-flash-messages`.
