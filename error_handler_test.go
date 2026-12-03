package stargo_test

import (
	"fmt"
	"net/http"
	"strings"
	"testing"

	"github.com/matbur/stargo"
	"github.com/matbur/stargo/route"
)

func TestCustomNotFoundHandler(t *testing.T) {
	t.Parallel()

	app := newApp(t)
	app.NotFound("/", func(c *stargo.Ctx) error {
		return c.HTMLStatus(http.StatusNotFound, "<h1>missing</h1>")
	})

	recorder := serve(app, http.MethodGet, "/nope")
	if recorder.Code != http.StatusNotFound {
		t.Fatalf("status = %d, want 404", recorder.Code)
	}
	if got := recorder.Body.String(); got != "<h1>missing</h1>" {
		t.Fatalf("body = %q", got)
	}
	if got := recorder.Header().Get("Content-Type"); got != "text/html; charset=utf-8" {
		t.Fatalf("Content-Type = %q", got)
	}
}

func TestScopedNotFoundHandler(t *testing.T) {
	t.Parallel()

	app := newApp(t)
	app.NotFound("/", func(c *stargo.Ctx) error {
		return c.TextStatus(http.StatusNotFound, "root")
	})
	app.NotFound("/api/", func(c *stargo.Ctx) error {
		return c.TextStatus(http.StatusNotFound, "api")
	})

	if got := serve(app, http.MethodGet, "/api/missing").Body.String(); got != "api" {
		t.Fatalf("api body = %q", got)
	}
	if got := serve(app, http.MethodGet, "/missing").Body.String(); got != "root" {
		t.Fatalf("root body = %q", got)
	}
}

func TestNotFoundHandlerGetsPathValue(t *testing.T) {
	t.Parallel()

	app := newApp(t)
	app.NotFound("/rooms/{id}", func(c *stargo.Ctx) error {
		return c.TextStatus(http.StatusNotFound, c.R.PathValue("id"))
	})

	recorder := serve(app, http.MethodGet, "/rooms/42")
	if recorder.Code != http.StatusNotFound || recorder.Body.String() != "42" {
		t.Fatalf("response = %d %q", recorder.Code, recorder.Body.String())
	}
}

func TestNotFoundFallsBackToBuiltIn(t *testing.T) {
	t.Parallel()

	app := newApp(t)
	app.NotFound("/api/", func(c *stargo.Ctx) error {
		return c.TextStatus(http.StatusNotFound, "api")
	})

	recorder := serve(app, http.MethodGet, "/other")
	if recorder.Code != http.StatusNotFound {
		t.Fatalf("status = %d, want 404", recorder.Code)
	}
	if strings.Contains(recorder.Body.String(), "api") {
		t.Fatalf("custom handler answered a non-matching path: %q", recorder.Body.String())
	}
}

func TestNotFoundHandlerWithoutBodyUsesDefaultStatus(t *testing.T) {
	t.Parallel()

	app := newApp(t)
	app.NotFound("/", func(c *stargo.Ctx) error { return nil })

	recorder := serve(app, http.MethodGet, "/nope")
	if recorder.Code != http.StatusNotFound {
		t.Fatalf("status = %d, want 404", recorder.Code)
	}
	if recorder.Body.Len() != 0 {
		t.Fatalf("body = %q, want empty", recorder.Body.String())
	}
}

func TestCustomMethodNotAllowedHandler(t *testing.T) {
	t.Parallel()

	app := newApp(t)
	app.Handle(route.Get("/rooms/{id}"), func(c *stargo.Ctx) error {
		return c.NoContent()
	})
	app.MethodNotAllowed("/rooms/{id}", func(c *stargo.Ctx, allowed []string) error {
		return c.TextStatus(http.StatusMethodNotAllowed, c.R.PathValue("id")+" "+fmt.Sprint(allowed))
	})

	recorder := serve(app, http.MethodPost, "/rooms/42")
	if recorder.Code != http.StatusMethodNotAllowed {
		t.Fatalf("status = %d, want 405", recorder.Code)
	}
	if got := recorder.Body.String(); got != "42 [GET HEAD]" {
		t.Fatalf("body = %q", got)
	}
	if got := recorder.Header().Get("Allow"); !strings.Contains(got, "GET") {
		t.Fatalf("Allow = %q", got)
	}
}

func TestMethodNotAllowedFallsBackToBuiltIn(t *testing.T) {
	t.Parallel()

	app := newApp(t)
	app.Handle(route.Get("/x"), func(c *stargo.Ctx) error { return c.NoContent() })
	app.MethodNotAllowed("/api/", func(c *stargo.Ctx, allowed []string) error {
		return c.TextStatus(http.StatusMethodNotAllowed, "api")
	})

	recorder := serve(app, http.MethodPost, "/x")
	if recorder.Code != http.StatusMethodNotAllowed {
		t.Fatalf("status = %d, want 405", recorder.Code)
	}
	if got := recorder.Header().Get("Allow"); !strings.Contains(got, "GET") {
		t.Fatalf("Allow = %q", got)
	}
	if recorder.Body.String() == "api" {
		t.Fatal("custom handler answered a non-matching path")
	}
}

func TestCustomErrorHandlerAppliesScopedMiddleware(t *testing.T) {
	t.Parallel()

	app := newApp(t)
	app.UseAt("/api", func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("X-Scope", "api")
			next.ServeHTTP(w, r)
		})
	})
	app.NotFound("/", func(c *stargo.Ctx) error {
		return c.TextStatus(http.StatusNotFound, "missing")
	})

	recorder := serve(app, http.MethodGet, "/api/missing")
	if got := recorder.Header().Get("X-Scope"); got != "api" {
		t.Fatalf("X-Scope = %q", got)
	}
	if recorder.Code != http.StatusNotFound {
		t.Fatalf("status = %d", recorder.Code)
	}
}

func TestCustomErrorHandlerSpan(t *testing.T) {
	t.Parallel()

	app, buffer := newTracingApp(t)
	app.NotFound("/", func(c *stargo.Ctx) error {
		return c.TextStatus(http.StatusNotFound, "missing")
	})

	serve(app, http.MethodGet, "/nope")
	if err := app.Close(); err != nil {
		t.Fatalf("Close() error = %v", err)
	}

	records := readSpans(t, buffer)
	if len(records) != 1 {
		t.Fatalf("got %d spans, want 1", len(records))
	}
	if records[0].Name != "unmatched" {
		t.Fatalf("span name = %q", records[0].Name)
	}
	if got := fmt.Sprint(records[0].Attributes["http.status"]); got != "404" {
		t.Fatalf("http.status = %s", got)
	}
}
