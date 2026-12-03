package stargo_test

import (
	"net/http"
	"testing"

	"github.com/matbur/stargo"
	"github.com/matbur/stargo/route"
)

func TestRedirectNormalizesLocation(t *testing.T) {
	t.Parallel()

	app := newApp(t)
	app.Handle(route.Get("/"), func(c *stargo.Ctx) error {
		return c.Redirect(http.StatusSeeOther, "/a b?tab=my rooms")
	})

	recorder := serve(app, http.MethodGet, "/")
	if recorder.Code != http.StatusSeeOther {
		t.Fatalf("status = %d, want %d", recorder.Code, http.StatusSeeOther)
	}
	if got := recorder.Header().Get("Location"); got != "/a%20b?tab=my%20rooms" {
		t.Fatalf("Location = %q, want %q", got, "/a%20b?tab=my%20rooms")
	}
}

func TestRedirectRejectsUnsafeTarget(t *testing.T) {
	t.Parallel()

	targets := []string{
		"",
		"login",
		"javascript:alert(1)",
		"ftp://example.com/file",
		"http://",
		"/safe\r\nX-Injected: yes",
		`/safe\evil`,
	}
	for _, target := range targets {
		target := target
		t.Run(target, func(t *testing.T) {
			t.Parallel()

			app := newApp(t)
			app.Handle(route.Get("/"), func(c *stargo.Ctx) error {
				return c.Redirect(http.StatusSeeOther, target)
			})

			recorder := serve(app, http.MethodGet, "/")
			if recorder.Code != http.StatusInternalServerError {
				t.Fatalf("status = %d, want %d", recorder.Code, http.StatusInternalServerError)
			}
			if got := recorder.Header().Get("Location"); got != "" {
				t.Fatalf("Location = %q, want empty", got)
			}
		})
	}
}
