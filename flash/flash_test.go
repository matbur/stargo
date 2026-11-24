package flash_test

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/matbur/stargo/flash"
	"github.com/matbur/stargo/session"
)

func newManager(t *testing.T) *session.Manager {
	t.Helper()

	manager, err := session.New(session.NewMemoryStore(), session.Insecure())
	if err != nil {
		t.Fatalf("session.New() error = %v", err)
	}
	return manager
}

// serve runs one request through the session middleware and calls fn with the
// request session.
func serve(t *testing.T, manager *session.Manager, cookie *http.Cookie, fn func(s *session.Session)) *httptest.ResponseRecorder {
	t.Helper()

	request := httptest.NewRequest(http.MethodGet, "/", nil)
	if cookie != nil {
		request.AddCookie(cookie)
	}
	recorder := httptest.NewRecorder()
	called := false
	manager.Middleware()(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		called = true
		fn(session.FromRequest(r))
		w.WriteHeader(http.StatusNoContent)
	})).ServeHTTP(recorder, request)
	if !called {
		t.Fatal("handler was not called")
	}
	return recorder
}

func cookieOf(t *testing.T, recorder *httptest.ResponseRecorder) *http.Cookie {
	t.Helper()

	for _, cookie := range recorder.Result().Cookies() {
		if cookie.Name == "session" {
			return cookie
		}
	}
	t.Fatal("response set no session cookie")
	return nil
}

func TestAddAndRead(t *testing.T) {
	t.Parallel()

	manager := newManager(t)
	var got []flash.Message
	serve(t, manager, nil, func(s *session.Session) {
		if err := flash.Add(s, flash.KindSuccess, "  Saved.  "); err != nil {
			t.Fatalf("Add() error = %v", err)
		}
		if err := flash.Add(s, "", "Note"); err != nil {
			t.Fatalf("Add() error = %v", err)
		}
		if err := flash.Add(s, flash.KindError, "   "); err != nil {
			t.Fatalf("Add() error = %v", err)
		}
		got = flash.Read(s)
	})

	want := []flash.Message{
		{Kind: flash.KindSuccess, Text: "Saved."},
		{Kind: flash.KindInfo, Text: "Note"},
	}
	if len(got) != len(want) {
		t.Fatalf("Read() = %+v, want %+v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("Read()[%d] = %+v, want %+v", i, got[i], want[i])
		}
	}
}

func TestReadDrains(t *testing.T) {
	t.Parallel()

	manager := newManager(t)
	serve(t, manager, nil, func(s *session.Session) {
		if err := flash.Add(s, flash.KindInfo, "once"); err != nil {
			t.Fatalf("Add() error = %v", err)
		}
		if first := flash.Read(s); len(first) != 1 {
			t.Fatalf("first Read() = %+v", first)
		}
		if second := flash.Read(s); len(second) != 0 {
			t.Fatalf("second Read() = %+v, want none", second)
		}
	})
}

func TestMissingSession(t *testing.T) {
	t.Parallel()

	if err := flash.Add(nil, flash.KindInfo, "text"); !errors.Is(err, flash.ErrNoSession) {
		t.Fatalf("Add(nil) error = %v, want ErrNoSession", err)
	}
	if got := flash.Read(nil); len(got) != 0 {
		t.Fatalf("Read(nil) = %+v", got)
	}
}

func TestQueueIsBounded(t *testing.T) {
	t.Parallel()

	manager := newManager(t)
	var got []flash.Message
	serve(t, manager, nil, func(s *session.Session) {
		for i := 0; i < flash.MaxMessages+3; i++ {
			if err := flash.Add(s, flash.KindInfo, string(rune('a'+i))); err != nil {
				t.Fatalf("Add() error = %v", err)
			}
		}
		got = flash.Read(s)
	})

	if len(got) != flash.MaxMessages {
		t.Fatalf("Read() returned %d messages, want %d", len(got), flash.MaxMessages)
	}
	if got[0].Text != "d" || got[len(got)-1].Text != "k" {
		t.Fatalf("Read() = %+v, want the newest %d messages", got, flash.MaxMessages)
	}
}

func TestMessagesSurviveOneRedirect(t *testing.T) {
	t.Parallel()

	manager := newManager(t)
	first := serve(t, manager, nil, func(s *session.Session) {
		if err := flash.Add(s, flash.KindSuccess, "Signed in."); err != nil {
			t.Fatalf("Add() error = %v", err)
		}
	})
	cookie := cookieOf(t, first)

	var second []flash.Message
	serve(t, manager, cookie, func(s *session.Session) {
		second = flash.Read(s)
	})
	if len(second) != 1 || second[0].Text != "Signed in." {
		t.Fatalf("second request Read() = %+v", second)
	}

	var third []flash.Message
	serve(t, manager, cookie, func(s *session.Session) {
		third = flash.Read(s)
	})
	if len(third) != 0 {
		t.Fatalf("third request Read() = %+v, want none", third)
	}
}
