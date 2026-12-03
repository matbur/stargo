package security_test

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/matbur/stargo/security"
)

func serveWith(t *testing.T, middleware func(http.Handler) http.Handler, handler http.Handler) *httptest.ResponseRecorder {
	t.Helper()

	recorder := httptest.NewRecorder()
	middleware(handler).ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, "/", nil))
	return recorder
}

func TestHeadersDefaults(t *testing.T) {
	t.Parallel()

	recorder := serveWith(t, security.Headers(), http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte("ok"))
	}))

	if got := recorder.Header().Get("X-Content-Type-Options"); got != "nosniff" {
		t.Fatalf("X-Content-Type-Options = %q", got)
	}
	if got := recorder.Header().Get("X-Frame-Options"); got != "DENY" {
		t.Fatalf("X-Frame-Options = %q", got)
	}
	if got := recorder.Header().Get("Referrer-Policy"); got != "strict-origin-when-cross-origin" {
		t.Fatalf("Referrer-Policy = %q", got)
	}
	if got := recorder.Header().Get("Strict-Transport-Security"); got != "" {
		t.Fatalf("Strict-Transport-Security = %q, want empty", got)
	}
}

func TestHeadersConfigured(t *testing.T) {
	t.Parallel()

	middleware := security.Headers(
		security.WithFrameOptions("SAMEORIGIN"),
		security.WithReferrerPolicy("no-referrer"),
		security.WithHSTS(365*24*time.Hour),
	)
	recorder := serveWith(t, middleware, http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusNoContent)
	}))

	if got := recorder.Header().Get("X-Frame-Options"); got != "SAMEORIGIN" {
		t.Fatalf("X-Frame-Options = %q", got)
	}
	if got := recorder.Header().Get("Referrer-Policy"); got != "no-referrer" {
		t.Fatalf("Referrer-Policy = %q", got)
	}
	want := "max-age=31536000; includeSubDomains"
	if got := recorder.Header().Get("Strict-Transport-Security"); got != want {
		t.Fatalf("Strict-Transport-Security = %q, want %q", got, want)
	}
}

func TestHeadersOptionalDisabled(t *testing.T) {
	t.Parallel()

	middleware := security.Headers(
		security.WithFrameOptions(""),
		security.WithReferrerPolicy(""),
	)
	recorder := serveWith(t, middleware, http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusNoContent)
	}))

	if got := recorder.Header().Get("X-Frame-Options"); got != "" {
		t.Fatalf("X-Frame-Options = %q, want empty", got)
	}
	if got := recorder.Header().Get("Referrer-Policy"); got != "" {
		t.Fatalf("Referrer-Policy = %q, want empty", got)
	}
	if got := recorder.Header().Get("X-Content-Type-Options"); got != "nosniff" {
		t.Fatalf("X-Content-Type-Options = %q", got)
	}
}

func TestHeadersHandlerOverride(t *testing.T) {
	t.Parallel()

	recorder := serveWith(t, security.Headers(), http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("X-Frame-Options", "SAMEORIGIN")
		w.WriteHeader(http.StatusNoContent)
	}))

	if got := recorder.Header().Get("X-Frame-Options"); got != "SAMEORIGIN" {
		t.Fatalf("X-Frame-Options = %q", got)
	}
}

func TestHeadersPanicsOnInvalidOptions(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		opts []security.HeaderOption
	}{
		{name: "unknown frame", opts: []security.HeaderOption{security.WithFrameOptions("deny")}},
		{name: "negative HSTS", opts: []security.HeaderOption{security.WithHSTS(-time.Second)}},
		{name: "frame control", opts: []security.HeaderOption{security.WithFrameOptions("DENY\r\nX: y")}},
		{name: "referrer control", opts: []security.HeaderOption{security.WithReferrerPolicy("no-referrer\nX: y")}},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			defer func() {
				if recover() == nil {
					t.Fatal("Headers did not panic")
				}
			}()
			security.Headers(test.opts...)
		})
	}
}
