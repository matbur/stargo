package stargo

import (
	"fmt"
	"net/http"
	"sync"
)

// ResponseState describes how far a streamed response has progressed.
type ResponseState int

const (
	// ResponseIdle means nothing has been written yet.
	ResponseIdle ResponseState = iota
	// ResponseStarted means headers were sent and the body may grow.
	ResponseStarted
	// ResponseComplete means the handler finished the response.
	ResponseComplete
	// ResponseAborted means the handler aborted the response.
	ResponseAborted
	// ResponseClientGone means a write or flush failed because the client
	// disconnected.
	ResponseClientGone
)

// String implements fmt.Stringer.
func (s ResponseState) String() string {
	switch s {
	case ResponseIdle:
		return "idle"
	case ResponseStarted:
		return "started"
	case ResponseComplete:
		return "complete"
	case ResponseAborted:
		return "aborted"
	case ResponseClientGone:
		return "client gone"
	default:
		return "unknown"
	}
}

// StreamWriter writes a response body progressively.
//
// A handler gets one writer with Ctx.StreamWriter and uses it for the rest of
// the request. Write and Flush start the response with status 200 when it has
// not started yet; set headers or call WriteHeader first when the answer needs
// another status. Flush reaches the whole-response compression middleware, so
// each flushed chunk is compressed once compression starts.
//
// A write or flush error means the client disconnected; later calls return the
// same error. Abort returns an error for the handler to return: before the
// response started it maps to a normal error response, and after it started the
// framework closes the connection without completing the body.
type StreamWriter struct {
	ctx *Ctx
	mu  sync.Mutex
	err error
}

// StreamWriter returns a writer for a progressive response.
//
// The whole-body helpers such as HTML and JSON stay the default for a complete
// page. Use StreamWriter when the response should reach the client in chunks.
func (c *Ctx) StreamWriter() *StreamWriter {
	return &StreamWriter{ctx: c}
}

// Header returns the response header map. Set headers before the first write.
func (w *StreamWriter) Header() http.Header {
	return w.ctx.W.Header()
}

// WriteHeader sends the response status. Informational 1xx statuses pass
// through without starting the final response. A second final status returns
// ErrResponseStarted.
func (w *StreamWriter) WriteHeader(status int) error {
	if status < 100 || status > 999 {
		return fmt.Errorf("stargo: invalid response status %d", status)
	}

	w.mu.Lock()
	defer w.mu.Unlock()

	if status >= 100 && status < 200 {
		return w.infoLocked(status)
	}
	return w.startLocked(status)
}

// Write sends one body chunk, starting the response with status 200 when
// needed.
func (w *StreamWriter) Write(body []byte) (int, error) {
	w.mu.Lock()
	defer w.mu.Unlock()

	if w.err != nil {
		return 0, w.err
	}
	if err := w.ensureStartedLocked(); err != nil {
		return 0, err
	}
	n, err := w.ctx.W.Write(body)
	if err != nil {
		w.failLocked(err)
	}
	return n, err
}

// Flush sends buffered bytes to the client, starting the response with status
// 200 when needed.
func (w *StreamWriter) Flush() error {
	w.mu.Lock()
	defer w.mu.Unlock()

	if w.err != nil {
		return w.err
	}
	if err := w.ensureStartedLocked(); err != nil {
		return err
	}
	if err := http.NewResponseController(w.ctx.W).Flush(); err != nil {
		return w.failLocked(err)
	}
	return nil
}

// Close completes the response and flushes it. Closing an idle writer starts
// and completes an empty 200 response. Closing twice is harmless.
func (w *StreamWriter) Close() error {
	w.mu.Lock()
	defer w.mu.Unlock()

	c := w.ctx
	c.mu.Lock()
	if c.aborted {
		c.mu.Unlock()
		return ErrResponseAborted
	}
	if c.complete {
		c.mu.Unlock()
		return nil
	}
	if !c.started {
		c.started = true
		c.status = http.StatusOK
		c.W.WriteHeader(http.StatusOK)
	}
	c.complete = true
	c.mu.Unlock()

	if err := http.NewResponseController(c.W).Flush(); err != nil {
		return w.failLocked(err)
	}
	return nil
}

// Abort marks the response aborted and returns an error for the handler to
// return. Before the response started the error follows normal error mapping.
// After it started the framework closes the connection without a terminal
// chunk. A nil cause becomes ErrResponseAborted.
func (w *StreamWriter) Abort(cause error) error {
	w.mu.Lock()
	defer w.mu.Unlock()

	if cause == nil {
		cause = ErrResponseAborted
	}
	c := w.ctx
	c.mu.Lock()
	if c.aborted {
		c.mu.Unlock()
		return ErrResponseAborted
	}
	c.aborted = true
	c.mu.Unlock()

	c.Span.Attr("http.aborted", true)
	return cause
}

// State reports the current response state.
func (w *StreamWriter) State() ResponseState {
	c := w.ctx
	c.mu.Lock()
	defer c.mu.Unlock()

	switch {
	case c.aborted:
		return ResponseAborted
	case c.clientGone:
		return ResponseClientGone
	case c.complete:
		return ResponseComplete
	case c.started:
		return ResponseStarted
	default:
		return ResponseIdle
	}
}

// infoLocked forwards an informational status without starting the response.
func (w *StreamWriter) infoLocked(status int) error {
	c := w.ctx
	c.mu.Lock()
	defer c.mu.Unlock()

	if c.aborted {
		return ErrResponseAborted
	}
	if c.complete {
		return ErrResponseComplete
	}
	c.W.WriteHeader(status)
	return nil
}

// startLocked sends the final status exactly once.
func (w *StreamWriter) startLocked(status int) error {
	c := w.ctx
	c.mu.Lock()
	defer c.mu.Unlock()

	if c.aborted {
		return ErrResponseAborted
	}
	if c.complete {
		return ErrResponseComplete
	}
	if c.started {
		return ErrResponseStarted
	}
	c.started = true
	c.status = status
	c.W.WriteHeader(status)
	return nil
}

// ensureStartedLocked starts an idle response with status 200.
func (w *StreamWriter) ensureStartedLocked() error {
	c := w.ctx
	c.mu.Lock()
	defer c.mu.Unlock()

	if c.aborted {
		return ErrResponseAborted
	}
	if c.complete {
		return ErrResponseComplete
	}
	if !c.started {
		c.started = true
		c.status = http.StatusOK
		c.W.WriteHeader(http.StatusOK)
	}
	return nil
}

// failLocked records a client-gone condition and returns cause.
func (w *StreamWriter) failLocked(cause error) error {
	w.err = cause
	c := w.ctx
	c.mu.Lock()
	c.clientGone = true
	c.mu.Unlock()
	c.Span.Attr("request.client_left", true)
	return cause
}
