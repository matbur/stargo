# testing-helpers Specification

## Purpose

Defines test helpers for Stargo applications: a loopback HTTP test client with
cookie and redirect control, form and multipart request encoding, response
assertions, rendered-HTML helpers, and Datastar SSE event and patch parsing.

## Requirements

### Requirement: Test server lifecycle
A test client SHALL serve a supplied `http.Handler` on a loopback test server and SHALL release the server and idle connections when the test finishes.

#### Scenario: Handler under test
- **WHEN** a test creates a client for an application handler
- **THEN** requests reach that handler with the production routing and response path

#### Scenario: Relative paths
- **WHEN** a caller passes a path that does not start with a scheme or host
- **THEN** the client resolves it against the test server's base URL

#### Scenario: Cleanup
- **WHEN** the test ends or the client is closed explicitly
- **THEN** the server stops accepting connections and open idle connections are closed

### Requirement: Cookie jar
A test client SHALL keep a cookie jar by default, storing response cookies and sending matching cookies on later requests.

#### Scenario: Cookie round trip
- **WHEN** one response sets a cookie and a later request targets the same server
- **THEN** the later request carries that cookie

#### Scenario: Disabled jar
- **WHEN** a caller disables cookies
- **THEN** response cookies are not stored and later requests carry no stored cookies

#### Scenario: Cookie lookup
- **WHEN** a caller reads a stored cookie by name
- **THEN** the client reports its value and whether it exists

### Requirement: Redirect policy
A test client SHALL follow redirects by default and SHALL let a caller stop following them or cap how many are followed.

#### Scenario: Follow by default
- **WHEN** a handler redirects to another path
- **THEN** the client returns the final response and its status

#### Scenario: Stop following
- **WHEN** a caller disables redirect following
- **THEN** the client returns the redirect response with its status and location unchanged

#### Scenario: Redirect limit
- **WHEN** a redirect chain exceeds the configured limit
- **THEN** the client reports a test failure instead of returning a partial chain

### Requirement: Default request headers
A test client SHALL apply caller-supplied default headers to every request it sends.

#### Scenario: Header on every request
- **WHEN** a caller adds a default header and sends two requests
- **THEN** both requests carry that header

#### Scenario: Per-request override
- **WHEN** a request sets a header with the same name
- **THEN** the request value is sent instead of the default

### Requirement: Buffered requests
A test client SHALL return a buffered response with status, headers, and the complete body after the handler finishes.

#### Scenario: Simple request
- **WHEN** a caller sends a request to a handler that returns HTML
- **THEN** the response exposes the status, headers, and complete body

#### Scenario: Request body
- **WHEN** a caller sends a request with a body and content type
- **THEN** the handler receives the same bytes and media type

#### Scenario: Transport failure
- **WHEN** the request cannot be sent
- **THEN** the client reports a test failure naming the request target

### Requirement: URL-encoded form requests
A request helper SHALL encode form values as `application/x-www-form-urlencoded` with a single content type.

#### Scenario: Several values
- **WHEN** a caller sends a form with two values for one name
- **THEN** both values arrive in order and the content type is `application/x-www-form-urlencoded`

### Requirement: Multipart form requests
A request helper SHALL encode multipart fields and files with a generated boundary, preserving file names, content types, and repeated fields.

#### Scenario: Text fields and one file
- **WHEN** a caller sends a multipart form with fields and one file
- **THEN** the handler can read every field and the file content, name, and content type

#### Scenario: Default file content type
- **WHEN** a caller sends a file without a content type
- **THEN** the part uses `application/octet-stream`

#### Scenario: Repeated files
- **WHEN** a caller sends two files for the same field
- **THEN** the handler receives both in order

#### Scenario: Boundary
- **WHEN** a multipart request is sent
- **THEN** the content type names the same boundary used in the body

### Requirement: Buffered response access
A buffered response SHALL expose its body as text and SHALL decode a JSON body into a caller-provided value.

#### Scenario: Text body
- **WHEN** a response body is `hello`
- **THEN** reading it as text returns `hello`

#### Scenario: JSON body
- **WHEN** a response body is a JSON object and the caller decodes it
- **THEN** the provided value holds the decoded fields

#### Scenario: Invalid JSON
- **WHEN** the caller decodes a body that is not JSON
- **THEN** the client reports a test failure with the response body

### Requirement: Status and header assertions
A buffered response SHALL provide assertions for its status code and headers that report a failure with the request target, the expected value, and the actual value.

#### Scenario: Matching status
- **WHEN** a caller asserts the status of a matching response
- **THEN** the assertion passes and the response remains usable

#### Scenario: Wrong status
- **WHEN** a caller asserts a status that differs from the response
- **THEN** the test fails and the message names both values

#### Scenario: Missing header
- **WHEN** a caller asserts a header the response does not carry
- **THEN** the test fails and the message names the header

### Requirement: Fragment assertions
A response SHALL provide assertions for whether its body contains or omits fragments and for how many times a fragment occurs.

#### Scenario: Contained fragments
- **WHEN** every asserted fragment occurs in the body
- **THEN** the assertion passes

#### Scenario: Missing fragment
- **WHEN** an asserted fragment does not occur
- **THEN** the test fails and the message shows the missing fragment and the body

#### Scenario: Occurrence count
- **WHEN** a caller asserts a fragment count that differs from the body
- **THEN** the test fails and the message names the expected and actual counts

#### Scenario: Forbidden fragment
- **WHEN** a caller asserts that a fragment is absent and it occurs
- **THEN** the test fails and the message shows the fragment

### Requirement: Rendered HTML helper
A helper SHALL render a page value with the same renderer that responses and patches use.

#### Scenario: Writer renderer
- **WHEN** a caller renders a value implementing `Render(io.Writer) error`
- **THEN** the helper returns the rendered HTML

#### Scenario: String and bytes
- **WHEN** a caller renders a string or a byte slice
- **THEN** the helper returns it unchanged

### Requirement: SSE stream opening
A test client SHALL open a streaming request whose status and headers are available before the first event is read, and SHALL close the body when the caller is done.

#### Scenario: Headers before events
- **WHEN** an SSE handler sends headers and waits before its first event
- **THEN** the caller can assert the status and headers without waiting for an event

#### Scenario: Close
- **WHEN** the caller closes the stream
- **THEN** the response body is closed and later reads stop

### Requirement: SSE event parsing
A stream SHALL parse events with their type, id, retry, data lines, and comments, accepting both CRLF and LF line endings.

#### Scenario: Typed event
- **WHEN** a stream carries an event with a type and two data lines
- **THEN** the parsed event has that type and data lines joined with a newline

#### Scenario: Retry and id
- **WHEN** an event carries `id` and `retry` fields
- **THEN** the parsed event reports the id and the retry duration

#### Scenario: Comments
- **WHEN** a stream carries a comment-only block
- **THEN** the parsed event reports the comment and no type or data

#### Scenario: Event order
- **WHEN** several events arrive in order
- **THEN** reading them returns the same order

#### Scenario: End of stream
- **WHEN** the stream closes after the last event
- **THEN** the next read reports that no event is available

### Requirement: Datastar patch parsing
A stream SHALL parse Datastar element and signal patch events into typed values and SHALL let a caller skip events that are not patches.

#### Scenario: Element patch
- **WHEN** an event patches elements with a mode, selector, and HTML payload
- **THEN** the parsed patch reports the element kind, mode, selector, and payload

#### Scenario: Element patch view transition
- **WHEN** an event requests a view transition and a transition selector
- **THEN** the parsed patch reports both values

#### Scenario: Signal patch
- **WHEN** an event patches signals with JSON data
- **THEN** the parsed patch reports the decoded signal values

#### Scenario: Only if missing
- **WHEN** a signal patch sets the only-if-missing flag
- **THEN** the parsed patch reports the flag

#### Scenario: Skipping other events
- **WHEN** a caller reads patches and a ping event arrives first
- **THEN** the ping is skipped and the next patch is returned

#### Scenario: Invalid patch payload
- **WHEN** a patch event carries an invalid signal payload
- **THEN** the client reports a test failure naming the raw event

### Requirement: Failure reporting
Helper failures SHALL be reported through the test interface passed to the client, not by panicking or writing to standard output.

#### Scenario: Assertion failure
- **WHEN** any assertion fails
- **THEN** the test is marked failed with a message that names the request and the response

#### Scenario: Parse failure
- **WHEN** an SSE event or patch cannot be parsed
- **THEN** the test is marked failed with the raw event

### Requirement: Test tracer lifecycle
The test helpers SHALL provide a tracer that records finished spans in memory and SHALL expose that tracer for binding to an application under test.
The recorded set SHALL be resettable, and the tracer SHALL be closable and cleaned up when the test finishes.

#### Scenario: Finished span recorded
- **WHEN** an application bound to the test tracer finishes a request
- **THEN** the tracer reports one finished span for that request

#### Scenario: Reset between assertions
- **WHEN** a caller resets the tracer after one request
- **THEN** a later query does not see spans from the earlier request

#### Scenario: Cleanup
- **WHEN** the test finishes without closing the tracer
- **THEN** the registered cleanup closes it without a leak or panic

### Requirement: Span queries
The test tracer SHALL answer span lookups by name and by trace and span id, and SHALL return the full recorded span record.
A missing span SHALL fail the test through the test interface instead of returning a zero value.

#### Scenario: Find by name
- **WHEN** a request span named `GET /rooms` is finished and the caller searches for that name
- **THEN** the query returns the recorded span with its attributes and timing

#### Scenario: Find by id
- **WHEN** a caller looks up the trace and span id from a recorded span
- **THEN** the query returns the same span

#### Scenario: Missing span
- **WHEN** a caller looks up a span that was not recorded
- **THEN** the test fails with a message naming the lookup key and the number of recorded spans

### Requirement: Event and attribute queries
The test tracer SHALL answer whether a recorded span has a named event or an attribute with an expected value.
Attribute comparison SHALL use exact Go value equality, and a nil expected value SHALL test only for presence.

#### Scenario: Event present
- **WHEN** a span records an `exception` event and the caller queries that event name
- **THEN** the query reports true and lists the event with its attributes

#### Scenario: Event absent
- **WHEN** a span has no event with the queried name
- **THEN** the query reports false

#### Scenario: Attribute value
- **WHEN** a span has `http.status` set to `200` and the caller queries that value
- **THEN** the query reports true

#### Scenario: Attribute presence
- **WHEN** a caller queries an attribute key with a nil expected value
- **THEN** the query reports whether the key exists, regardless of its value

### Requirement: Response span link
A buffered client response SHALL expose the W3C span context from its `traceparent` header, and the test tracer SHALL resolve that context to the recorded server span by trace and span id.

#### Scenario: Linked response
- **WHEN** a traced request returns a response with a `traceparent` header and the caller resolves it through the test tracer
- **THEN** the resolved span is the request span that produced the response

#### Scenario: Missing trace context
- **WHEN** a response has no valid `traceparent` header and the caller resolves it through the test tracer
- **THEN** the test fails with a message saying the response carries no valid trace context

### Requirement: Concurrent span queries
Test tracer queries SHALL be safe while several requests finish at the same time, and lookups SHALL wait briefly for the expected span to finish.

#### Scenario: Concurrent requests
- **WHEN** several traced requests run concurrently and the test waits for all responses
- **THEN** every request has one recorded span and no query races or drops a span

#### Scenario: Late finish
- **WHEN** a caller queries a span immediately after reading a response
- **THEN** the query waits for the span to finish instead of failing spuriously

### Requirement: Page crawl scope
The page checker SHALL crawl from caller-supplied start paths and SHALL stay on the test server's origin.
It SHALL skip external hosts, ignore URL fragments, keep query strings, avoid revisiting a URL, and stop after a configurable page bound.
It SHALL treat backslashes as path separators before resolving a link, so a browser-style external target is not mistaken for a local path.

#### Scenario: Local crawl
- **WHEN** a start page links to another local page
- **THEN** the checker visits both pages

#### Scenario: External link
- **WHEN** a page links to a different scheme or host
- **THEN** the checker never requests the external target and reports no problem for it

#### Scenario: Fragment link
- **WHEN** a link points to `#section` or to another local page with a fragment
- **THEN** the fragment is ignored and the page is fetched at most once

#### Scenario: Query string
- **WHEN** two local links differ only by query string
- **THEN** each URL is checked once

#### Scenario: Loop
- **WHEN** two pages link to each other
- **THEN** each page is checked once and the crawl terminates

#### Scenario: Page bound
- **WHEN** the crawl reaches the configured page limit
- **THEN** it stops and reports a limit problem instead of growing without bound

### Requirement: Status problems
The page checker SHALL report every response with status 500 or above, and SHALL report any other response outside 200–399 unless the status is explicitly allowed.
A status problem SHALL name the page URL and the status code.

#### Scenario: Server error
- **WHEN** a reached page answers 500
- **THEN** the report contains a status problem for that page

#### Scenario: Missing page
- **WHEN** a reached page answers 404
- **THEN** the report contains a status problem for that page

#### Scenario: Allowed status
- **WHEN** a caller allows 401 and a reached page answers 401
- **THEN** the report contains no status problem for that page

#### Scenario: Redirect counted as reachable
- **WHEN** a page answers 302 and the redirect target succeeds
- **THEN** the report contains no status problem

### Requirement: Broken local links
The page checker SHALL report a broken-link problem for every same-origin link or resource reference whose target cannot be fetched or answers with a status problem.
The problem SHALL name the source page and the element and target that caused it.

#### Scenario: Missing target
- **WHEN** a page contains `<a href="/missing">` and the target answers 404
- **THEN** the report names the source page and that anchor

#### Scenario: Server error target
- **WHEN** a page contains an image whose source answers 500
- **THEN** the report names the source page and that image element

#### Scenario: Healthy link
- **WHEN** a page links to a target that answers 200
- **THEN** the report contains no broken-link problem for that link

#### Scenario: External target not checked
- **WHEN** a page links to an external host
- **THEN** no broken-link problem is reported for that link

### Requirement: Duplicate HTML ids
The page checker SHALL report an HTML page whose `id` attribute repeats a value within the document.
The problem SHALL name the page and the repeated id.

#### Scenario: Repeated id
- **WHEN** a page contains two elements with `id="feed"`
- **THEN** the report contains one duplicate-id problem for `feed`

#### Scenario: Unique ids
- **WHEN** every id on a page appears once
- **THEN** the report contains no duplicate-id problem for that page

### Requirement: Parameterless GET routes
Given a route list or an `*stargo.App`, the page checker SHALL check every parameterless GET route and SHALL skip routes with path or host placeholders, non-GET methods, and host-qualified patterns.
It SHALL accept route information in both the route-handle form and the raw pattern form, and SHALL treat exact end-of-path patterns as concrete paths: `/` for `/{$}` and `/files/` for `/files/{$}`.

#### Scenario: Static GET routes
- **WHEN** the route list contains GET routes `/` and `/about`
- **THEN** the checker starts from both paths

#### Scenario: Parameterized route
- **WHEN** the route list contains `GET /rooms/{id}`
- **THEN** the checker does not invent an id or request that path

#### Scenario: Non-GET route
- **WHEN** the route list contains a POST route
- **THEN** the checker does not request it

#### Scenario: Raw pattern form
- **WHEN** a route entry is `GET /{$}` with no separate method
- **THEN** the checker derives GET and starts from `/`

#### Scenario: Exact end-of-path route
- **WHEN** the route list contains `/files/{$}`
- **THEN** the checker starts from `/files/` instead of skipping a parameterless route

### Requirement: Redirect bounds
The page checker SHALL follow redirects within the same origin up to a configurable limit and SHALL report a problem when the limit is reached.
A redirect to an external host SHALL stop without following it.

#### Scenario: Redirect loop
- **WHEN** two paths redirect to each other and the limit is reached
- **THEN** the report contains a redirect problem and the crawl terminates

#### Scenario: External redirect
- **WHEN** a local path redirects to an external host
- **THEN** the external target is not requested

### Requirement: Page check reporting
The page checker SHALL offer a failing mode that reports every collected problem through `TB` in one failure, and a collecting mode that returns a report exposing its problems and an error value for assertions.

#### Scenario: Failing mode
- **WHEN** the crawl finds a status problem, a broken link, and a duplicate id
- **THEN** one test failure names all three problems

#### Scenario: Collecting mode
- **WHEN** a caller uses the collecting mode
- **THEN** no test failure occurs and the returned report lists the problems

#### Scenario: Clean crawl
- **WHEN** every start page and local link succeeds and ids are unique
- **THEN** the report has no problems and reports success
