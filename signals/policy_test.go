package signals_test

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	requestbody "github.com/matbur/stargo/internal/request"
	"github.com/matbur/stargo/signals"
)

func TestReadPolicyBodyCap(t *testing.T) {
	t.Parallel()

	request := httptest.NewRequest(http.MethodPost, "/", strings.NewReader(`{"a":1}`))
	request = request.WithContext(requestbody.WithMaxBody(request.Context(), 4))

	if _, err := signals.Read(request); !errors.Is(err, signals.ErrTooLarge) {
		t.Fatalf("error = %v, want ErrTooLarge", err)
	}
}

func TestReadPolicyCapBeatsLargerExplicitLimit(t *testing.T) {
	t.Parallel()

	request := httptest.NewRequest(http.MethodPost, "/", strings.NewReader(`{"a":1}`))
	request = request.WithContext(requestbody.WithMaxBody(request.Context(), 4))

	if _, err := signals.Read(request, signals.MaxSize(100)); !errors.Is(err, signals.ErrTooLarge) {
		t.Fatalf("error = %v, want ErrTooLarge", err)
	}
}

func TestReadSmallerExplicitLimitBeatsPolicy(t *testing.T) {
	t.Parallel()

	request := httptest.NewRequest(http.MethodPost, "/", strings.NewReader(`{"a":1}`))
	request = request.WithContext(requestbody.WithMaxBody(request.Context(), 100))

	if _, err := signals.Read(request, signals.MaxSize(4)); !errors.Is(err, signals.ErrTooLarge) {
		t.Fatalf("error = %v, want ErrTooLarge", err)
	}
}

func TestReadWithoutPolicyUsesDefault(t *testing.T) {
	t.Parallel()

	payload := `{"a":"` + strings.Repeat("x", int(signals.DefaultMaxSize)) + `"}`
	request := httptest.NewRequest(http.MethodPost, "/", strings.NewReader(payload))

	if _, err := signals.Read(request); !errors.Is(err, signals.ErrTooLarge) {
		t.Fatalf("error = %v, want ErrTooLarge", err)
	}
}
