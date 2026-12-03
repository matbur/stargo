# datastar-actions

## ADDED Requirements

### Requirement: Additional fetch verbs and actions
The package SHALL render `@query`, `@clipboard`, `@intl`, and `@fit` actions with quoted literal text where the action takes text, and trusted JavaScript expressions where the action takes an expression.

#### Scenario: Query action
- **WHEN** a caller builds a query action for `/search`
- **THEN** the rendered string is `@query('/search')`

#### Scenario: Clipboard action
- **WHEN** a caller copies the text `hello` with the clipboard action
- **THEN** the rendered string is `@clipboard('hello')`

#### Scenario: Base64 clipboard
- **WHEN** a caller requests the base64 clipboard form
- **THEN** the rendered string passes `true` as the second argument

#### Scenario: Internationalized value
- **WHEN** a caller formats the expression `$date` as a datetime with the locale `en`
- **THEN** the rendered string is `@intl('datetime', $date, undefined, 'en')`

#### Scenario: Internationalized options
- **WHEN** a caller supplies options for an internationalized value
- **THEN** the options render as one deterministic JavaScript object whose string values are quoted

#### Scenario: Fit action
- **WHEN** a caller remaps an expression from one numeric range to another
- **THEN** the rendered string passes the expression, four finite bounds, and the clamp and round flags

#### Scenario: Invalid internationalized type or fit bounds
- **WHEN** the internationalized type is unknown or a fit bound is not finite
- **THEN** construction panics with a `datastar:` message

### Requirement: Bulk signal actions
The package SHALL render `@peek`, `@setAll`, and `@toggleAll` actions, with optional include and exclude filters on the bulk actions.

#### Scenario: Peek
- **WHEN** a caller reads `$value` without subscribing
- **THEN** the rendered string is `@peek($value)`

#### Scenario: Set all
- **WHEN** a caller sets all matching signals to `false`
- **THEN** the rendered string is `@setAll(false)`

#### Scenario: Toggle all with filter
- **WHEN** a caller toggles matching boolean signals with an include pattern
- **THEN** the action carries one filter object with an `include` entry

#### Scenario: Invalid filter
- **WHEN** a bulk action receives an empty, multiline, or unescaped-slash pattern
- **THEN** construction panics with a `datastar:` message

### Requirement: Query parameters
A fetch action option SHALL append URL query parameters to the path, encoding names and values as data rather than JavaScript.

#### Scenario: Two query parameters
- **WHEN** a caller adds the parameters `page` with `2` and `q` with `a b`
- **THEN** the action path carries `page=2` and `q=a+b`, sorted by parameter name

#### Scenario: Existing query string
- **WHEN** the path already contains a query string
- **THEN** the new parameters are appended with `&` instead of a second `?`

#### Scenario: Empty query map
- **WHEN** a caller supplies no query parameters
- **THEN** the path is unchanged

### Requirement: JavaScript literals
The package SHALL expose a helper that renders strings, finite numbers, booleans, null, maps, and arrays as JavaScript literals that are safe inside an expression.

#### Scenario: String literal
- **WHEN** a caller renders the text `O'Brien`
- **THEN** the result is a single-quoted JavaScript string with the quote escaped

#### Scenario: Object literal
- **WHEN** a caller renders a map
- **THEN** the result is an object literal with deterministic key order and recursive values

#### Scenario: Array literal
- **WHEN** a caller renders a slice
- **THEN** the result is an array literal with each element rendered recursively

#### Scenario: Unsupported value
- **WHEN** a caller renders a channel, function, or non-finite number
- **THEN** construction panics with a `datastar:` message
