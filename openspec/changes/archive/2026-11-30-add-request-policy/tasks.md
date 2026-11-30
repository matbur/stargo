# Tasks

## 1. Policy and body wrapper

- [x] 1.1 Add `RequestPolicy`, `DefaultRequestPolicy`, and `WithRequestPolicy` with negative-value validation; verify defaults, overrides, and panics with unit tests
- [x] 1.2 Add `internal/request` with the effective-cap context value and the body reader that enforces the cap and timeout; verify the reader with under-limit, over-limit, timeout, and close tests
- [x] 1.3 Wrap request bodies in `App.ServeHTTP` and map the policy onto `MaxHeaderBytes`, header, idle, and shutdown settings in `Serve`; verify serve options still override the policy

## 2. Body helpers and errors

- [x] 2.1 Add the body sentinel errors and map them to `413`, `408`, `415`, and `400` in `handleError` while keeping the cause in the request span; verify status and span tests
- [x] 2.2 Add `Ctx.Body` with the effective limit, content-length precheck, and single-read contract; verify success, too large, explicit limit, empty body, and second-read tests
- [x] 2.3 Add `Ctx.BodyJSON` with JSON media-type detection and malformed-body errors; verify JSON, `+json`, wrong media type, invalid JSON, and too-large tests

## 3. Body reader adoption

- [x] 3.1 Make `forms.Read` use the smaller of its configured body limit and the policy cap; verify policy-cap and explicit-limit tests
- [x] 3.2 Make `signals.Read` use the smaller of its configured limit and the policy cap; verify policy-cap, explicit-limit, and no-policy tests

## 4. Example and documentation

- [x] 4.1 Configure a request policy in `examples/hello`, map a too-large signals payload to `413`, and verify with an example test
- [x] 4.2 Document the policy, body helpers, and status mapping in `README.md`; verify the snippet matches the implemented API
- [x] 4.3 Update `ROADMAP.md` 6.3 and the backlog order to mark request policy implemented

## 5. Integration check

- [x] 5.1 Run `go test ./...`, `go vet ./...`, and the example tests; verify all pass

## Workflow follow-up

- Archive the change and sync specs after implementation passes.
- Commit the implementation and archived change.
