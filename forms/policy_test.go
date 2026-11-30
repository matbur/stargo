package forms_test

import (
	"errors"
	"net/http"
	"testing"

	"github.com/matbur/stargo/forms"
	requestbody "github.com/matbur/stargo/internal/request"
)

func TestReadPolicyBodyCap(t *testing.T) {
	t.Parallel()

	request := urlEncodedRequest(http.MethodPost, "name=Ada")
	request = request.WithContext(requestbody.WithMaxBody(request.Context(), 4))

	if _, err := forms.Read(request); !errors.Is(err, forms.ErrTooLarge) {
		t.Fatalf("error = %v, want ErrTooLarge", err)
	}
}

func TestReadPolicyCapBeatsLargerExplicitLimit(t *testing.T) {
	t.Parallel()

	request := urlEncodedRequest(http.MethodPost, "name=Ada")
	request = request.WithContext(requestbody.WithMaxBody(request.Context(), 4))

	if _, err := forms.Read(request, forms.WithMaxBytes(100)); !errors.Is(err, forms.ErrTooLarge) {
		t.Fatalf("error = %v, want ErrTooLarge", err)
	}
}

func TestReadSmallerExplicitLimitBeatsPolicy(t *testing.T) {
	t.Parallel()

	request := urlEncodedRequest(http.MethodPost, "name=Ada")
	request = request.WithContext(requestbody.WithMaxBody(request.Context(), 100))

	if _, err := forms.Read(request, forms.WithMaxBytes(4)); !errors.Is(err, forms.ErrTooLarge) {
		t.Fatalf("error = %v, want ErrTooLarge", err)
	}
}
