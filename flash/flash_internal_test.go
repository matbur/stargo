package flash

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/matbur/stargo/session"
)

func sessionInRequest(t *testing.T) *session.Session {
	t.Helper()

	manager, err := session.New(session.NewMemoryStore(), session.Insecure())
	if err != nil {
		t.Fatalf("session.New() error = %v", err)
	}
	var found *session.Session
	manager.Middleware()(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		found = session.FromRequest(r)
		w.WriteHeader(http.StatusNoContent)
	})).ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, "/", nil))
	if found == nil {
		t.Fatal("middleware attached no session")
	}
	return found
}

func TestStoredValueIsAJSONString(t *testing.T) {
	t.Parallel()

	s := sessionInRequest(t)
	if err := Add(s, KindWarning, "Careful."); err != nil {
		t.Fatalf("Add() error = %v", err)
	}

	raw, ok := session.Value[string](s, key)
	if !ok {
		t.Fatalf("session value under %q is not a string: %v", key, s.Data())
	}
	var messages []Message
	if err := json.Unmarshal([]byte(raw), &messages); err != nil {
		t.Fatalf("stored value is not JSON: %v", err)
	}
	if len(messages) != 1 || messages[0] != (Message{Kind: KindWarning, Text: "Careful."}) {
		t.Fatalf("stored messages = %+v", messages)
	}
}

func TestMalformedStoredValueIsDiscarded(t *testing.T) {
	t.Parallel()

	s := sessionInRequest(t)
	s.Set(key, "not json")

	if got := Read(s); len(got) != 0 {
		t.Fatalf("Read() = %+v, want none", got)
	}
	if _, ok := s.Get(key); ok {
		t.Fatal("Read() kept a malformed value")
	}
}
