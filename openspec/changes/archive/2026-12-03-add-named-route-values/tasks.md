# Tasks

## 1. Named builder

- [x] 1.1 Add `HrefNamed` and `URLNamed` with alternating name and value
      arguments.
- [x] 1.2 Share the URL assembly with the positional builder so host, path,
      query, and fragment behavior stay identical.
- [x] 1.3 Panic on odd argument counts, unknown names, duplicate names, and
      missing placeholder values.

## 2. Tests

- [x] 2.1 Cover path-only and host-plus-path named builds.
- [x] 2.2 Cover every validation failure and the query/fragment builder.
- [x] 2.3 Verify the positional form is unchanged.

## 3. Documentation

- [x] 3.1 Document named values and their name/value pairs in `README.md`.
- [x] 3.2 Update `ROADMAP.md` 6.5 and the backlog status.

## 4. Verification

- [x] 4.1 Run `gofmt -l .`, `go vet ./...`, `go test ./...`, and
      `make test-examples`.
- [x] 4.2 Run `openspec validate add-named-route-values --strict`.

## Workflow follow-up

- Sync the delta spec into the main `http-app` spec.
- Archive the change.
- Commit the implementation, specs, and roadmap updates.
