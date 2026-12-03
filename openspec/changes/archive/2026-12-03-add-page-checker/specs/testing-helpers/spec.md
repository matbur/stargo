# Spec Delta

## ADDED Requirements

### Requirement: Page crawl scope
The page checker SHALL crawl from caller-supplied start paths and SHALL stay on the test server's origin.
It SHALL skip external hosts, ignore URL fragments, keep query strings, avoid revisiting a URL, and stop after a configurable page bound.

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
It SHALL accept route information in both the route-handle form and the raw pattern form, and SHALL treat an exact root pattern as `/`.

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
