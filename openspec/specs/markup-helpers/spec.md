# markup-helpers Specification

## Purpose
Provides small typed helpers for common attributes and trusted comments, with deterministic output and validation that keeps each value inside its own attribute or declaration.

## Requirements

### Requirement: Class composition
The package SHALL provide a class helper that accepts unconditional tokens and conditional values and renders one space-separated `class` attribute value.
Unconditional tokens SHALL keep their argument order, and conditional tokens from a map SHALL be rendered in sorted name order so the output is deterministic.

#### Scenario: Conditional token
- **WHEN** a caller passes an always-present class and a conditional class whose condition is true
- **THEN** both classes appear in one `class` attribute separated by a space

#### Scenario: False condition
- **WHEN** a caller passes a conditional class whose condition is false
- **THEN** that class is omitted

#### Scenario: Map order
- **WHEN** a caller passes a class map with several true entries
- **THEN** the rendered names follow sorted key order regardless of map iteration

#### Scenario: Escaped token
- **WHEN** a class name contains a quote, an ampersand, or an angle bracket
- **THEN** the attribute value escapes it instead of breaking out of the attribute

### Requirement: Style declarations
The package SHALL provide a style helper that renders a CSS declaration map as one `style` attribute value in sorted property order.
It SHALL reject a property name or value that could end the declaration, open a block, start a comment, or leave a quote, parenthesis, or bracket open.

#### Scenario: Declarations rendered
- **WHEN** a caller passes several declarations
- **THEN** the output contains each `property:value;` pair with properties in sorted order

#### Scenario: Separator in value
- **WHEN** a value contains a semicolon, brace, or backslash
- **THEN** construction panics before rendering

#### Scenario: Unbalanced value
- **WHEN** a value has an unclosed quote, parenthesis, or bracket, or opens a CSS comment
- **THEN** construction panics before rendering

#### Scenario: Invalid property
- **WHEN** a property name is empty, starts with `@`, or contains a separator or whitespace
- **THEN** construction panics before rendering

### Requirement: ARIA and data attributes
The package SHALL provide helpers that render a flat map as `aria-*` or `data-*` attributes in sorted name order.
Each name SHALL be validated before rendering, and each value SHALL be escaped.

#### Scenario: ARIA attributes
- **WHEN** a caller passes a map with several ARIA names
- **THEN** the output contains `aria-` prefixed attributes in sorted order

#### Scenario: Data attributes
- **WHEN** a caller passes a map with several data names
- **THEN** the output contains `data-` prefixed attributes in sorted order

#### Scenario: Invalid suffix
- **WHEN** a name is empty, contains whitespace, a quote, an angle bracket, or another character that could break out of the attribute position
- **THEN** construction panics before rendering

#### Scenario: Value escaped
- **WHEN** an ARIA or data value contains a quote, an ampersand, or an angle bracket
- **THEN** the rendered attribute value escapes it

### Requirement: Attribute-name validation helper
The package SHALL expose an attribute-name validation function that reports an error for an empty name, control characters, whitespace, and the characters `"`, `'`, `<`, `>`, `/`, `=`, `&`, backtick, and backslash.

#### Scenario: Valid name
- **WHEN** the validator receives a normal attribute name such as `data-user-id`
- **THEN** it returns no error

#### Scenario: Invalid name
- **WHEN** the validator receives an empty name or a name containing whitespace, a control character, or a breaking character
- **THEN** it returns an error

### Requirement: Safe comments
The package SHALL provide a comment helper that renders trusted content as an HTML comment without producing a double hyphen or an early comment close in the comment content.
The safe default SHALL encode any character that could form `--` or `-->` in the output.

#### Scenario: Comment rendered
- **WHEN** a caller renders a comment with ordinary text
- **THEN** the output is wrapped in `<!--` and `-->`

#### Scenario: Injection attempt
- **WHEN** the content contains `-->` or a script close sequence
- **THEN** the comment content contains no `--` and no early comment close

#### Scenario: Trusted bytes stay explicit
- **WHEN** a caller needs exact comment bytes
- **THEN** the caller must use an explicit raw node instead of the safe helper

### Requirement: Trust boundary
The helpers SHALL treat attribute and property names as trusted programmer input while escaping values and text.
Raw markup SHALL remain explicit and SHALL NOT be accepted through the safe helpers.

#### Scenario: Values escaped
- **WHEN** a helper receives a value with HTML metacharacters
- **THEN** the rendered output escapes the value

#### Scenario: Raw markup is explicit
- **WHEN** a caller wants unescaped markup
- **THEN** the caller must use an explicitly raw node
