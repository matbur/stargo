package security_test

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/matbur/stargo/security"
)

type sameOriginResult struct {
	status int
	called bool
	body   string
}

func runSameOrigin(t *testing.T, middleware func(http.Handler) http.Handler, method, target string, headers map[string]string) sameOriginResult {
	t.Helper()

	called := false
	handler := middleware(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		called = true
		w.WriteHeader(http.StatusNoContent)
	}))

	request := httptest.NewRequest(method, target, nil)
	for name, value := range headers {
		request.Header.Set(name, value)
	}
	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, request)
	return sameOriginResult{status: recorder.Code, called: called, body: recorder.Body.String()}
}

func TestSameOriginSafeMethods(t *testing.T) {
	t.Parallel()

	for _, method := range []string{http.MethodGet, http.MethodHead, http.MethodOptions, http.MethodTrace} {
		method := method
		t.Run(method, func(t *testing.T) {
			t.Parallel()

			result := runSameOrigin(t, security.SameOrigin(), method, "http://example.com/x", map[string]string{
				"Sec-Fetch-Site": "cross-site",
			})
			if !result.called || result.status != http.StatusNoContent {
				t.Fatalf("%s result = %+v", method, result)
			}
		})
	}
}

func TestSameOriginFetchSite(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name    string
		value   string
		options []security.SameOriginOption
		want    int
	}{
		{name: "same-origin", value: "same-origin", want: http.StatusNoContent},
		{name: "none", value: "none", want: http.StatusNoContent},
		{name: "cross-site", value: "cross-site", want: http.StatusForbidden},
		{name: "same-site default", value: "same-site", want: http.StatusForbidden},
		{name: "same-site allowed", value: "same-site", options: []security.SameOriginOption{security.WithAllowSameSite()}, want: http.StatusNoContent},
		{name: "empty", value: "", want: http.StatusForbidden},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			result := runSameOrigin(t, security.SameOrigin(test.options...), http.MethodPost, "http://example.com/x", map[string]string{
				"Sec-Fetch-Site": test.value,
			})
			if result.status != test.want {
				t.Fatalf("status = %d, want %d", result.status, test.want)
			}
		})
	}
}

func TestSameOriginBlockedResponse(t *testing.T) {
	t.Parallel()

	result := runSameOrigin(t, security.SameOrigin(), http.MethodPost, "http://example.com/x", map[string]string{
		"Sec-Fetch-Site": "cross-site",
	})
	if result.called {
		t.Fatal("blocked request reached the handler")
	}
	if result.status != http.StatusForbidden {
		t.Fatalf("status = %d", result.status)
	}
	if !strings.Contains(result.body, "Cross-origin request blocked") {
		t.Fatalf("body = %q", result.body)
	}
}

func TestSameOriginOriginHeader(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name   string
		host   string
		origin string
		want   int
	}{
		{name: "matching", host: "example.com", origin: "https://example.com", want: http.StatusNoContent},
		{name: "default port", host: "example.com", origin: "https://example.com:443", want: http.StatusNoContent},
		{name: "explicit port", host: "example.com:8443", origin: "https://example.com:8443", want: http.StatusNoContent},
		{name: "case", host: "EXAMPLE.COM", origin: "https://example.com", want: http.StatusNoContent},
		{name: "mismatch", host: "example.com", origin: "https://evil.example.com", want: http.StatusForbidden},
		{name: "port mismatch", host: "example.com:8443", origin: "https://example.com", want: http.StatusForbidden},
		{name: "null", host: "example.com", origin: "null", want: http.StatusForbidden},
		{name: "malformed", host: "example.com", origin: "example.com", want: http.StatusForbidden},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			request := httptest.NewRequest(http.MethodPost, "http://example.com/x", nil)
			request.Host = test.host
			request.Header.Set("Origin", test.origin)
			called := false
			handler := security.SameOrigin()(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				called = true
				w.WriteHeader(http.StatusNoContent)
			}))
			recorder := httptest.NewRecorder()
			handler.ServeHTTP(recorder, request)
			if recorder.Code != test.want {
				t.Fatalf("status = %d, want %d", recorder.Code, test.want)
			}
			if test.want == http.StatusNoContent && !called {
				t.Fatal("allowed request did not reach the handler")
			}
		})
	}
}

func TestSameOriginWithoutBrowserHeaders(t *testing.T) {
	t.Parallel()

	result := runSameOrigin(t, security.SameOrigin(), http.MethodPost, "http://example.com/x", nil)
	if !result.called || result.status != http.StatusNoContent {
		t.Fatalf("result = %+v", result)
	}
}

func TestSameOriginTrustedOrigins(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name    string
		headers map[string]string
		want    int
	}{
		{name: "exact", headers: map[string]string{"Origin": "https://pay.example.com", "Sec-Fetch-Site": "cross-site"}, want: http.StatusNoContent},
		{name: "default port", headers: map[string]string{"Origin": "https://PAY.example.com:443", "Sec-Fetch-Site": "cross-site"}, want: http.StatusNoContent},
		{name: "no fetch site", headers: map[string]string{"Origin": "https://pay.example.com"}, want: http.StatusNoContent},
		{name: "other scheme", headers: map[string]string{"Origin": "http://pay.example.com", "Sec-Fetch-Site": "cross-site"}, want: http.StatusForbidden},
		{name: "other host", headers: map[string]string{"Origin": "https://evil.example.com", "Sec-Fetch-Site": "cross-site"}, want: http.StatusForbidden},
		{name: "null", headers: map[string]string{"Origin": "null", "Sec-Fetch-Site": "cross-site"}, want: http.StatusForbidden},
		{name: "no origin", headers: map[string]string{"Sec-Fetch-Site": "cross-site"}, want: http.StatusForbidden},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			result := runSameOrigin(
				t,
				security.SameOrigin(security.WithTrustedOrigins("https://pay.example.com")),
				http.MethodPost,
				"http://example.com/x",
				test.headers,
			)
			if result.status != test.want {
				t.Fatalf("status = %d, want %d", result.status, test.want)
			}
		})
	}
}

func TestSameOriginInvalidTrustedOrigin(t *testing.T) {
	t.Parallel()

	for _, value := range []string{
		"pay.example.com",
		"https://pay.example.com/return",
		"https://pay.example.com?x=1",
		"https://pay.example.com#x",
		"https://user@pay.example.com",
		"ftp://pay.example.com",
		"null",
		"",
	} {
		value := value
		t.Run(value, func(t *testing.T) {
			t.Parallel()

			defer func() {
				if recover() == nil {
					t.Fatal("SameOrigin did not panic")
				}
			}()
			security.SameOrigin(security.WithTrustedOrigins(value))
		})
	}
}

func TestSameOriginExemptPaths(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		path string
		want int
	}{
		{name: "exact", path: "/hooks", want: http.StatusNoContent},
		{name: "descendant", path: "/hooks/github", want: http.StatusNoContent},
		{name: "prefix boundary", path: "/hooksx", want: http.StatusForbidden},
		{name: "other path", path: "/x", want: http.StatusForbidden},
		{name: "raw encoded slash", path: "/hooks%2Fx", want: http.StatusForbidden},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			result := runSameOrigin(
				t,
				security.SameOrigin(security.WithExemptPaths("/hooks/")),
				http.MethodPost,
				"http://example.com"+test.path,
				map[string]string{"Sec-Fetch-Site": "cross-site"},
			)
			if result.status != test.want {
				t.Fatalf("status = %d, want %d", result.status, test.want)
			}
		})
	}
}

func TestSameOriginInvalidExemptPath(t *testing.T) {
	t.Parallel()

	defer func() {
		if recover() == nil {
			t.Fatal("SameOrigin did not panic")
		}
	}()
	security.SameOrigin(security.WithExemptPaths("hooks"))
}
