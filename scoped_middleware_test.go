package stargo_test

import (
	"fmt"
	"net/http"
	"sync"
	"testing"

	"github.com/matbur/stargo"
	"github.com/matbur/stargo/route"
)

func TestScopedMiddlewareOrder(t *testing.T) {
	t.Parallel()

	app := newApp(t)
	var order []string
	var mu sync.Mutex
	record := func(value string) stargo.Middleware {
		return func(next http.Handler) http.Handler {
			return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				mu.Lock()
				order = append(order, value)
				mu.Unlock()
				next.ServeHTTP(w, r)
			})
		}
	}

	app.Use(record("global"))
	app.UseAt("/api", record("api"))
	app.UseAt("/api/admin", record("admin"))
	app.UseAt("/api", record("api-second"))
	app.Handle(route.Get("/api/admin/users"), func(c *stargo.Ctx) error {
		mu.Lock()
		order = append(order, "handler")
		mu.Unlock()
		return c.NoContent()
	})

	serve(app, http.MethodGet, "/api/admin/users")

	want := []string{"global", "api", "api-second", "admin", "handler"}
	if fmt.Sprint(order) != fmt.Sprint(want) {
		t.Fatalf("order = %v, want %v", order, want)
	}
}

func TestScopedMiddlewarePrefixBoundary(t *testing.T) {
	t.Parallel()

	app := newApp(t)
	applied := false
	app.UseAt("/api", func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			applied = true
			next.ServeHTTP(w, r)
		})
	})
	app.Handle(route.Get("/apix"), func(c *stargo.Ctx) error {
		return c.Text("ok")
	})

	recorder := serve(app, http.MethodGet, "/apix")
	if recorder.Code != http.StatusOK || recorder.Body.String() != "ok" {
		t.Fatalf("response = %d %q", recorder.Code, recorder.Body.String())
	}
	if applied {
		t.Fatal("/api middleware ran for /apix")
	}
}

func TestRouteMiddlewareOrder(t *testing.T) {
	t.Parallel()

	app := newApp(t)
	var order []string
	var mu sync.Mutex
	record := func(value string) stargo.Middleware {
		return func(next http.Handler) http.Handler {
			return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				mu.Lock()
				order = append(order, value)
				mu.Unlock()
				next.ServeHTTP(w, r)
			})
		}
	}

	app.UseAt("/secure", record("scope"))
	app.Handle(route.Get("/secure/page"), func(c *stargo.Ctx) error {
		mu.Lock()
		order = append(order, "handler")
		mu.Unlock()
		return c.NoContent()
	}, record("route"), record("route-second"))

	serve(app, http.MethodGet, "/secure/page")

	want := []string{"scope", "route", "route-second", "handler"}
	if fmt.Sprint(order) != fmt.Sprint(want) {
		t.Fatalf("order = %v, want %v", order, want)
	}
}

func TestRouteMiddlewareRejectsBeforeHandler(t *testing.T) {
	t.Parallel()

	app := newApp(t)
	handled := false
	reject := func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(http.StatusForbidden)
			_, _ = w.Write([]byte("blocked"))
		})
	}
	app.Handle(route.Get("/blocked"), func(c *stargo.Ctx) error {
		handled = true
		return c.NoContent()
	}, reject)

	recorder := serve(app, http.MethodGet, "/blocked")
	if recorder.Code != http.StatusForbidden || recorder.Body.String() != "blocked" {
		t.Fatalf("response = %d %q", recorder.Code, recorder.Body.String())
	}
	if handled {
		t.Fatal("handler ran after route middleware rejected")
	}
}

func TestRouteMiddlewareOnRawAndMountedHandlers(t *testing.T) {
	t.Parallel()

	app := newApp(t)
	var order []string
	var mu sync.Mutex
	record := func(value string) stargo.Middleware {
		return func(next http.Handler) http.Handler {
			return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				mu.Lock()
				order = append(order, value)
				mu.Unlock()
				next.ServeHTTP(w, r)
			})
		}
	}

	app.HandleFunc("/raw", func(c *stargo.Ctx) error {
		mu.Lock()
		order = append(order, "raw-handler")
		mu.Unlock()
		return c.NoContent()
	}, record("raw-middleware"))
	app.HandleHTTP("/mounted/", http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		order = append(order, "mounted-handler")
		mu.Unlock()
	}), record("mounted-middleware"))

	serve(app, http.MethodGet, "/raw")
	serve(app, http.MethodGet, "/mounted/x")

	want := []string{"raw-middleware", "raw-handler", "mounted-middleware", "mounted-handler"}
	if fmt.Sprint(order) != fmt.Sprint(want) {
		t.Fatalf("order = %v, want %v", order, want)
	}
}

func TestUseAtValidatesPattern(t *testing.T) {
	t.Parallel()

	pass := func(next http.Handler) http.Handler { return next }
	tests := map[string]string{
		"empty":       "",
		"no slash":    "api",
		"query":       "/api?x=1",
		"method path": "GET /api",
	}
	for name, pattern := range tests {
		t.Run(name, func(t *testing.T) {
			defer func() {
				if recover() == nil {
					t.Fatalf("UseAt(%q) did not panic", pattern)
				}
			}()
			newApp(t).UseAt(pattern, pass)
		})
	}
}
