# datastar-attributes

## ADDED Requirements

### Requirement: Animation frame and resize listeners
The package SHALL render `data-on-raf` and `data-on-resize` attributes from trusted expressions, with timing modifiers when requested.

#### Scenario: Animation frame
- **WHEN** a caller renders an animation frame listener for `draw()`
- **THEN** the attribute is `data-on-raf="draw()"`

#### Scenario: Throttled animation frame
- **WHEN** a caller throttles the listener by 100 milliseconds
- **THEN** the attribute name includes `throttle.100ms`

#### Scenario: Resize listener
- **WHEN** a caller renders a resize listener with a 50 millisecond debounce
- **THEN** the attribute name includes `debounce.50ms`

#### Scenario: Resize timing order
- **WHEN** a caller supplies both a debounce and a throttle
- **THEN** the debounce modifier appears before the throttle modifier

### Requirement: URL and view transition attributes
The package SHALL render `data-query-string`, `data-replace-url`, and `data-view-transition` attributes from supplied options and trusted expressions.

#### Scenario: Query string sync
- **WHEN** a caller syncs signals with the URL using history
- **THEN** the attribute name includes the `history` modifier

#### Scenario: Filtered query string
- **WHEN** a caller supplies an include or exclude pattern and the empty-filter option
- **THEN** the attribute carries `filter` and one filter object value

#### Scenario: Replace URL expression
- **WHEN** a caller supplies a JavaScript expression
- **THEN** the attribute is `data-replace-url="<expression>"`

#### Scenario: View transition expression
- **WHEN** a caller supplies a JavaScript expression
- **THEN** the attribute is `data-view-transition="<expression>"`

### Requirement: Scroll into view attribute
The package SHALL render a valueless `data-scroll-into-view` attribute with optional behavior, horizontal alignment, vertical alignment, and focus modifiers.

#### Scenario: Smooth centered scroll
- **WHEN** a caller requests smooth behavior and vertical centering
- **THEN** the attribute is `data-scroll-into-view__smooth__vcenter`

#### Scenario: Focus after scrolling
- **WHEN** a caller requests focus without other options
- **THEN** the attribute is `data-scroll-into-view__focus`

#### Scenario: Default scroll
- **WHEN** a caller supplies no options
- **THEN** the attribute is `data-scroll-into-view` with no value

#### Scenario: Invalid scroll option
- **WHEN** a behavior or alignment is outside the supported set
- **THEN** construction panics with a `datastar:` message

### Requirement: Single signal patch attribute
The package SHALL render one signal patch from a trusted JavaScript expression in a `data-signals` attribute, with an if-missing variant and nested dotted paths.

#### Scenario: Single signal
- **WHEN** a caller patches `name` with the expression `$input`
- **THEN** the rendered value is an object literal mapping `name` to the parenthesized expression

#### Scenario: Nested signal
- **WHEN** a caller patches `ui.open`
- **THEN** the rendered value nests `open` inside an `ui` object

#### Scenario: If missing
- **WHEN** a caller requests the if-missing form
- **THEN** the attribute name is `data-signals__ifmissing`

#### Scenario: Invalid signal name
- **WHEN** a signal name is empty or contains an empty path segment
- **THEN** construction panics

### Requirement: Multi-statement composition
`Effect`, `On`, and `Init` SHALL accept more than one JavaScript statement and run them in the supplied order.

#### Scenario: Several effect expressions
- **WHEN** a caller supplies two expressions to the effect helper
- **THEN** the rendered value joins them with `; ` in order

#### Scenario: Additional event statements
- **WHEN** a caller adds extra statements to an event attribute
- **THEN** the appended statements follow the first expression in order

#### Scenario: Additional initialization statements
- **WHEN** a caller adds extra statements to an initialization attribute
- **THEN** the appended statements follow the first expression in order

#### Scenario: No statements
- **WHEN** a helper receives no expression and no additional statement
- **THEN** construction panics with a `datastar:` message

### Requirement: Typed debounce and throttle timing
The package SHALL expose typed debounce and throttle values with a duration and leading and trailing edge control, and event helpers SHALL render the matching modifiers.

#### Scenario: Debounce defaults
- **WHEN** a caller debounces an event by 300 milliseconds
- **THEN** the modifier is `debounce.300ms` with trailing behavior

#### Scenario: Leading debounce
- **WHEN** a caller supplies a leading debounce without trailing behavior
- **THEN** the modifier is `debounce.300ms.leading.notrailing`

#### Scenario: Trailing throttle
- **WHEN** a caller supplies a trailing throttle with the default leading behavior
- **THEN** the modifier is `throttle.100ms.trailing`

#### Scenario: Disabled both edges
- **WHEN** a caller disables both the leading and trailing edges
- **THEN** construction panics because the listener would never run

#### Scenario: Short duration
- **WHEN** a duration is shorter than one millisecond
- **THEN** construction panics with a `datastar:` message
