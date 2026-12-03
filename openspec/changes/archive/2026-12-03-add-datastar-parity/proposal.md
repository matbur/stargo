# Proposal

## Why

The `datastar` package covers the core attributes, fetch actions, map forms, event variants, and SSE patches, but the free part of the Datastar SDK surface still has gaps.
A handler cannot cleanly detect a Datastar request, the SSE stream has no `ReplaceURL` counterpart to `Navigate`, and views still spell several actions and attributes as raw strings.
Those raw strings hide typos from the compiler, and composition that needs several statements has no typed entry point.

## What Changes

- Add `sse.Stream.ReplaceURL`, the `history.replaceState` counterpart to `Navigate`, with the same target validation and percent-encoding.
- Add `datastar.IsDatastar`, which reports whether a request carries the `Datastar-Request` header so one handler can branch between an SSE answer and a page or redirect.
- Add `datastar.ModuleScript` and a pinned CDN URL for the Datastar module script tag.
- Add fetch actions `Query`, `Clipboard`, `Intl`, and `Fit`; action helpers `Peek`, `SetAll`, and `ToggleAll`; and a `queries` option for URL query parameters on the existing fetch verbs.
- Add attributes `OnRaf`, `OnResize`, `QueryString`, `ReplaceURL`, `ScrollIntoView`, `ViewTransition`, and `Signal`.
- Extend composition: `Effect` accepts several expressions, `On` and `Init` accept additional statements through options, and `Debounce` and `Throttle` carry typed timing with leading and trailing control.
- Add a public `Literal` helper for safe scalar, object, and array values inside JavaScript expressions.
- Update `examples/chat-room` to use the new bootstrap and composition helpers.
- Keep validation and escaping consistent with the existing package: trusted JavaScript stays explicit, JSON payloads stay data, and invalid input panics with a `datastar:` message.
- Out of scope: the debug inspector, the Pro attributes `Animate`, `CustomValidity`, and `MatchMedia`, and any third-party dependency.

## Capabilities

### New Capabilities

- `datastar-bootstrap`: loading the Datastar browser module from a pinned CDN URL.

### Modified Capabilities

- `datastar-actions`: add the missing free actions, bulk signal actions, query parameters, and JavaScript literals.
- `datastar-attributes`: add the missing free attributes, multi-statement composition, and typed timing.
- `sse-streams`: add the URL replacement helper.
- `request-signals`: add Datastar request detection.

## Impact

- `sse/events.go` and `sse/sse_test.go` gain `ReplaceURL`.
- `datastar/actions.go`, `datastar/attributes.go`, `datastar/reactive.go`, `datastar/handlers.go`, and `datastar/extras.go` gain helpers and options.
- New files `datastar/request.go`, `datastar/tags.go`, and `datastar/timing.go` hold request detection, bootstrap, and timing types.
- Tests extend the existing `datastar` test files and add coverage for the new files.
- `examples/chat-room` uses `ModuleScript`, multi-statement composition, and query parameters where they fit.
- `ROADMAP.md`, `datastar/doc.go`, and the README document the new surface.
- No new module dependency; no changes to the existing signal reader or response API.
