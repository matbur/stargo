# Tasks

## 1. Dependency and crawl core

- [x] 1.1 Add `golang.org/x/net` and a tokenizer-based link and id extractor; verify with tests for anchors, images, fragments, external links, and duplicate ids.
- [x] 1.2 Add `NewPageChecker`, options for page bound, redirect limit, allowed statuses, and timeout, and a bounded breadth-first crawl over same-origin URLs; verify local crawl, query handling, loop avoidance, and the page bound.

## 2. Problems and reporting

- [x] 2.1 Add status problems for 5xx and unexpected non-2xx/3xx responses, with allowed statuses; verify 500, 404, allowed 401, and a successful redirect.
- [x] 2.2 Add broken-link problems with source page and element details, computed from fetched target results; verify a 404 anchor and a 500 asset.
- [x] 2.3 Add duplicate-id problems per HTML page; verify a repeated id and a clean page.
- [x] 2.4 Add redirect bounding and same-origin redirect handling; verify a redirect loop is reported and an external redirect is not followed.
- [x] 2.5 Add `Collect`, `Check`, `PageReport.OK`, and `PageReport.Error`; verify collecting mode returns all problems and failing mode reports all problems in one `TB` failure.

## 3. Route scanning

- [x] 3.1 Add route-list scanning for parameterless GET routes in both `RouteInfo` forms, including `/{$}`, method-less entries, and app route sources; verify parameterized and non-GET routes are skipped.

## 4. Documentation and example

- [x] 4.1 Document the page checker, same-origin rules, route scanning, reporting modes, and limits in `testing/doc.go` and `README.md`; verify the documented example compiles as written.
- [x] 4.2 Update `examples/hello-world` tests to use the page checker together with the test tracer; run the example tests and verify they pass.

## 5. Verification

- [x] 5.1 Run `gofmt -l .`, `go vet ./...`, and `go test ./...` from the repository root; verify gofmt is silent and every test passes.
- [x] 5.2 Run `gofmt -l .`, `go vet ./...`, and `go test ./...` in `examples/hello-world`; verify gofmt is silent and every test passes.
- [x] 5.3 Run `openspec validate add-page-checker --strict`; verify it passes.

## Workflow follow-up

- Sync the delta specs into the main specs.
- Archive the change.
- Do not commit; leave the work for review.
