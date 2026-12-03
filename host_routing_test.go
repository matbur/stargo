package stargo_test

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"reflect"
	"testing"

	"github.com/matbur/stargo"
	"github.com/matbur/stargo/route"
)

func serveHost(app *stargo.App, method, host, target string) *httptest.ResponseRecorder {
	recorder := httptest.NewRecorder()
	request := httptest.NewRequest(method, target, nil)
	request.Host = host
	app.ServeHTTP(recorder, request)
	return recorder
}

func TestHostRouteDispatchAndValues(t *testing.T) {
	t.Parallel()

	app := newApp(t)
	app.Handle(route.Get("//{tenant}.example.com/rooms/{id}"), func(c *stargo.Ctx) error {
		return c.Text(c.R.PathValue("tenant") + "/" + c.R.PathValue("id"))
	})

	recorder := serveHost(app, http.MethodGet, "ACME.Example.COM:8080", "/rooms/42")
	if recorder.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", recorder.Code)
	}
	if got := recorder.Body.String(); got != "acme/42" {
		t.Fatalf("body = %q, want acme/42", got)
	}
}

func TestHostRoutePrecedence(t *testing.T) {
	t.Parallel()

	app := newApp(t)
	app.Handle(route.Get("//api.example.com/x"), func(c *stargo.Ctx) error {
		return c.Text("exact")
	})
	app.Handle(route.Get("//{tenant}.example.com/x"), func(c *stargo.Ctx) error {
		return c.Text("wildcard:" + c.R.PathValue("tenant"))
	})
	app.Handle(route.Get("//{sub...}.example.com/x"), func(c *stargo.Ctx) error {
		return c.Text("catchall:" + c.R.PathValue("sub"))
	})

	tests := []struct {
		host string
		want string
	}{
		{"api.example.com", "exact"},
		{"acme.example.com", "wildcard:acme"},
		{"a.b.example.com", "catchall:a.b"},
	}

	for _, test := range tests {
		recorder := serveHost(app, http.MethodGet, test.host, "/x")
		if got := recorder.Body.String(); got != test.want {
			t.Errorf("host %q body = %q, want %q", test.host, got, test.want)
		}
	}
}

func TestHostRouteFallsBackToHostless(t *testing.T) {
	t.Parallel()

	app := newApp(t)
	app.Handle(route.Get("//api.example.com/health"), func(c *stargo.Ctx) error {
		return c.Text("host health")
	})
	app.Handle(route.Get("/health"), func(c *stargo.Ctx) error {
		return c.Text("hostless health")
	})
	app.Handle(route.Get("/about"), func(c *stargo.Ctx) error {
		return c.Text("hostless about")
	})

	tests := []struct {
		host string
		path string
		want string
	}{
		{"api.example.com", "/health", "host health"},
		{"api.example.com", "/about", "hostless about"},
		{"www.example.com", "/health", "hostless health"},
	}

	for _, test := range tests {
		recorder := serveHost(app, http.MethodGet, test.host, test.path)
		if got := recorder.Body.String(); got != test.want {
			t.Errorf("host %q path %q body = %q, want %q", test.host, test.path, got, test.want)
		}
	}
}

func TestHostRouteWinsOverHostless(t *testing.T) {
	t.Parallel()

	app := newApp(t)
	app.Handle(route.Get("//api.example.com/status"), func(c *stargo.Ctx) error {
		return c.Text("host")
	})
	app.Handle(route.Get("/status"), func(c *stargo.Ctx) error {
		return c.Text("hostless")
	})

	if got := serveHost(app, http.MethodGet, "api.example.com", "/status").Body.String(); got != "host" {
		t.Fatalf("matching host body = %q, want host", got)
	}
	if got := serveHost(app, http.MethodGet, "www.example.com", "/status").Body.String(); got != "hostless" {
		t.Fatalf("other host body = %q, want hostless", got)
	}
}

func TestHostRouteHrefRoundTrip(t *testing.T) {
	t.Parallel()

	room := route.Get("//{tenant}.example.com/rooms/{id}")
	app := newApp(t)
	app.Handle(room, func(c *stargo.Ctx) error {
		return c.Text(c.R.PathValue("tenant") + "/" + c.R.PathValue("id"))
	})

	href := room.HrefNamed("tenant", "acme", "id", "42")
	parsed, err := url.Parse(href)
	if err != nil {
		t.Fatalf("parse href = %v", err)
	}
	if parsed.Host != "acme.example.com" || parsed.Path != "/rooms/42" {
		t.Fatalf("parsed href host = %q path = %q", parsed.Host, parsed.Path)
	}

	recorder := serveHost(app, http.MethodGet, parsed.Host, parsed.Path)
	if got := recorder.Body.String(); got != "acme/42" {
		t.Fatalf("body = %q, want acme/42", got)
	}
}

func TestHostRouteInventory(t *testing.T) {
	t.Parallel()

	app := newApp(t)
	app.Handle(route.Get("//{tenant}.example.com/rooms/{id}"), func(c *stargo.Ctx) error {
		return c.NoContent()
	})

	want := []stargo.RouteInfo{
		{Method: "GET", Host: "{tenant}.example.com", Pattern: "/rooms/{id}"},
	}
	if got := app.Routes(); !reflect.DeepEqual(got, want) {
		t.Fatalf("Routes() = %#v, want %#v", got, want)
	}
}
