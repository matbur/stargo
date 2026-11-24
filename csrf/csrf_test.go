package csrf

import (
	"bytes"
	"encoding/base64"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/matbur/stargo/session"
)

func testManager(t *testing.T) *session.Manager {
	t.Helper()
	manager, err := session.New(session.NewMemoryStore())
	if err != nil {
		t.Fatalf("session.New() error = %v", err)
	}
	return manager
}

type issued struct {
	cookie *http.Cookie
	token  string
}

// issue creates a session and a token, and returns both.
func issue(t *testing.T, manager *session.Manager) issued {
	t.Helper()
	handler := manager.Middleware()(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		token, err := Token(session.FromRequest(r))
		if err != nil {
			t.Errorf("Token() error = %v", err)
			return
		}
		_, _ = w.Write([]byte(token))
	}))
	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, "/", nil))
	if recorder.Code != http.StatusOK {
		t.Fatalf("issue status = %d, want %d", recorder.Code, http.StatusOK)
	}
	response := &http.Response{Header: recorder.Header()}
	var cookie *http.Cookie
	for _, candidate := range response.Cookies() {
		if candidate.Name == manager.CookieName() {
			cookie = candidate
			break
		}
	}
	if cookie == nil {
		t.Fatal("issue did not set a session cookie")
	}
	return issued{cookie: cookie, token: recorder.Body.String()}
}

func tokenFor(t *testing.T, manager *session.Manager, cookie *http.Cookie) string {
	t.Helper()
	handler := manager.Middleware()(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		token, err := Token(session.FromRequest(r))
		if err != nil {
			t.Errorf("Token() error = %v", err)
			return
		}
		_, _ = w.Write([]byte(token))
	}))
	request := httptest.NewRequest(http.MethodGet, "/", nil)
	request.AddCookie(&http.Cookie{Name: cookie.Name, Value: cookie.Value})
	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, request)
	return recorder.Body.String()
}

func TestTokenIsStableWithinSession(t *testing.T) {
	t.Parallel()

	manager := testManager(t)
	first := issue(t, manager)
	if first.token == "" {
		t.Fatal("Token() returned an empty token")
	}
	second := tokenFor(t, manager, first.cookie)
	if second != first.token {
		t.Fatalf("Token() on a later request = %q, want %q", second, first.token)
	}
}

func TestTokenIsUniquePerSession(t *testing.T) {
	t.Parallel()

	manager := testManager(t)
	first := issue(t, manager)
	second := issue(t, manager)
	if first.token == second.token {
		t.Fatal("two sessions share a token")
	}
	if first.token == "" || second.token == "" {
		t.Fatal("Token() returned an empty token")
	}
}

func TestTokenWithoutSession(t *testing.T) {
	t.Parallel()

	if _, err := Token(nil); err != ErrNoSession {
		t.Fatalf("Token(nil) error = %v, want %v", err, ErrNoSession)
	}
}

func TestTokenUsesRandomBytes(t *testing.T) {
	t.Parallel()

	buffer, err := base64.RawURLEncoding.DecodeString(mustToken(t))
	if err != nil {
		t.Fatalf("token is not base64url: %v", err)
	}
	if len(buffer) != 32 {
		t.Fatalf("token bytes = %d, want 32", len(buffer))
	}
}

func mustToken(t *testing.T) string {
	t.Helper()
	manager := testManager(t)
	return issue(t, manager).token
}

func TestFieldRendersHiddenInput(t *testing.T) {
	t.Parallel()

	manager := testManager(t)
	var token string
	var rendered string
	handler := manager.Middleware()(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		s := session.FromRequest(r)
		var err error
		token, err = Token(s)
		if err != nil {
			t.Errorf("Token() error = %v", err)
			return
		}
		node, err := Field(s)
		if err != nil {
			t.Errorf("Field() error = %v", err)
			return
		}
		var output bytes.Buffer
		if err := node.Render(&output); err != nil {
			t.Errorf("render Field() error = %v", err)
			return
		}
		rendered = output.String()
	}))
	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, "/", nil))

	for _, fragment := range []string{`type="hidden"`, `name="csrf_token"`, `value="` + token + `"`} {
		if !strings.Contains(rendered, fragment) {
			t.Fatalf("Field() = %q, missing %q", rendered, fragment)
		}
	}
}

func TestFieldWithoutSession(t *testing.T) {
	t.Parallel()

	node, err := Field(nil)
	if err != ErrNoSession {
		t.Fatalf("Field(nil) error = %v, want %v", err, ErrNoSession)
	}
	if node != nil {
		t.Fatal("Field(nil) returned a node")
	}
}
