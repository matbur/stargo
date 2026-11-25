package debug_test

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/matbur/stargo"
	"github.com/matbur/stargo/debug"
	"github.com/matbur/stargo/trace"
)

func htmlHandler(body string) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.WriteHeader(http.StatusOK)
		_, _ = io.WriteString(w, body)
	})
}

func serve(inspector *debug.Inspector, handler http.Handler, request *http.Request) *httptest.ResponseRecorder {
	recorder := httptest.NewRecorder()
	inspector.Middleware(handler).ServeHTTP(recorder, request)
	return recorder
}

func TestDisabledByDefault(t *testing.T) {
	t.Setenv("STARGO_DEBUG", "")

	recorder := serve(debug.New(), htmlHandler("<html><body>hello</body></html>"), httptest.NewRequest(http.MethodGet, "/", nil))

	if strings.Contains(recorder.Body.String(), "stargo-debug") {
		t.Fatalf("disabled inspector injected the overlay: %s", recorder.Body.String())
	}
	if got := recorder.Body.String(); got != "<html><body>hello</body></html>" {
		t.Fatalf("body = %q", got)
	}
}

func TestEnvironmentEnables(t *testing.T) {
	for _, value := range []string{"1", "true", "TRUE", " true "} {
		t.Run(value, func(t *testing.T) {
			t.Setenv("STARGO_DEBUG", value)
			recorder := serve(debug.New(), htmlHandler("<html><body>hello</body></html>"), httptest.NewRequest(http.MethodGet, "/", nil))
			if !strings.Contains(recorder.Body.String(), `id="stargo-debug"`) {
				t.Fatal("environment did not enable the overlay")
			}
		})
	}
}

func TestExplicitOptionWins(t *testing.T) {
	t.Setenv("STARGO_DEBUG", "1")

	recorder := serve(debug.New(debug.Enabled(false)), htmlHandler("<html><body>hello</body></html>"), httptest.NewRequest(http.MethodGet, "/", nil))

	if strings.Contains(recorder.Body.String(), "stargo-debug") {
		t.Fatal("explicit disabled option did not win over the environment")
	}
}

func TestUnrecognizedEnvironmentValue(t *testing.T) {
	t.Setenv("STARGO_DEBUG", "yes")

	recorder := serve(debug.New(), htmlHandler("<html><body>hello</body></html>"), httptest.NewRequest(http.MethodGet, "/", nil))

	if strings.Contains(recorder.Body.String(), "stargo-debug") {
		t.Fatal("unrecognized environment value enabled the overlay")
	}
}

func TestInjectsBeforeBody(t *testing.T) {
	t.Setenv("STARGO_DEBUG", "1")

	handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Header().Set("X-Test", "kept")
		w.Header().Set("Content-Length", "29")
		_, _ = io.WriteString(w, "<html><body>hello</body></html>")
	})
	recorder := serve(debug.New(), handler, httptest.NewRequest(http.MethodGet, "/", nil))

	if recorder.Code != http.StatusOK {
		t.Fatalf("status = %d", recorder.Code)
	}
	if got := recorder.Header().Get("X-Test"); got != "kept" {
		t.Fatalf("X-Test = %q", got)
	}
	if got := recorder.Header().Get("Content-Length"); got != "" {
		t.Fatalf("Content-Length = %q, want removed", got)
	}
	body := recorder.Body.String()
	overlay := strings.Index(body, `id="stargo-debug"`)
	closeTag := strings.Index(body, "</body>")
	if overlay < 0 || closeTag < 0 || overlay > closeTag {
		t.Fatalf("overlay position: overlay=%d closeTag=%d body=%s", overlay, closeTag, body)
	}
}

func TestAppendsWithoutBodyClose(t *testing.T) {
	t.Setenv("STARGO_DEBUG", "1")

	recorder := serve(debug.New(), htmlHandler("<h1>fragment</h1>"), httptest.NewRequest(http.MethodGet, "/", nil))

	body := recorder.Body.String()
	if !strings.HasPrefix(body, "<h1>fragment</h1>") {
		t.Fatalf("body does not keep the original content: %s", body)
	}
	if !strings.Contains(body, `id="stargo-debug"`) {
		t.Fatal("overlay missing")
	}
}

func TestStreamPassesThrough(t *testing.T) {
	t.Setenv("STARGO_DEBUG", "1")

	handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		w.WriteHeader(http.StatusOK)
		_, _ = io.WriteString(w, "data: one\n\n")
		http.NewResponseController(w).Flush()
		_, _ = io.WriteString(w, "data: two\n\n")
	})
	recorder := serve(debug.New(), handler, httptest.NewRequest(http.MethodGet, "/live", nil))

	if got, want := recorder.Body.String(), "data: one\n\ndata: two\n\n"; got != want {
		t.Fatalf("body = %q, want %q", got, want)
	}
	if strings.Contains(recorder.Body.String(), "stargo-debug") {
		t.Fatal("stream was modified")
	}
	if !recorder.Flushed {
		t.Fatal("flush was not forwarded")
	}
}

func TestNonHTMLPassesThrough(t *testing.T) {
	t.Setenv("STARGO_DEBUG", "1")

	tests := []struct {
		name    string
		handler http.Handler
	}{
		{
			name: "json",
			handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.Header().Set("Content-Type", "application/json")
				_, _ = io.WriteString(w, `{"ok":true}`)
			}),
		},
		{
			name: "redirect",
			handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.Header().Set("Location", "/next")
				w.WriteHeader(http.StatusSeeOther)
			}),
		},
		{
			name: "partial html",
			handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.Header().Set("Content-Type", "text/html")
				w.WriteHeader(http.StatusPartialContent)
				_, _ = io.WriteString(w, "<html><body>part</body></html>")
			}),
		},
		{
			name: "encoded html",
			handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.Header().Set("Content-Type", "text/html")
				w.Header().Set("Content-Encoding", "gzip")
				_, _ = io.WriteString(w, "<html><body>zipped</body></html>")
			}),
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			plain := httptest.NewRecorder()
			test.handler.ServeHTTP(plain, httptest.NewRequest(http.MethodGet, "/", nil))

			recorder := serve(debug.New(), test.handler, httptest.NewRequest(http.MethodGet, "/", nil))
			if got, want := recorder.Body.String(), plain.Body.String(); got != want {
				t.Fatalf("body = %q, want %q", got, want)
			}
			if recorder.Code != plain.Code {
				t.Fatalf("status = %d, want %d", recorder.Code, plain.Code)
			}
		})
	}
}

func TestHeadIsNotInjected(t *testing.T) {
	t.Setenv("STARGO_DEBUG", "1")

	recorder := serve(debug.New(), htmlHandler("<html><body>hello</body></html>"), httptest.NewRequest(http.MethodHead, "/", nil))

	if strings.Contains(recorder.Body.String(), "stargo-debug") {
		t.Fatal("HEAD response got an overlay body")
	}
}

func TestOverlayContents(t *testing.T) {
	t.Setenv("STARGO_DEBUG", "1")

	tracer := trace.New(trace.Destination(io.Discard))
	defer tracer.Close()
	span := tracer.Start("GET /rooms/{id}", "request")
	request := httptest.NewRequest(http.MethodGet, "/rooms/42", nil)
	request.Pattern = "GET /rooms/{id}"
	request = request.WithContext(trace.ContextWithSpan(request.Context(), span))

	inspector := debug.New(
		debug.WithRoutes(func() []stargo.RouteInfo {
			return []stargo.RouteInfo{
				{Method: "GET", Pattern: "/"},
				{Method: "POST", Pattern: "/command"},
			}
		}),
		debug.WithRelay(func() []string { return []string{"counter", "room.7.*"} }),
	)
	recorder := serve(inspector, htmlHandler("<html><body>page</body></html>"), request)
	body := recorder.Body.String()

	for _, want := range []string{
		"GET", "/rooms/42", "GET /rooms/{id}", "200",
		span.TraceID().String(), span.ID().String(),
		"/command", "counter", "room.7.*",
		`data-ignore-morph`,
	} {
		if !strings.Contains(body, want) {
			t.Fatalf("overlay missing %q: %s", want, body)
		}
	}
}

func TestOverlayPlaceholders(t *testing.T) {
	t.Setenv("STARGO_DEBUG", "1")

	recorder := serve(debug.New(), htmlHandler("<html><body>page</body></html>"), httptest.NewRequest(http.MethodGet, "/missing", nil))
	body := recorder.Body.String()

	for _, want := range []string{"tracing off", "unmatched", "no registered routes", "no active subscriptions"} {
		if !strings.Contains(body, want) {
			t.Fatalf("overlay missing placeholder %q: %s", want, body)
		}
	}
}

func TestOverlayEscapesValues(t *testing.T) {
	t.Setenv("STARGO_DEBUG", "1")

	request := httptest.NewRequest(http.MethodGet, "/", nil)
	request.URL.Path = "/<script>alert(1)</script>"
	inspector := debug.New(debug.WithRelay(func() []string { return []string{"<b>bold</b>"} }))

	recorder := serve(inspector, htmlHandler("<html><body>page</body></html>"), request)
	body := recorder.Body.String()

	if strings.Contains(body, "<script>alert(1)</script>") {
		t.Fatalf("request path was not escaped: %s", body)
	}
	if strings.Contains(body, "<b>bold</b>") {
		t.Fatalf("relay pattern was not escaped: %s", body)
	}
	for _, want := range []string{"&lt;script&gt;alert(1)&lt;/script&gt;", "&lt;b&gt;bold&lt;/b&gt;"} {
		if !strings.Contains(body, want) {
			t.Fatalf("overlay missing escaped value %q: %s", want, body)
		}
	}
}

func TestOverlayIsSelfContained(t *testing.T) {
	t.Setenv("STARGO_DEBUG", "1")

	recorder := serve(debug.New(), htmlHandler("<html><body>page</body></html>"), httptest.NewRequest(http.MethodGet, "/", nil))
	body := recorder.Body.String()

	for _, forbidden := range []string{"http://", "https://", "<link", " src=", " href="} {
		if strings.Contains(body, forbidden) {
			t.Fatalf("overlay references external content via %q: %s", forbidden, body)
		}
	}
	if !strings.Contains(body, "<script>") || !strings.Contains(body, "pointerdown") {
		t.Fatalf("overlay is missing its inline drag script: %s", body)
	}
}
