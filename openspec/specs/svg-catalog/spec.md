# svg-catalog Specification

## Purpose
Provides typed SVG element and attribute constructors so inline icons and diagrams render from Go values instead of raw markup.

## Requirements

### Requirement: SVG element constructors
The package SHALL provide constructors for the structural, shape, text, gradient, clip, mask, and pattern elements listed in its documentation.
Each constructor SHALL render the SVG element name with the casing required by the SVG specification and SHALL accept child nodes for nesting.

#### Scenario: Shape element
- **WHEN** a caller renders a path constructor with a `d` attribute
- **THEN** the output contains a `path` element with that attribute

#### Scenario: Camel-case element
- **WHEN** a caller renders a linear gradient or clip path constructor
- **THEN** the element name is `linearGradient` or `clipPath`

#### Scenario: Nested elements
- **WHEN** a caller places circle and path nodes inside an SVG root
- **THEN** the output nests both children inside the `svg` element in order

### Requirement: Correct attribute casing
Attribute helpers SHALL render the attribute name required by the SVG specification.
Camel-case names such as `viewBox` SHALL keep their casing, and presentation attributes such as `stroke-width` SHALL use kebab case.

#### Scenario: View box
- **WHEN** a caller sets the view box helper
- **THEN** the output contains `viewBox="..."` and not `viewbox` or `view-box`

#### Scenario: Presentation attributes
- **WHEN** a caller sets stroke width, line cap, and line join helpers
- **THEN** the output contains `stroke-width`, `stroke-linecap`, and `stroke-linejoin`

### Requirement: Escaping and trust model
The package SHALL treat element and attribute names as trusted programmer input and SHALL escape attribute values.
Raw markup SHALL remain available only through an explicit trusted input such as a raw node.

#### Scenario: Attribute value escaped
- **WHEN** a caller passes text containing quotes, ampersands, or angle brackets as an attribute value
- **THEN** the output escapes those characters instead of breaking out of the attribute

#### Scenario: Text escaped
- **WHEN** a caller passes text containing angle brackets as SVG text content
- **THEN** the output escapes the text

#### Scenario: Raw markup is explicit
- **WHEN** a caller wants unescaped markup
- **THEN** the caller must use an explicitly raw node rather than an attribute or text helper

### Requirement: Validated escape hatch
The package SHALL provide an attribute escape hatch for names outside the catalog and SHALL reject an empty name, whitespace, control characters, and characters that could break out of the attribute position.

#### Scenario: Custom attribute accepted
- **WHEN** a caller uses the escape hatch with a valid custom attribute name
- **THEN** the attribute is rendered with its value escaped

#### Scenario: Invalid attribute name rejected
- **WHEN** a caller uses the escape hatch with an empty name, whitespace, a quote, or an angle bracket in the name
- **THEN** construction panics before rendering

### Requirement: HTML embedding
An SVG tree SHALL be usable as a gomponents node inside an HTML page without an adapter.

#### Scenario: Inline icon in a page
- **WHEN** a caller places an SVG root inside an HTML body and renders the page through the framework render path
- **THEN** the response contains the SVG markup inside the body
