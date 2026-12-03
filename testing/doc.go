// Package stargotest provides helpers for testing Stargo applications.
//
// A Client serves any http.Handler, including a *stargo.App, on a loopback
// test server. It keeps a cookie jar, follows redirects, and reports failures
// through the test interface passed to NewClient:
//
//	import (
//		"net/http"
//		"testing"
//
//		"github.com/matbur/stargo"
//		stargotest "github.com/matbur/stargo/testing"
//	)
//
//	func TestLobby(t *testing.T) {
//		app := stargo.New(stargo.WithTracer(nil))
//		app.HandleFunc("/", func(c *stargo.Ctx) error {
//			return c.HTML("<h1>Rooms</h1>")
//		})
//
//		client := stargotest.NewClient(t, app)
//		client.Get("/").AssertStatus(http.StatusOK).AssertContains("Rooms")
//	}
//
// The package has no DOM or CSS selector engine. Assertions match body
// fragments, and Render renders a page value with the same renderer that
// responses and patches use.
//
// Every helper that can fail calls Fatalf on the client's TB. A failed helper
// stops the test goroutine, so a chained assertion never runs on an invalid
// value.
//
// # Test tracer
//
// NewTracer records finished spans from the application under test. Pass its
// Tracer value to stargo.WithTracer, send requests with a Client, then query the
// recorded spans:
//
//	tracer := stargotest.NewTracer(t)
//	app := stargo.New(stargo.WithTracer(tracer.Tracer()))
//	client := stargotest.NewClient(t, app)
//	response := client.Get("/rooms/42")
//
//	span := tracer.SpanForResponse(response)
//	tracer.HasAttribute(span, "http.status", 200)
//	tracer.HasEvent(span, "rendered")
//
// Span, FindSpan, and SpanForResponse wait up to one second for a concurrent
// request to finish. Use WithSpanWait to change the wait. A missing span fails
// the test through TB; it never returns an empty record that could make an
// assertion pass by accident.
//
// The test tracer reports what the configured tracer recorded. It cannot prove
// that tracing is enabled, that a sampler kept a span, or that a production
// destination delivered it. Assert those settings separately when they matter.
// A sampled-out request still gets a response traceparent with the sampled flag
// clear, but no span to query.
//
// # Page checker
//
// NewPageChecker crawls local links from start paths. It reports 5xx responses,
// unexpected non-2xx/3xx responses, broken local links, duplicate HTML ids, and
// redirect loops:
//
//	checker := stargotest.NewPageChecker(t, client)
//	checker.Check("/")
//
// Check fails the test with every problem in one message. Collect returns a
// PageReport with Pages and Problems for callers that want their own assertions,
// and its Error value lists the problems.
//
// A crawl stays on the test server's scheme and host. External links are never
// requested, fragments are ignored, query strings are kept, and redirects are
// bounded. Links resolve against the response URL; a <base> element is ignored.
// Backslashes count as path separators, as in a browser, before the origin
// check. CheckRoutes and CheckApp start from every parameterless GET route in a
// route list, including exact end-of-path patterns such as /{$}; parameterized
// and non-GET routes are skipped instead of being given invented values.
package stargotest
