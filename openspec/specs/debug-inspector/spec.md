# debug-inspector Specification

## Purpose
Defines a development-only HTML overlay that shows the route table, the current
request, its trace identity, and live relay subjects without leaving the
browser.

## Requirements

### Requirement: Opt-in activation
The inspector SHALL be disabled by default. It SHALL be enabled by an explicit
option or by the `STARGO_DEBUG` environment variable, and an explicit option
SHALL take precedence over the environment.

#### Scenario: Disabled by default
- **WHEN** an application installs the inspector middleware without an option or environment variable
- **THEN** responses pass through unchanged and contain no overlay

#### Scenario: Environment enables
- **WHEN** `STARGO_DEBUG` is `1` or `true` and no explicit option is given
- **THEN** HTML responses carry the overlay

#### Scenario: Explicit option wins
- **WHEN** `STARGO_DEBUG` is `1` and the application passes an explicit disabled option
- **THEN** no overlay is injected

#### Scenario: Unrecognized environment value
- **WHEN** `STARGO_DEBUG` holds a value other than `1` or `true`
- **THEN** the inspector stays disabled

### Requirement: HTML-only injection
The middleware SHALL inject the overlay only into complete HTML responses. It
SHALL leave streamed responses, non-HTML content types, and responses without a
body unchanged, and it SHALL preserve the original status, headers, and body.

#### Scenario: HTML document
- **WHEN** a handler sends `text/html` with a `200` status and a body containing `</body>`
- **THEN** the overlay appears immediately before `</body>`

#### Scenario: HTML without a body close tag
- **WHEN** a handler sends `text/html` whose body has no `</body>`
- **THEN** the overlay is appended to the end of the body

#### Scenario: Live stream
- **WHEN** a handler starts a Server-Sent Events response
- **THEN** the middleware does not buffer, delay, or modify the stream

#### Scenario: Other content types
- **WHEN** a handler sends JSON, plain text, or a redirect
- **THEN** the response reaches the client byte for byte with its original status and headers

#### Scenario: Partial content
- **WHEN** a handler sends a `206` HTML response
- **THEN** the overlay is not injected

### Requirement: Overlay contents
The overlay SHALL display the request method, path, matched route pattern,
response status, request duration, trace id, span id, the registered route
table, and the relay subscription patterns. Missing information SHALL render as
an explicit placeholder instead of breaking the overlay.

#### Scenario: Complete request
- **WHEN** an HTML request matches a registered route with tracing and relay data available
- **THEN** the overlay shows the route pattern, method, path, status, duration, trace id, span id, route table, and relay subjects

#### Scenario: Tracing disabled
- **WHEN** no span is active for the request
- **THEN** the trace and span fields show a placeholder and the rest of the overlay still renders

#### Scenario: No live subscriptions
- **WHEN** the relay has no active subscriptions
- **THEN** the relay section states that none are active

#### Scenario: Untrusted values
- **WHEN** a request path or a relay pattern contains HTML markup
- **THEN** the overlay escapes it instead of rendering markup

### Requirement: Self-contained overlay
The overlay SHALL be one self-contained fragment with inline styles and
scripts, no external requests, and a `data-ignore-morph` attribute so Datastar
patches do not remove it.

#### Scenario: No extra requests
- **WHEN** the overlay renders
- **THEN** it references no external stylesheet, script, font, or image

#### Scenario: Datastar morph
- **WHEN** a live patch morphs the document
- **THEN** the overlay element carries `data-ignore-morph` and survives

#### Scenario: Draggable
- **WHEN** the user drags the overlay by its header
- **THEN** it moves within the viewport without affecting page layout
