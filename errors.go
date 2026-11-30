package stargo

import (
	"errors"
	"net/http"

	requestbody "github.com/matbur/stargo/internal/request"
)

// HTTPError is a handler error carrying an HTTP status.
//
// Message is sent to the client. Wrap an internal error in Err to keep it out
// of the response while still tracing it.
type HTTPError struct {
	Status  int
	Message string
	Err     error
}

// NewHTTPError returns an HTTPError with a client-facing message.
func NewHTTPError(status int, message string) *HTTPError {
	return &HTTPError{Status: status, Message: message}
}

// Error implements error.
func (e *HTTPError) Error() string {
	if e.Message != "" {
		return e.Message
	}
	if e.Err != nil {
		return e.Err.Error()
	}
	return http.StatusText(e.Status)
}

// Unwrap returns the wrapped error.
func (e *HTTPError) Unwrap() error { return e.Err }

var (
	// ErrResponseStarted is returned when a helper or the streaming writer
	// tries to start a second response.
	ErrResponseStarted = errors.New("stargo: response already started")
	// ErrResponseComplete is returned when an operation needs an unfinished
	// response but the response already completed.
	ErrResponseComplete = errors.New("stargo: response already complete")
	// ErrResponseAborted is returned when an operation touches a response that
	// was aborted.
	ErrResponseAborted = errors.New("stargo: response aborted")

	// ErrBodyTooLarge is returned when a request body exceeds the effective
	// limit. A handler that returns it produces 413.
	ErrBodyTooLarge = errors.New("stargo: request body too large")
	// ErrBodyTimeout is returned when reading a request body exceeds the body
	// timeout. A handler that returns it produces 408.
	ErrBodyTimeout = errors.New("stargo: request body timeout")
	// ErrBodyMalformed is returned when a body cannot be decoded. A handler
	// that returns it produces 400.
	ErrBodyMalformed = errors.New("stargo: malformed request body")
	// ErrUnsupportedMediaType is returned when a body has a media type a helper
	// does not accept. A handler that returns it produces 415.
	ErrUnsupportedMediaType = errors.New("stargo: unsupported request media type")
	// ErrBodyConsumed is returned when a handler reads a request body twice.
	ErrBodyConsumed = errors.New("stargo: request body already read")
)

func bodyErrorStatus(err error) int {
	switch {
	case errors.Is(err, ErrBodyTooLarge), errors.Is(err, requestbody.ErrTooLarge):
		return http.StatusRequestEntityTooLarge
	case errors.Is(err, ErrBodyTimeout), errors.Is(err, requestbody.ErrTimeout):
		return http.StatusRequestTimeout
	case errors.Is(err, ErrUnsupportedMediaType):
		return http.StatusUnsupportedMediaType
	case errors.Is(err, ErrBodyMalformed):
		return http.StatusBadRequest
	default:
		return 0
	}
}
