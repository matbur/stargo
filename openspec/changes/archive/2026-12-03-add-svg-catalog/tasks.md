# Tasks

## 1. Package and elements

- [x] 1.1 Add package `svg` with documentation that names the catalog and its non-goals; verify the package builds with `go build ./svg`.
- [x] 1.2 Add the structural, shape, text, gradient, clip, mask, pattern, and metadata element constructors; verify each renders the SVG element name with a table-driven test.
- [x] 1.3 Add nesting tests that place shapes inside an SVG root and verify child order in the rendered output.

## 2. Attributes and escape hatch

- [x] 2.1 Add the catalog attribute helpers with SVG-correct casing; verify camel-case and kebab-case names with rendering tests.
- [x] 2.2 Add `svg.Attr` with attribute-name validation and delegated value escaping; verify valid custom names render and invalid names panic.
- [x] 2.3 Add escaping tests for quoted, ampersand, and angle-bracket attribute values and text content.

## 3. Integration and example

- [x] 3.1 Add a test that renders an SVG tree inside an HTML page through the framework render path and verify the SVG appears in the body.
- [x] 3.2 Replace the raw send-icon string in `examples/chat-room` with the SVG catalog and verify the chat-room tests still pass.

## 4. Documentation and roadmap

- [x] 4.1 Document the `svg` catalog, correct casing, escaping, and the escape hatch in `README.md`.
- [x] 4.2 Update `ROADMAP.md` 6.8 and the backlog order to show the SVG catalog as implemented and baked markup as remaining.

## 5. Verification

- [x] 5.1 Run `gofmt -l .`, `go vet ./...`, and `go test ./...` from the repository root; verify no output from gofmt and no failures.
- [x] 5.2 Run `gofmt -l .`, `go vet ./...`, and `go test ./...` in `examples/chat-room`; verify no failures.
- [x] 5.3 Run `openspec validate add-svg-catalog --strict`; verify it passes.

## Workflow follow-up

- Sync the delta spec into the main specs.
- Archive the change.
- Do not commit; leave the work for review.
