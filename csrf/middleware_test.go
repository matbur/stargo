package csrf

import (
	"bytes"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"github.com/matbur/stargo/forms"
	"github.com/matbur/stargo/session"
)

func newSessionCookie(t *testing.T, manager *session.Manager) *http.Cookie {
	t.Helper()
	handler := manager.Middleware()(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if s := session.FromRequest(r); s != nil {
			s.Set("marker", "present")
		}
		w.WriteHeader(http.StatusNoContent)
	}))
	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, "/", nil))
	for _, candidate := range (&http.Response{Header: recorder.Header()}).Cookies() {
		if candidate.Name == manager.CookieName() {
			return candidate
		}
	}
	t.Fatal("no session cookie")
	return nil
}

type requestOptions struct {
	cookie      *http.Cookie
	contentType string
	body        []byte
	header      map[string]string
}

func newRequest(t *testing.T, method string, opts requestOptions) *http.Request {
	t.Helper()
	var body io.Reader
	if opts.body != nil {
		body = bytes.NewReader(opts.body)
	}
	request := httptest.NewRequest(method, "/", body)
	if opts.contentType != "" {
		request.Header.Set("Content-Type", opts.contentType)
	}
	if opts.cookie != nil {
		request.AddCookie(&http.Cookie{Name: opts.cookie.Name, Value: opts.cookie.Value})
	}
	for name, value := range opts.header {
		request.Header.Set(name, value)
	}
	return request
}

func serveProtected(t *testing.T, handler http.Handler, request *http.Request) *httptest.ResponseRecorder {
	t.Helper()
	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, request)
	return recorder
}

func TestMiddlewareAllowsSafeMethodsWithoutToken(t *testing.T) {
	t.Parallel()

	for _, method := range []string{http.MethodGet, http.MethodHead, http.MethodOptions, http.MethodTrace} {
		method := method
		t.Run(method, func(t *testing.T) {
			t.Parallel()

			called := false
			handler := Middleware()(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				called = true
				w.WriteHeader(http.StatusNoContent)
			}))
			recorder := serveProtected(t, handler, newRequest(t, method, requestOptions{}))
			if !called {
				t.Fatalf("%s did not reach the handler", method)
			}
			if recorder.Code != http.StatusNoContent {
				t.Fatalf("%s status = %d", method, recorder.Code)
			}
		})
	}
}

func TestMiddlewareRejectsUnsafeMethodsWithoutToken(t *testing.T) {
	t.Parallel()

	for _, method := range []string{http.MethodPost, http.MethodPut, http.MethodPatch, http.MethodDelete} {
		method := method
		t.Run(method, func(t *testing.T) {
			t.Parallel()

			manager := testManager(t)
			issued := issue(t, manager)
			called := false
			handler := manager.Middleware()(Middleware()(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				called = true
			})))
			recorder := serveProtected(t, handler, newRequest(t, method, requestOptions{cookie: issued.cookie}))
			if called {
				t.Fatalf("%s without a token reached the handler", method)
			}
			if recorder.Code != http.StatusForbidden {
				t.Fatalf("%s status = %d, want %d", method, recorder.Code, http.StatusForbidden)
			}
		})
	}
}

func TestMiddlewareRejectsWithoutSession(t *testing.T) {
	t.Parallel()

	called := false
	handler := Middleware()(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		called = true
	}))
	request := newRequest(t, http.MethodPost, requestOptions{
		header: map[string]string{DefaultHeaderName: "anything"},
	})
	recorder := serveProtected(t, handler, request)
	if called {
		t.Fatal("request without a session reached the handler")
	}
	if recorder.Code != http.StatusForbidden {
		t.Fatalf("status = %d, want %d", recorder.Code, http.StatusForbidden)
	}
}

func TestMiddlewareRejectsWhenSessionHasNoToken(t *testing.T) {
	t.Parallel()

	manager := testManager(t)
	cookie := newSessionCookie(t, manager)
	called := false
	handler := manager.Middleware()(Middleware()(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		called = true
	})))
	recorder := serveProtected(t, handler, newRequest(t, http.MethodPost, requestOptions{
		cookie: cookie,
		header: map[string]string{DefaultHeaderName: "anything"},
	}))
	if called {
		t.Fatal("request without a stored token reached the handler")
	}
	if recorder.Code != http.StatusForbidden {
		t.Fatalf("status = %d, want %d", recorder.Code, http.StatusForbidden)
	}
}

func TestMiddlewareAcceptsHeaderWithoutReadingBody(t *testing.T) {
	t.Parallel()

	manager := testManager(t)
	issued := issue(t, manager)
	payload := `{"message":"hello"}`
	var received string
	handler := manager.Middleware()(Middleware()(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, err := io.ReadAll(r.Body)
		if err != nil {
			t.Errorf("read body: %v", err)
			return
		}
		received = string(body)
		w.WriteHeader(http.StatusNoContent)
	})))
	recorder := serveProtected(t, handler, newRequest(t, http.MethodPost, requestOptions{
		cookie:      issued.cookie,
		contentType: "application/json",
		body:        []byte(payload),
		header:      map[string]string{DefaultHeaderName: issued.token},
	}))
	if recorder.Code != http.StatusNoContent {
		t.Fatalf("status = %d, want %d", recorder.Code, http.StatusNoContent)
	}
	if received != payload {
		t.Fatalf("handler body = %q, want %q", received, payload)
	}
}

func TestMiddlewareAcceptsFormTokenAndKeepsBody(t *testing.T) {
	t.Parallel()

	manager := testManager(t)
	issued := issue(t, manager)
	values := url.Values{
		DefaultFieldName: {issued.token},
		"name":           {"alice"},
	}
	var got string
	handler := manager.Middleware()(Middleware()(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		form, err := forms.Read(r)
		if err != nil {
			t.Errorf("forms.Read() error = %v", err)
			return
		}
		defer form.Close()
		got = form.Get("name")
		w.WriteHeader(http.StatusNoContent)
	})))
	recorder := serveProtected(t, handler, newRequest(t, http.MethodPost, requestOptions{
		cookie:      issued.cookie,
		contentType: "application/x-www-form-urlencoded",
		body:        []byte(values.Encode()),
	}))
	if recorder.Code != http.StatusNoContent {
		t.Fatalf("status = %d, want %d", recorder.Code, http.StatusNoContent)
	}
	if got != "alice" {
		t.Fatalf("handler read name = %q, want %q", got, "alice")
	}
}

func TestMiddlewareAcceptsMultipartTokenAndKeepsForm(t *testing.T) {
	t.Parallel()

	manager := testManager(t)
	issued := issue(t, manager)

	var payload bytes.Buffer
	writer := multipart.NewWriter(&payload)
	if err := writer.WriteField(DefaultFieldName, issued.token); err != nil {
		t.Fatal(err)
	}
	if err := writer.WriteField("name", "alice"); err != nil {
		t.Fatal(err)
	}
	part, err := writer.CreateFormFile("file", "hello.txt")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := part.Write([]byte("hello")); err != nil {
		t.Fatal(err)
	}
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}

	var gotName string
	var gotFile string
	handler := manager.Middleware()(Middleware()(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		form, err := forms.Read(r)
		if err != nil {
			t.Errorf("forms.Read() error = %v", err)
			return
		}
		defer form.Close()
		gotName = form.Get("name")
		file := form.File("file")
		if file == nil {
			t.Error("forms.Read() lost the file")
			return
		}
		content, err := file.ReadAll()
		if err != nil {
			t.Errorf("read file: %v", err)
			return
		}
		gotFile = string(content)
		w.WriteHeader(http.StatusNoContent)
	})))
	recorder := serveProtected(t, handler, newRequest(t, http.MethodPost, requestOptions{
		cookie:      issued.cookie,
		contentType: writer.FormDataContentType(),
		body:        payload.Bytes(),
	}))
	if recorder.Code != http.StatusNoContent {
		t.Fatalf("status = %d, want %d", recorder.Code, http.StatusNoContent)
	}
	if gotName != "alice" {
		t.Fatalf("handler read name = %q, want %q", gotName, "alice")
	}
	if gotFile != "hello" {
		t.Fatalf("handler read file = %q, want %q", gotFile, "hello")
	}
}

func TestMiddlewareRejectsTokenFromAnotherSession(t *testing.T) {
	t.Parallel()

	manager := testManager(t)
	first := issue(t, manager)
	second := issue(t, manager)

	called := false
	handler := manager.Middleware()(Middleware()(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		called = true
	})))
	recorder := serveProtected(t, handler, newRequest(t, http.MethodPost, requestOptions{
		cookie: first.cookie,
		header: map[string]string{DefaultHeaderName: second.token},
	}))
	if called {
		t.Fatal("token from another session reached the handler")
	}
	if recorder.Code != http.StatusForbidden {
		t.Fatalf("status = %d, want %d", recorder.Code, http.StatusForbidden)
	}
}

func TestMiddlewareRejectsWrongHeaderEvenWithCorrectForm(t *testing.T) {
	t.Parallel()

	manager := testManager(t)
	issued := issue(t, manager)
	values := url.Values{DefaultFieldName: {issued.token}}

	called := false
	handler := manager.Middleware()(Middleware()(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		called = true
	})))
	recorder := serveProtected(t, handler, newRequest(t, http.MethodPost, requestOptions{
		cookie:      issued.cookie,
		contentType: "application/x-www-form-urlencoded",
		body:        []byte(values.Encode()),
		header:      map[string]string{DefaultHeaderName: "wrong"},
	}))
	if called {
		t.Fatal("a wrong header with a correct form reached the handler")
	}
	if recorder.Code != http.StatusForbidden {
		t.Fatalf("status = %d, want %d", recorder.Code, http.StatusForbidden)
	}
}

func TestMiddlewareCustomFailure(t *testing.T) {
	t.Parallel()

	manager := testManager(t)
	issued := issue(t, manager)
	handler := manager.Middleware()(Middleware(WithFailureHandler(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		http.Error(w, "blocked", http.StatusTeapot)
	})))(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {
		t.Error("handler ran")
	})))
	recorder := serveProtected(t, handler, newRequest(t, http.MethodPost, requestOptions{cookie: issued.cookie}))
	if recorder.Code != http.StatusTeapot {
		t.Fatalf("status = %d, want %d", recorder.Code, http.StatusTeapot)
	}
	if !strings.Contains(recorder.Body.String(), "blocked") {
		t.Fatalf("body = %q", recorder.Body.String())
	}
}

func TestMiddlewareRejectsOversizedBody(t *testing.T) {
	t.Parallel()

	manager := testManager(t)
	issued := issue(t, manager)
	values := url.Values{DefaultFieldName: {issued.token}}

	called := false
	handler := manager.Middleware()(Middleware(WithMaxBytes(8))(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		called = true
	})))
	recorder := serveProtected(t, handler, newRequest(t, http.MethodPost, requestOptions{
		cookie:      issued.cookie,
		contentType: "application/x-www-form-urlencoded",
		body:        []byte(values.Encode()),
	}))
	if called {
		t.Fatal("oversized body reached the handler")
	}
	if recorder.Code != http.StatusForbidden {
		t.Fatalf("status = %d, want %d", recorder.Code, http.StatusForbidden)
	}
}

func TestMiddlewareRejectsOversizedMultipartBody(t *testing.T) {
	t.Parallel()

	manager := testManager(t)
	issued := issue(t, manager)

	var payload bytes.Buffer
	writer := multipart.NewWriter(&payload)
	if err := writer.WriteField(DefaultFieldName, issued.token); err != nil {
		t.Fatal(err)
	}
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}

	called := false
	handler := manager.Middleware()(Middleware(WithMaxBytes(16))(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		called = true
	})))
	recorder := serveProtected(t, handler, newRequest(t, http.MethodPost, requestOptions{
		cookie:      issued.cookie,
		contentType: writer.FormDataContentType(),
		body:        payload.Bytes(),
	}))
	if called {
		t.Fatal("oversized multipart body reached the handler")
	}
	if recorder.Code != http.StatusForbidden {
		t.Fatalf("status = %d, want %d", recorder.Code, http.StatusForbidden)
	}
}

func TestMiddlewareRejectsMalformedBody(t *testing.T) {
	t.Parallel()

	manager := testManager(t)
	issued := issue(t, manager)

	called := false
	handler := manager.Middleware()(Middleware()(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		called = true
	})))
	recorder := serveProtected(t, handler, newRequest(t, http.MethodPost, requestOptions{
		cookie:      issued.cookie,
		contentType: "application/x-www-form-urlencoded",
		body:        []byte(DefaultFieldName + "=%zz"),
	}))
	if called {
		t.Fatal("malformed body reached the handler")
	}
	if recorder.Code != http.StatusForbidden {
		t.Fatalf("status = %d, want %d", recorder.Code, http.StatusForbidden)
	}
}
