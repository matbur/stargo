# Proposal

## Why

Stargo renders HTML with gomponents but has no typed SVG constructors.
An inline icon therefore becomes a raw string or a long tree of `g.El` calls with hand-written element and attribute names.
Roadmap item 6.8 names the first inline SVG asset as the trigger, and `examples/chat-room` already embeds the send icon as a raw string.

## What Changes

- Add an `svg` package with element constructors for the shapes, structure, gradients, masks, clips, patterns, and text the examples use.
- Add attribute helpers with SVG-correct casing, including `viewBox`, kebab-case presentation attributes such as `stroke-width`, and `href`.
- Add a typed `svg.Attr` escape hatch for attributes the catalog does not cover.
- Keep the gomponents trust model: element and attribute names are trusted, attribute values are escaped, and raw markup stays explicit.
- Add tests for rendering, casing, escaping, nesting, and an SVG embedded in an HTML page through the existing render path.
- Replace the raw send-icon string in `examples/chat-room` with the catalog.
- Update `README.md` and `ROADMAP.md` 6.8.

## Capabilities

### New Capabilities

- `svg-catalog`: Typed SVG element constructors, correctly cased attribute helpers, a validated escape hatch, and escaping rules for inline SVG in a page.

### Modified Capabilities

None.

## Impact

- New package `svg`.
- New tests in `svg`.
- Updated `examples/chat-room/app/features/room/views.go`.
- `README.md` and `ROADMAP.md` document the catalog and what remains.
- No new dependency; the package builds on `maragu.dev/gomponents`.
