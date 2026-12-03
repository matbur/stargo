# Proposal

## Why

Stargo renders HTML with gomponents but has no small helpers for the attribute shapes applications repeat every day.
Class lists, inline styles, ARIA state, static data attributes, and trusted comments are written by hand, so validation and escaping depend on each caller remembering the rules.
Roadmap item 6.8 keeps this helper parity separate from baked templates, and the SVG catalog from the previous change is already in place.

## What Changes

- Add a `markup` package with `Classes`, `Styles`, `Aria`, `Data`, and `Comment`.
- Add `If` and a `Class` value so a class list can carry conditional tokens without a map.
- Add `ValidateAttributeName` for the same name rule used by the helpers.
- Validate CSS property names and values so a declaration cannot escape into another declaration or a new rule.
- Render map-backed helpers in sorted order so output is deterministic.
- Render trusted comments with a safe default that cannot produce `--` or close the comment early.
- Add tests for escaping, invalid CSS, invalid attribute names, deterministic ordering, and comment-injection attempts.
- Use the helpers in `examples/chat-room`, document the API and trust boundary in `README.md`, and update `ROADMAP.md` 6.8.

## Capabilities

### New Capabilities

- `markup-helpers`: Class, style, ARIA, data, and comment helpers with deterministic rendering, validation, and a documented trust boundary.

### Modified Capabilities

None.

## Impact

- New package `markup`.
- New tests in `markup`.
- Updated `examples/chat-room` views.
- `README.md` and `ROADMAP.md` gain the helper API and mark baked markup as the remaining work.
- No new dependency; the package builds on `maragu.dev/gomponents`.
