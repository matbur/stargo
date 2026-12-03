# Tasks

## 1. Package and class helper

- [x] 1.1 Add package `markup` with documentation for the helper set, ordering, and trust boundary; verify the package builds with `go build ./markup`.
- [x] 1.2 Add `Class`, `If`, and `Classes` for unconditional and conditional tokens; verify argument order, map order, skipping, and escaping with tests.
- [x] 1.3 Verify a false condition, an empty token, and an unsupported value with tests, including the panic message for the unsupported value.

## 2. Styles and attributes

- [x] 2.1 Add `Styles` with property and value validation and sorted property order; verify valid declarations and every rejected separator, comment, and unbalanced delimiter with tests.
- [x] 2.2 Add `Aria` and `Data` with sorted names, validated suffixes, and escaped values; verify order, prefixing, and rejection with tests.
- [x] 2.3 Add `ValidateAttributeName` with the documented rule; verify valid and invalid names with tests.

## 3. Comments

- [x] 3.1 Add `Comment` with the hyphen and greater-than encoding; verify ordinary comments and injection attempts cannot produce `--` or an early close.
- [x] 3.2 Verify the safe comment output stays wrapped and that the helper documentation points exact bytes at a raw node.

## 4. Integration and example

- [x] 4.1 Replace hand-written class, style, data, and ARIA attributes in `examples/chat-room` with the helpers and verify the chat-room tests still pass.
- [x] 4.2 Verify the example renders an SVG icon, a helper-composed class list, a validated style, and data and ARIA attributes together.

## 5. Documentation and roadmap

- [x] 5.1 Document `Classes`, `Styles`, `Aria`, `Data`, `Comment`, `ValidateAttributeName`, ordering, and the trust boundary in `README.md`.
- [x] 5.2 Update `ROADMAP.md` 6.8 to mark markup helpers as implemented and leave baked markup as the remaining change, then update the backlog order.

## 6. Verification

- [x] 6.1 Run `gofmt -l .`, `go vet ./...`, and `go test ./...` from the repository root; verify no output from gofmt and no failures.
- [x] 6.2 Run `gofmt -l .`, `go vet ./...`, and `go test ./...` in `examples/chat-room`; verify no failures.
- [x] 6.3 Run `openspec validate add-markup-helpers --strict`; verify it passes.

## Workflow follow-up

- Sync the delta spec into the main specs.
- Archive the change.
- Do not commit; leave the work for review.
