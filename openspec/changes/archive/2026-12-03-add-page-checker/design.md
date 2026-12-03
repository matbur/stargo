# Design

## Context

See `proposal.md` for motivation.
`stargotest.Client` owns a loopback `httptest.Server`, an `http.Client`, and a
cookie jar, and its helpers call `Fatalf` when a request fails.
A crawling helper cannot use the fatal request path in collecting mode, because
one broken link must not stop the crawl before the other problems are found.
The package has no HTML parser today, and the repository has no DOM dependency.

## Goals / Non-Goals

**Goals:**

- One bounded breadth-first crawl over local navigation links and local assets.
- Problems that carry the source page and the element or id that caused them.
- A failing mode that shows every problem once, and a collecting mode that
  returns the same data without touching `TB`.
- Route-list scanning that never guesses placeholder values.

**Non-Goals:**

- JavaScript execution, form submission, or rendered-DOM inspection.
- CSS selector assertions, accessibility audits, or external link checking.
- Same-host multi-tenant crawling; host-qualified routes stay out of the default
  route scan.
- A general HTTP load tester or a replacement for the existing client.

## Decisions

### The checker owns a bounded request loop

`NewPageChecker` takes a `Client` and copies its `http.Client` configuration.
The copy shares the transport and cookie jar, so requests keep the client's
cookies, but it has its own redirect policy and timeout.
The checker never calls `Client.Get`, because that path fails the test on a
transport error and would abort a collecting run.

Alternative: require the caller to pass a `WithoutRedirects` client and follow
redirects manually.
Rejected because cookie and transport behavior would need duplicating, and the
caller could silently change redirect settings.

### HTML is parsed with `golang.org/x/net/html`

The tokenizer walks start and self-closing tags without building a full tree.
That is enough to collect `href` and `src` values and every `id` attribute, and
it tolerates the malformed markup a page checker is likely to meet.
The dependency is limited to the tokenizer package and is used only by the test
helper.

Alternative: regular expressions over the response body.
Rejected because quoted attributes, comments, and malformed tags make correctness
fragile.

### Links and resources share one edge list

Every same-origin `href` or `src` becomes an edge from the source page to the
resolved URL, with an element description such as `<a href="/missing">`.
The crawl fetches each distinct URL once and records its final status or error.
After the crawl, every edge whose target had a status problem or a fetch error
becomes a broken-link problem.
This separates discovery from reporting, so a target that is reached from two
pages produces one status problem and two precise link problems.

External schemes, external hosts, empty values, fragments, and non-HTTP schemes
such as `mailto:` are skipped before an edge is created.

### Same-origin means scheme and host match the test server

Resolution uses the source page URL, not the original start path, so relative
links after an in-origin redirect stay correct.
A URL is canonicalized by removing the fragment and keeping the query string.
The visited set uses that canonical form, so a fragment cannot re-fetch a page
and two different queries are checked separately.

Redirects are followed only inside the origin.
The redirect callback returns a sentinel error when the limit is reached and
`http.ErrUseLastResponse` when the next hop leaves the origin.
The first produces a redirect problem; the second leaves a normal 3xx response
that the crawler does not follow.

### Status problems are evaluated against an allow list

Statuses 200–399 are healthy.
Statuses 500 and above are always problems.
Other statuses are problems unless the caller allowed them with
`AllowStatus`, which covers intentional 401 or 403 pages in a crawl.
A 3xx remains healthy because the client already followed same-origin hops; a
redirect loop is reported separately.

### Reporting has two modes over one report

`Collect` runs the crawl and returns a `PageReport` with the visited pages,
problems, and `Error()`.
`Check` runs the same crawl and calls `Fatalf` once with every problem when the
report is not clean.
`CheckRoutes` and `CheckApp` build the start paths from a route list, then use
the same report path.
One combined failure keeps all problems visible while respecting the existing
`TB` interface, which has no non-fatal error method.

### Route scanning accepts both route list forms

`App.Routes` returns `RouteInfo` values whose method and pattern layout differs
between `Handle` and `HandleFunc`.
The scanner reads an explicit method first, otherwise splits a leading method
token from a raw pattern.
It accepts GET and method-less entries, converts the exact root pattern
`/{$}` to `/`, and rejects any remaining `{` or `}` placeholder and any
host-qualified pattern.

## Risks / Trade-offs

- Fetching assets as well as pages can make a crawl larger than expected.
  Mitigation: a default page bound, a configurable limit, and an explicit limit
  problem.
- A page with many query variants can grow the queue.
  Mitigation: fragments are dropped, URLs are deduplicated, and the page bound
  stops unbounded growth.
- The tokenizer does not resolve `<base href>`.
  Mitigation: document that links resolve against the response URL; `<base>` is
  rare in Stargo pages.
- A redirected response body may be empty, so duplicate-id checks see no content.
  Mitigation: status and link checks still run; document the behavior.
- The shared cookie jar means a crawl can change session state.
  Mitigation: this matches normal browsing, and callers can pass a client with a
  separate or disabled jar.
