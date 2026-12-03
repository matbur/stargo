# Tasks

## 1. SSE URL replacement

- [x] 1.1 Add `ReplaceURL` to `sse.Stream` next to `Navigate`; validate and percent-encode the target through `redirect.Normalize`, marshal it as JSON, and execute `history.replaceState(history.state, '', <url>);`.
- [x] 1.2 Test the exact replacement event, encoded targets, and rejected targets that must write nothing.

## 2. Request detection and bootstrap

- [x] 2.1 Add `datastar.IsDatastar(*http.Request) bool`, reporting header presence and returning false for a nil request.
- [x] 2.2 Add `datastar.CDNURL` and `datastar.ModuleScript(src ...string) g.Node` with a pinned `v1.0.5` default and an empty-source panic.
- [x] 2.3 Test default and custom module scripts, empty sources, and request detection with casing, absence, and nil.

## 3. Actions

- [x] 3.1 Add `Query` through the existing fetch-action builder and test its verb and options.
- [x] 3.2 Add `WithQueries` and append encoded query parameters to every fetch verb, covering existing query strings, sorting, and escaping.
- [x] 3.3 Add `Clipboard` with a base64 option, and test text quoting and the boolean argument.
- [x] 3.4 Add `Intl` with a typed kind, options, and locales; test the plain form, the `undefined` option placeholder, object encoding, and invalid types.
- [x] 3.5 Add `Fit` with clamp and round options; test finite bounds and invalid bounds.
- [x] 3.6 Add `Peek`, `SetAll`, and `ToggleAll` with filter options; test the plain forms, filtered forms, and invalid patterns.

## 4. JavaScript literals

- [x] 4.1 Add `Literal(any)` for strings, finite numbers, booleans, nil, maps, and slices with deterministic key order.
- [x] 4.2 Test escaping, nested objects and arrays, sorted keys, and panic on unsupported values.

## 5. Attributes

- [x] 5.1 Add `OnRaf` and `OnResize` with timing options and test their modifier names and order.
- [x] 5.2 Add `QueryString` with filters, empty filtering, and history; test bare, filtered, and modified forms.
- [x] 5.3 Add `ReplaceURL` and `ViewTransition` attributes and test their values.
- [x] 5.4 Add `ScrollIntoView` with typed behavior and alignment options; test bare, combined, focus, and invalid values.
- [x] 5.5 Add `Signal` with an if-missing option and dotted paths; test nested output and invalid names.

## 6. Composition and timing

- [x] 6.1 Add `Timing`, `Debounce`, `Throttle`, and the edge options; validate both-edges-disabled and sub-millisecond durations.
- [x] 6.2 Add `WithDebounceTiming` and `WithThrottleTiming`, keep the existing duration options, and render the Datastar edge modifiers.
- [x] 6.3 Make `Effect` variadic and add statement options to `On` and `Init`, joining statements with `; ` and rejecting an empty result.
- [x] 6.4 Test canonical modifier order, leading and trailing combinations, and multi-statement output.

## 7. Documentation and example

- [x] 7.1 Update `datastar/doc.go` and the README for the new helpers, options, trust boundary, and timing semantics.
- [x] 7.2 Update `examples/chat-room` to load Datastar through `ModuleScript` and use multi-statement composition where it reads better; keep the app runnable and its tests passing.
- [x] 7.3 Update `ROADMAP.md` section 6.7 with the implemented free surface and the remaining debug and Pro work.

## 8. Integration checks

- [x] 8.1 Run `gofmt -l .`, `go vet ./...`, and `go test ./...` from the repository root and fix every failure.
- [x] 8.2 Run `gofmt -l .`, `go vet ./...`, and `go test ./...` in `examples/chat-room` and fix every failure.
- [x] 8.3 Run `openspec validate --changes --strict` and fix any artifact issue.
