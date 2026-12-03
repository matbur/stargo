# Design

## Context

See `proposal.md`.
Stargo has no SVG surface, while gomponents already provides the renderer, attribute escaping, child ordering, and HTML embedding.
`examples/chat-room` currently stores one icon as a raw string, which bypasses both typing and the normal escaping path.

## Goals / Non-Goals

**Goals:**

- Keep gomponents as the only renderer and produce ordinary `g.Node` values.
- Make element and attribute names visible and typed at the call site.
- Keep the catalog limited to the elements and attributes the examples need.
- Reject invalid names in the escape hatch at construction time.

**Non-Goals:**

- Full SVG coverage, animation, filters, or SVG 2 mesh and hatch elements.
- A separate renderer, a parser, or a builder for standalone SVG documents.
- Baked templates, slots, or a template compiler; those belong to `add-baked-markup`.
- Automatic self-closing XML output; gomponents emits explicit end tags, which are valid SVG in HTML and XML.

## Decisions

### Element constructors wrap `g.El`

Each constructor is a small function returning `g.El(name, children...)`.
This preserves gomponents' node ordering, attribute filtering, and escaping instead of duplicating them.
The constructed node works everywhere an HTML node works, including the framework render path and SSE patches.

Alternative: a new node type with SVG-specific rendering.
Rejected because it would fork the renderer and break the interoperability that makes inline SVG cheap.

### Correct casing is encoded in each helper

SVG mixes camel-case names (`viewBox`, `clipPath`, `linearGradient`) with kebab-case presentation attributes (`stroke-width`, `stroke-linecap`).
The package writes those literal strings once in Go functions, so callers never spell them at the call site.
The escape hatch is the only path for names outside the catalog.

### The escape hatch validates the name

`svg.Attr` checks its name before delegating to `g.Attr`.
It rejects an empty name, control characters, whitespace, and the characters `"`, `'`, `<`, `>`, `/`, `=`, `&`, backtick, and backslash.
This matches the rule used by the markup helpers and prevents a name from breaking out of the attribute position.
The value stays escaped by gomponents.

### Scope and documentation stay honest

The package documents the exact catalog and calls out that it is not full SVG coverage.
Filters, animation, and mesh elements are omitted until an example needs them.

## Risks / Trade-offs

- A closing tag on an empty SVG shape is longer than a self-closing tag.
  Mitigation: correctness over byte count; both forms are valid in HTML and XML.
- Callers may expect every SVG attribute helper to exist.
  Mitigation: document the catalog and the validated `Attr` escape hatch.
- Element names are trusted.
  Mitigation: keep constructors static and never accept a name from user data.

## Migration Plan

Add the package, replace the raw icon string in `examples/chat-room`, and keep the old string out of the code.
No stored data or API changes, so rollback is deleting the package and restoring the raw string.
