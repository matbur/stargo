# Proposal

## Why

A handler test proves one response, but it does not prove that the links on a
page resolve, that every reachable page avoids a server error, or that HTML
ids stay unique.
Those defects appear after a route rename, a moved asset, or a copied view, and
manual clicks miss them once a UI has enough pages.
Stario ships a page checker for exactly this coverage, and stargo should offer
the same check against its own test client and route list.

## What Changes

- Add a page checker to `stargotest` that starts from paths or from an app's
  route list and crawls same-origin links.
- Report response status problems, including every 5xx and any unexpected
  non-2xx/3xx response, with the page and element that led to it.
- Report broken local links, duplicate HTML `id` values, and redirect loops.
- Check every parameterless GET route from a route list or an `*stargo.App`,
  skipping parameterized routes instead of inventing values.
- Stay same-origin: never follow an external host, ignore fragments, keep query
  strings sane, bound redirects, and avoid revisiting a URL.
- Provide both a failing mode that reports every problem through `TB` and a
  collecting mode that returns a report for assertions.
- Document the API and update `examples/hello-world` tests to use both the page
  checker and the test tracer.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `testing-helpers`: adds a same-origin page checker with status, link, and
  duplicate-id reporting.

## Impact

- New `testing/pages.go` and tests.
- New module dependency: `golang.org/x/net/html` for tolerant HTML parsing; no
  other dependency is added.
- `testing/doc.go`, `README.md`, and `examples/hello-world` tests.
- Existing client behavior is unchanged; the checker builds its own bounded
  request loop from the test client's server and cookie jar.
