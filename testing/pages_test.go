package stargotest_test

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/matbur/stargo"
	"github.com/matbur/stargo/route"
	stargotest "github.com/matbur/stargo/testing"
)

func brokenMux() *http.ServeMux {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /{$}", func(w http.ResponseWriter, _ *http.Request) {
		_, _ = fmt.Fprint(w, `<!doctype html>
<html><body>
<a id="top" href="#top">top</a>
<a href="/missing">missing</a>
<a href="/boom">boom</a>
<img src="/image.png">
<span id="feed">one</span>
<p id="feed">two</p>
<a href="https://example.com/external">external</a>
<a href="mailto:test@example.com">mail</a>
</body></html>`)
	})
	mux.HandleFunc("GET /missing", func(w http.ResponseWriter, _ *http.Request) {
		http.Error(w, "missing", http.StatusNotFound)
	})
	mux.HandleFunc("GET /boom", func(w http.ResponseWriter, _ *http.Request) {
		http.Error(w, "boom", http.StatusInternalServerError)
	})
	mux.HandleFunc("GET /image.png", func(w http.ResponseWriter, _ *http.Request) {
		http.Error(w, "image", http.StatusInternalServerError)
	})
	return mux
}

func countProblems(report *stargotest.PageReport, kind stargotest.PageProblemKind) int {
	count := 0
	for _, problem := range report.Problems {
		if problem.Kind == kind {
			count++
		}
	}
	return count
}

func TestPageCheckerReportsBrokenPage(t *testing.T) {
	t.Parallel()

	client := stargotest.NewClient(t, brokenMux())
	checker := stargotest.NewPageChecker(t, client)
	report := checker.Collect("/")

	if report.OK() {
		t.Fatal("report is OK, want problems")
	}
	if got := countProblems(report, stargotest.ProblemStatus); got != 3 {
		t.Fatalf("status problems = %d, want 3\n%s", got, report.Error())
	}
	if got := countProblems(report, stargotest.ProblemLink); got != 3 {
		t.Fatalf("link problems = %d, want 3\n%s", got, report.Error())
	}
	if got := countProblems(report, stargotest.ProblemDuplicateID); got != 1 {
		t.Fatalf("duplicate-id problems = %d, want 1\n%s", got, report.Error())
	}
	if !strings.Contains(report.Error(), "duplicate-id") || !strings.Contains(report.Error(), `id="feed"`) {
		t.Fatalf("error = %q, want duplicate id details", report.Error())
	}
	if !strings.Contains(report.Error(), `<a href="/missing">`) {
		t.Fatalf("error = %q, want link element details", report.Error())
	}
	for _, page := range report.Pages {
		if strings.Contains(page.URL, "example.com") {
			t.Fatalf("crawled external page %q", page.URL)
		}
	}
}

func TestPageCheckerCleanPage(t *testing.T) {
	t.Parallel()

	mux := http.NewServeMux()
	mux.HandleFunc("GET /{$}", func(w http.ResponseWriter, _ *http.Request) {
		_, _ = fmt.Fprint(w, `<html><body><a href="/about">about</a><p id="intro">hello</p></body></html>`)
	})
	mux.HandleFunc("GET /about", func(w http.ResponseWriter, _ *http.Request) {
		_, _ = fmt.Fprint(w, `<html><body><p id="about">about</p></body></html>`)
	})

	client := stargotest.NewClient(t, mux)
	report := stargotest.NewPageChecker(t, client).Check("/")
	if !report.OK() {
		t.Fatalf("report = %+v", report.Problems)
	}
	if len(report.Pages) != 2 {
		t.Fatalf("pages = %d, want 2", len(report.Pages))
	}
}

func TestPageCheckerSkipsExternalHost(t *testing.T) {
	t.Parallel()

	var hits atomic.Int64
	external := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		hits.Add(1)
		_, _ = w.Write([]byte("external"))
	}))
	t.Cleanup(external.Close)

	mux := http.NewServeMux()
	mux.HandleFunc("GET /{$}", func(w http.ResponseWriter, _ *http.Request) {
		_, _ = fmt.Fprintf(w, `<html><body><a href="%s/secret">external</a></body></html>`, external.URL)
	})

	client := stargotest.NewClient(t, mux)
	report := stargotest.NewPageChecker(t, client).Collect("/")
	if !report.OK() {
		t.Fatalf("report = %+v", report.Problems)
	}
	if hits.Load() != 0 {
		t.Fatalf("external server received %d requests", hits.Load())
	}
}

func TestPageCheckerSameOriginVariants(t *testing.T) {
	t.Parallel()

	var externalHits atomic.Int64
	external := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		externalHits.Add(1)
		_, _ = w.Write([]byte("external"))
	}))
	t.Cleanup(external.Close)
	externalHost := strings.TrimPrefix(external.URL, "http://")

	var client *stargotest.Client
	var localHits atomic.Int64
	mux := http.NewServeMux()
	mux.HandleFunc("GET /{$}", func(w http.ResponseWriter, _ *http.Request) {
		localURL := client.URL("/local")
		_, _ = fmt.Fprintf(w, `<html><body>
<a href="%s">absolute local</a>
<a href="%s">absolute external</a>
<a href="//%s/secret">protocol relative</a>
<a href="http://user:pass@%s/secret">userinfo external</a>
<a href="\\%s/secret">backslash external</a>
<link rel="stylesheet" href="/style.css">
</body></html>`, localURL, external.URL, externalHost, externalHost, externalHost)
	})
	mux.HandleFunc("GET /local", func(w http.ResponseWriter, _ *http.Request) {
		localHits.Add(1)
		_, _ = fmt.Fprint(w, `<html><body><p id="local">local</p></body></html>`)
	})
	mux.HandleFunc("GET /style.css", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/css")
		_, _ = w.Write([]byte("body{}"))
	})

	client = stargotest.NewClient(t, mux)
	report := stargotest.NewPageChecker(t, client).Collect("/")
	if !report.OK() {
		t.Fatalf("report = %+v", report.Problems)
	}
	if localHits.Load() != 1 {
		t.Fatalf("local handler received %d requests, want 1", localHits.Load())
	}
	if externalHits.Load() != 0 {
		t.Fatalf("external server received %d requests", externalHits.Load())
	}
	for _, page := range report.Pages {
		if strings.Contains(page.URL, externalHost) {
			t.Fatalf("crawled external page %q", page.URL)
		}
	}
}

func TestPageCheckerDuplicateIDNested(t *testing.T) {
	t.Parallel()

	mux := http.NewServeMux()
	mux.HandleFunc("GET /{$}", func(w http.ResponseWriter, _ *http.Request) {
		_, _ = fmt.Fprint(w, `<html><body>
<div id="feed"><span id="feed">one</span><p id="unique">two</p></div>
<section id="feed">three</section>
</body></html>`)
	})

	client := stargotest.NewClient(t, mux)
	report := stargotest.NewPageChecker(t, client).Collect("/")
	if got := countProblems(report, stargotest.ProblemDuplicateID); got != 1 {
		t.Fatalf("duplicate-id problems = %d, want 1\n%s", got, report.Error())
	}
	if !strings.Contains(report.Error(), `id="feed"`) {
		t.Fatalf("error = %q, want the repeated id", report.Error())
	}
}

func TestPageCheckerBoundsRedirects(t *testing.T) {
	t.Parallel()

	mux := http.NewServeMux()
	mux.HandleFunc("GET /loop", func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, "/loop2", http.StatusFound)
	})
	mux.HandleFunc("GET /loop2", func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, "/loop", http.StatusFound)
	})

	client := stargotest.NewClient(t, mux)
	report := stargotest.NewPageChecker(t, client, stargotest.WithPageRedirects(3)).Collect("/loop")
	if got := countProblems(report, stargotest.ProblemRedirect); got != 1 {
		t.Fatalf("redirect problems = %d, want 1\n%s", got, report.Error())
	}
	if len(report.Pages) != 0 {
		t.Fatalf("pages = %d, want 0", len(report.Pages))
	}
}

func TestPageCheckerSkipsExternalStart(t *testing.T) {
	t.Parallel()

	var hits atomic.Int64
	external := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		hits.Add(1)
		_, _ = w.Write([]byte("external"))
	}))
	t.Cleanup(external.Close)

	client := stargotest.NewClient(t, http.NotFoundHandler())
	report := stargotest.NewPageChecker(t, client).Collect(external.URL)
	if !report.OK() || len(report.Pages) != 0 {
		t.Fatalf("report = %+v, want an empty clean report", report.Problems)
	}
	if hits.Load() != 0 {
		t.Fatalf("external server received %d requests", hits.Load())
	}
}

func TestPageCheckerDoesNotFollowExternalRedirect(t *testing.T) {
	t.Parallel()

	var hits atomic.Int64
	external := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		hits.Add(1)
		_, _ = w.Write([]byte("external"))
	}))
	t.Cleanup(external.Close)

	mux := http.NewServeMux()
	mux.HandleFunc("GET /{$}", func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, external.URL, http.StatusFound)
	})

	client := stargotest.NewClient(t, mux)
	report := stargotest.NewPageChecker(t, client).Collect("/")
	if !report.OK() {
		t.Fatalf("report = %+v", report.Problems)
	}
	if hits.Load() != 0 {
		t.Fatalf("external server received %d requests", hits.Load())
	}
}

func TestPageCheckerRouteList(t *testing.T) {
	t.Parallel()

	var parameterized atomic.Int64
	var hostRoute atomic.Int64
	mux := http.NewServeMux()
	mux.HandleFunc("GET /{$}", func(w http.ResponseWriter, _ *http.Request) {
		_, _ = fmt.Fprint(w, `<html><body><a href="/about">about</a></body></html>`)
	})
	mux.HandleFunc("GET /about", func(w http.ResponseWriter, _ *http.Request) {
		_, _ = fmt.Fprint(w, `<html><body><p id="about">about</p></body></html>`)
	})
	mux.HandleFunc("GET /rooms/{id}", func(w http.ResponseWriter, _ *http.Request) {
		parameterized.Add(1)
		_, _ = w.Write([]byte("room"))
	})
	mux.HandleFunc("GET /foo/{$}", func(w http.ResponseWriter, _ *http.Request) {
		hostRoute.Add(1)
		_, _ = fmt.Fprint(w, `<html><body><p id="foo">foo</p></body></html>`)
	})

	client := stargotest.NewClient(t, mux)
	checker := stargotest.NewPageChecker(t, client)
	routes := []stargo.RouteInfo{
		{Method: http.MethodGet, Pattern: "/"},
		{Method: http.MethodGet, Pattern: "/about"},
		{Method: http.MethodGet, Pattern: "/rooms/{id}"},
		{Method: http.MethodGet, Pattern: "/foo/{$}"},
		{Method: http.MethodGet, Host: "example.com", Pattern: "/host-only"},
		{Method: http.MethodPost, Pattern: "/about"},
		{Pattern: "GET /{$}"},
	}
	report := checker.CollectRoutes(routes)
	if !report.OK() {
		t.Fatalf("report = %+v", report.Problems)
	}
	if len(report.Pages) != 3 {
		t.Fatalf("pages = %d, want 3", len(report.Pages))
	}
	if parameterized.Load() != 0 {
		t.Fatalf("parameterized handler received %d requests", parameterized.Load())
	}
	if hostRoute.Load() != 1 {
		t.Fatalf("exact end-of-path handler received %d requests, want 1", hostRoute.Load())
	}
}

func TestPageCheckerAppRoutes(t *testing.T) {
	t.Parallel()

	var parameterized atomic.Int64
	app := stargo.New(stargo.WithTracer(nil))
	t.Cleanup(func() { _ = app.Close() })
	app.HandleFunc("GET /{$}", func(c *stargo.Ctx) error {
		return c.HTML(`<html><body><a href="/about">about</a></body></html>`)
	})
	app.Handle(route.Get("/about"), func(c *stargo.Ctx) error {
		return c.HTML(`<html><body><p id="about">about</p></body></html>`)
	})
	app.Handle(route.Get("/rooms/{id}"), func(c *stargo.Ctx) error {
		parameterized.Add(1)
		return c.Text("room")
	})

	client := stargotest.NewClient(t, app)
	report := stargotest.NewPageChecker(t, client).CheckApp(app)
	if !report.OK() {
		t.Fatalf("report = %+v", report.Problems)
	}
	if len(report.Pages) != 2 {
		t.Fatalf("pages = %d, want 2", len(report.Pages))
	}
	if parameterized.Load() != 0 {
		t.Fatalf("parameterized handler received %d requests", parameterized.Load())
	}
}

func TestPageCheckerFailingModeReportsEveryProblem(t *testing.T) {
	t.Parallel()

	message := captureFailure(t, func(tb stargotest.TB) {
		client := stargotest.NewClient(tb, brokenMux())
		stargotest.NewPageChecker(tb, client).Check("/")
	})
	for _, want := range []string{"status", "link", "duplicate-id", "found"} {
		if !strings.Contains(message, want) {
			t.Fatalf("failure = %q, want %q", message, want)
		}
	}
}

func TestPageCheckerAllowedStatus(t *testing.T) {
	t.Parallel()

	mux := http.NewServeMux()
	mux.HandleFunc("GET /{$}", func(w http.ResponseWriter, _ *http.Request) {
		_, _ = fmt.Fprint(w, `<html><body><a href="/login">login</a></body></html>`)
	})
	mux.HandleFunc("GET /login", func(w http.ResponseWriter, _ *http.Request) {
		http.Error(w, "login", http.StatusUnauthorized)
	})

	client := stargotest.NewClient(t, mux)
	rejected := stargotest.NewPageChecker(t, client).Collect("/")
	if got := countProblems(rejected, stargotest.ProblemStatus); got != 1 {
		t.Fatalf("status problems = %d, want 1\n%s", got, rejected.Error())
	}

	allowed := stargotest.NewPageChecker(t, client, stargotest.AllowStatus(http.StatusUnauthorized)).Collect("/")
	if !allowed.OK() {
		t.Fatalf("allowed report = %+v", allowed.Problems)
	}
}

func TestPageCheckerFollowsRedirect(t *testing.T) {
	t.Parallel()

	mux := http.NewServeMux()
	mux.HandleFunc("GET /{$}", func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, "/home", http.StatusFound)
	})
	mux.HandleFunc("GET /home", func(w http.ResponseWriter, _ *http.Request) {
		_, _ = fmt.Fprint(w, `<html><body><p id="home">home</p></body></html>`)
	})

	client := stargotest.NewClient(t, mux)
	report := stargotest.NewPageChecker(t, client).Collect("/")
	if !report.OK() {
		t.Fatalf("report = %+v", report.Problems)
	}
	if len(report.Pages) != 1 || report.Pages[0].Status != http.StatusOK {
		t.Fatalf("pages = %+v, want one final 200", report.Pages)
	}
}

func TestPageCheckerQueryStrings(t *testing.T) {
	t.Parallel()

	var first, second, root atomic.Int64
	mux := http.NewServeMux()
	mux.HandleFunc("GET /{$}", func(w http.ResponseWriter, _ *http.Request) {
		root.Add(1)
		_, _ = fmt.Fprint(w, `<html><body>
<a href="#top">top</a>
<a href="/search?q=one">one</a>
<a href="/search?q=two">two</a>
<a href="/search?q=one#again">one again</a>
</body></html>`)
	})
	mux.HandleFunc("GET /search", func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Query().Get("q") {
		case "one":
			first.Add(1)
		case "two":
			second.Add(1)
		}
		_, _ = fmt.Fprint(w, `<html><body><p id="search">search</p></body></html>`)
	})

	client := stargotest.NewClient(t, mux)
	report := stargotest.NewPageChecker(t, client).Collect("/")
	if !report.OK() {
		t.Fatalf("report = %+v", report.Problems)
	}
	if root.Load() != 1 {
		t.Fatalf("root requests = %d, want 1", root.Load())
	}
	if first.Load() != 1 || second.Load() != 1 {
		t.Fatalf("query requests = %d, %d, want 1, 1", first.Load(), second.Load())
	}
	if len(report.Pages) != 3 {
		t.Fatalf("pages = %d, want 3", len(report.Pages))
	}
}

func TestPageCheckerConcurrentCollect(t *testing.T) {
	t.Parallel()

	mux := http.NewServeMux()
	mux.HandleFunc("GET /a", func(w http.ResponseWriter, _ *http.Request) {
		_, _ = fmt.Fprint(w, `<html><body><p id="a">a</p></body></html>`)
	})
	mux.HandleFunc("GET /b", func(w http.ResponseWriter, _ *http.Request) {
		_, _ = fmt.Fprint(w, `<html><body><p id="b">b</p></body></html>`)
	})

	client := stargotest.NewClient(t, mux)
	checker := stargotest.NewPageChecker(t, client)

	results := make(chan *stargotest.PageReport, 2)
	for _, start := range []string{"/a", "/b"} {
		go func() {
			results <- checker.Collect(start)
		}()
	}
	for range 2 {
		report := <-results
		if !report.OK() {
			t.Fatalf("report = %+v", report.Problems)
		}
		if len(report.Pages) != 1 {
			t.Fatalf("pages = %d, want 1", len(report.Pages))
		}
	}
}

func TestPageCheckerPageBound(t *testing.T) {
	t.Parallel()

	mux := http.NewServeMux()
	mux.HandleFunc("GET /{$}", func(w http.ResponseWriter, _ *http.Request) {
		_, _ = fmt.Fprint(w, `<html><body>
<a href="/a">a</a><a href="/b">b</a><a href="/c">c</a>
</body></html>`)
	})
	for _, path := range []string{"/a", "/b", "/c"} {
		mux.HandleFunc("GET "+path, func(w http.ResponseWriter, _ *http.Request) {
			_, _ = fmt.Fprint(w, `<html><body><p id="page">page</p></body></html>`)
		})
	}

	client := stargotest.NewClient(t, mux)
	report := stargotest.NewPageChecker(t, client, stargotest.WithMaxPages(2)).Collect("/")
	if got := countProblems(report, stargotest.ProblemLimit); got != 1 {
		t.Fatalf("limit problems = %d, want 1\n%s", got, report.Error())
	}
	if len(report.Pages) != 2 {
		t.Fatalf("pages = %d, want 2", len(report.Pages))
	}
}
