# Design

## Context

See `proposal.md`.
The SVG catalog change already proved that small gomponents wrappers are enough for typed markup.
The same approach fits the remaining helper parity: compute one attribute value or one comment node, then let gomponents escape the parts it understands.

## Goals / Non-Goals

**Goals:**

- Keep the helpers small, dependency-free, and usable anywhere a `g.Node` is accepted.
- Make every map-backed render deterministic.
- Reject invalid names and CSS shapes with a clear panic at construction time.
- Keep the trust boundary visible in the package and README documentation.

**Non-Goals:**

- A CSS parser, a class-merging utility such as Tailwind conflict resolution, or a style cascade engine.
- HTML element or attribute catalogs beyond these helpers.
- Baked templates, slots, or any template compiler; those stay in `add-baked-markup`.
- A general sanitizer for user-authored HTML.

## Decisions

### One attribute value per helper

`Classes`, `Styles`, `Aria`, and `Data` each return `g.Node`.
`Classes` and `Styles` compute one value and use `g.Attr`, so gomponents escapes it.
`Aria` and `Data` return a `g.Group` of individual attribute nodes, which gomponents filters and renders as attributes when placed inside an element.

Alternative: return a string for the caller to pass to `g.Attr`.
Rejected because it loses the attribute node shape and makes it easy to paste an unescaped value into raw markup.

### Deterministic ordering

Strings and `Class` values keep argument order.
Map-backed class conditionals and every `Aria`, `Data`, and `Styles` map sort their keys lexicographically before rendering.
Go map iteration is randomized, so sorting is the only way to keep output stable across runs and tests.

### Class input shape

`Classes` accepts `string`, `[]string`, `map[string]bool`, `Class`, and `nil` through a variadic `any` parameter.
`If(name, on)` builds a `Class`, so the common conditional stays readable and typed at the call site while unconditional tokens stay plain strings.

Alternative: a single `map[string]bool` parameter.
Rejected because it cannot express an ordered unconditional prefix, which is the common `base` plus conditional modifiers shape.

### CSS validation stays literal

The style helper rejects the characters that can end a declaration or start a block (`;`, `{`, `}`, `\`), rejects `/*`, and tracks quotes, parentheses, and brackets.
Unclosed delimiters are rejected because the browser would read the following declarations as part of the value.
Property names also reject `:`, whitespace, control characters, and a leading `@`.
The checks are written directly rather than through a regex so the allowed and rejected characters are obvious.

### Comment encoding

`Comment` replaces `-` with `&#45;` and `>` with `&gt;` before wrapping the content.
That guarantees the comment content contains no `--` and no `-->`, including at the content boundaries.
Parsers do not decode entities inside comments, so the comment text reads back with those entities.
The helper documents the fidelity trade-off and points exact bytes at `g.Raw`.

### Name validation is shared

`ValidateAttributeName` implements the same rule for ARIA, data, and any caller-provided name.
The rule rejects empty names, control characters, whitespace, and `"`, `'`, `<`, `>`, `/`, `=`, `&`, backtick, and backslash.
It allows ordinary punctuation such as `-`, `_`, `.`, `:`, and `@` so attributes like `@click` and namespaced names remain possible.

## Risks / Trade-offs

- `Classes` accepts `any`, so an unsupported type fails at runtime.
  Mitigation: panic with the offending type and document the accepted set.
- Comment entities are not decoded by parsers.
  Mitigation: document that the safe default trades byte fidelity for injection safety.
- CSS validation is not a full grammar.
  Mitigation: reject the shapes that can break out and keep the helper for simple inline declarations.

## Migration Plan

Add the package, replace hand-written attributes in `examples/chat-room`, and document the API.
No stored data or public API changes, so rollback is deleting the package and restoring the hand-written attributes.
