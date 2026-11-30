package stargo_test

import (
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/matbur/stargo"
)

func policyApp(t *testing.T, policy stargo.RequestPolicy) *stargo.App {
	t.Helper()
	app := stargo.New(stargo.WithTracer(nil), stargo.WithRequestPolicy(policy))
	t.Cleanup(func() { _ = app.Close() })
	return app
}

func doRequest(app *stargo.App, request *http.Request) *httptest.ResponseRecorder {
	recorder := httptest.NewRecorder()
	app.ServeHTTP(recorder, request)
	return recorder
}

func TestBodyReadsWholeBody(t *testing.T) {
	t.Parallel()

	app := policyApp(t, stargo.DefaultRequestPolicy())
	app.HandleFunc("POST /body", func(c *stargo.Ctx) error {
		raw, err := c.Body(0)
		if err != nil {
			return err
		}
		return c.Text(string(raw))
	})

	request := httptest.NewRequest(http.MethodPost, "/body", strings.NewReader("hello"))
	response := doRequest(app, request)
	if response.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", response.Code)
	}
	if response.Body.String() != "hello" {
		t.Fatalf("body = %q, want hello", response.Body.String())
	}
}

func TestBodyTooLarge(t *testing.T) {
	t.Parallel()

	app := policyApp(t, stargo.RequestPolicy{MaxBodyBytes: 4})
	app.HandleFunc("POST /body", func(c *stargo.Ctx) error {
		_, err := c.Body(0)
		return err
	})

	request := httptest.NewRequest(http.MethodPost, "/body", strings.NewReader("hello"))
	response := doRequest(app, request)
	if response.Code != http.StatusRequestEntityTooLarge {
		t.Fatalf("status = %d, want 413", response.Code)
	}
}

func TestBodyExplicitLimit(t *testing.T) {
	t.Parallel()

	app := policyApp(t, stargo.DefaultRequestPolicy())
	app.HandleFunc("POST /body", func(c *stargo.Ctx) error {
		_, err := c.Body(3)
		return err
	})

	request := httptest.NewRequest(http.MethodPost, "/body", strings.NewReader("hello"))
	response := doRequest(app, request)
	if response.Code != http.StatusRequestEntityTooLarge {
		t.Fatalf("status = %d, want 413", response.Code)
	}

	within := httptest.NewRequest(http.MethodPost, "/body", strings.NewReader("abc"))
	if response := doRequest(app, within); response.Code != http.StatusNoContent {
		t.Fatalf("status = %d, want 204", response.Code)
	}
}

func TestBodyKnownLengthTooLarge(t *testing.T) {
	t.Parallel()

	app := policyApp(t, stargo.RequestPolicy{MaxBodyBytes: 4})
	app.HandleFunc("POST /body", func(c *stargo.Ctx) error {
		_, err := c.Body(0)
		return err
	})

	request := httptest.NewRequest(http.MethodPost, "/body", nil)
	request.ContentLength = 100
	request.Body = io.NopCloser(strings.NewReader(""))
	response := doRequest(app, request)
	if response.Code != http.StatusRequestEntityTooLarge {
		t.Fatalf("status = %d, want 413", response.Code)
	}
}

func TestBodySecondRead(t *testing.T) {
	t.Parallel()

	app := policyApp(t, stargo.DefaultRequestPolicy())
	app.HandleFunc("POST /body", func(c *stargo.Ctx) error {
		if _, err := c.Body(0); err != nil {
			return err
		}
		_, err := c.Body(0)
		if !errors.Is(err, stargo.ErrBodyConsumed) {
			return err
		}
		return c.NoContent()
	})

	request := httptest.NewRequest(http.MethodPost, "/body", strings.NewReader("hello"))
	if response := doRequest(app, request); response.Code != http.StatusNoContent {
		t.Fatalf("status = %d, want 204", response.Code)
	}
}

func TestBodyEmpty(t *testing.T) {
	t.Parallel()

	app := policyApp(t, stargo.DefaultRequestPolicy())
	app.HandleFunc("POST /body", func(c *stargo.Ctx) error {
		raw, err := c.Body(0)
		if err != nil {
			return err
		}
		if len(raw) != 0 {
			return stargo.NewHTTPError(http.StatusInternalServerError, "expected an empty body")
		}
		return c.NoContent()
	})

	request := httptest.NewRequest(http.MethodPost, "/body", nil)
	if response := doRequest(app, request); response.Code != http.StatusNoContent {
		t.Fatalf("status = %d, want 204", response.Code)
	}
}

func TestDirectBodyReadHonorsPolicy(t *testing.T) {
	t.Parallel()

	app := policyApp(t, stargo.RequestPolicy{MaxBodyBytes: 4})
	app.HandleFunc("POST /body", func(c *stargo.Ctx) error {
		raw, err := io.ReadAll(c.R.Body)
		if err != nil {
			return err
		}
		return c.Text(string(raw))
	})

	request := httptest.NewRequest(http.MethodPost, "/body", strings.NewReader("hello"))
	response := doRequest(app, request)
	if response.Code != http.StatusRequestEntityTooLarge {
		t.Fatalf("status = %d, want 413", response.Code)
	}
}

func TestBodyTimeout(t *testing.T) {
	t.Parallel()

	app := policyApp(t, stargo.RequestPolicy{
		MaxBodyBytes: 1024,
		BodyTimeout:  20 * time.Millisecond,
	})
	app.HandleFunc("POST /body", func(c *stargo.Ctx) error {
		_, err := c.Body(0)
		return err
	})

	reader, writer := io.Pipe()
	defer writer.Close()
	request := httptest.NewRequest(http.MethodPost, "/body", reader)

	start := time.Now()
	response := doRequest(app, request)
	if response.Code != http.StatusRequestTimeout {
		t.Fatalf("status = %d, want 408", response.Code)
	}
	if elapsed := time.Since(start); elapsed > time.Second {
		t.Fatalf("request waited %v, want the body timeout", elapsed)
	}
}

func TestBodyJSON(t *testing.T) {
	t.Parallel()

	type payload struct {
		Name string `json:"name"`
	}

	app := policyApp(t, stargo.DefaultRequestPolicy())
	app.HandleFunc("POST /json", func(c *stargo.Ctx) error {
		var value payload
		if err := c.BodyJSON(&value, 0); err != nil {
			return err
		}
		return c.Text(value.Name)
	})

	for _, contentType := range []string{"application/json", "application/vnd.api+json; charset=utf-8"} {
		request := httptest.NewRequest(http.MethodPost, "/json", strings.NewReader(`{"name":"Ada"}`))
		request.Header.Set("Content-Type", contentType)
		response := doRequest(app, request)
		if response.Code != http.StatusOK {
			t.Fatalf("%s status = %d, want 200", contentType, response.Code)
		}
		if response.Body.String() != "Ada" {
			t.Fatalf("%s body = %q, want Ada", contentType, response.Body.String())
		}
	}
}

func TestBodyJSONErrors(t *testing.T) {
	t.Parallel()

	app := policyApp(t, stargo.RequestPolicy{MaxBodyBytes: 8})
	app.HandleFunc("POST /json", func(c *stargo.Ctx) error {
		var value map[string]any
		return c.BodyJSON(&value, 0)
	})

	cases := []struct {
		name        string
		contentType string
		body        string
		want        int
	}{
		{"wrong media type", "text/plain", `{"a":1}`, http.StatusUnsupportedMediaType},
		{"missing media type", "", `{"a":1}`, http.StatusUnsupportedMediaType},
		{"invalid json", "application/json", `{"a":`, http.StatusBadRequest},
		{"empty body", "application/json", "", http.StatusBadRequest},
		{"too large", "application/json", `{"name":"toolong"}`, http.StatusRequestEntityTooLarge},
	}
	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			request := httptest.NewRequest(http.MethodPost, "/json", strings.NewReader(testCase.body))
			if testCase.contentType != "" {
				request.Header.Set("Content-Type", testCase.contentType)
			}
			response := doRequest(app, request)
			if response.Code != testCase.want {
				t.Fatalf("status = %d, want %d", response.Code, testCase.want)
			}
		})
	}
}
