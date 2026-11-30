package stargo_test

import (
	"bufio"
	"bytes"
	"compress/gzip"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/andybalholm/brotli"

	"github.com/matbur/stargo"
	stargotest "github.com/matbur/stargo/testing"
)

func TestStreamWriterStatesAndRules(t *testing.T) {
	t.Parallel()

	recorder := httptest.NewRecorder()
	c := &stargo.Ctx{W: recorder}
	writer := c.StreamWriter()

	if got := writer.State(); got != stargo.ResponseIdle {
		t.Fatalf("initial state = %v, want idle", got)
	}
	writer.Header().Set("X-Test", "1")
	if err := writer.WriteHeader(http.StatusCreated); err != nil {
		t.Fatalf("WriteHeader() error = %v", err)
	}
	if got := writer.State(); got != stargo.ResponseStarted {
		t.Fatalf("state after header = %v, want started", got)
	}
	if got := c.Status(); got != http.StatusCreated {
		t.Fatalf("Status() = %d, want 201", got)
	}
	if err := writer.WriteHeader(http.StatusOK); !errors.Is(err, stargo.ErrResponseStarted) {
		t.Fatalf("second WriteHeader() error = %v, want ErrResponseStarted", err)
	}
	if _, err := writer.Write([]byte("body")); err != nil {
		t.Fatalf("Write() error = %v", err)
	}
	if err := writer.Close(); err != nil {
		t.Fatalf("Close() error = %v", err)
	}
	if got := writer.State(); got != stargo.ResponseComplete {
		t.Fatalf("state after close = %v, want complete", got)
	}
	if err := writer.Close(); err != nil {
		t.Fatalf("second Close() error = %v", err)
	}
	if _, err := writer.Write([]byte("late")); !errors.Is(err, stargo.ErrResponseComplete) {
		t.Fatalf("write after close error = %v, want ErrResponseComplete", err)
	}
	if recorder.Code != http.StatusCreated {
		t.Fatalf("recorder status = %d, want 201", recorder.Code)
	}
	if got := recorder.Body.String(); got != "body" {
		t.Fatalf("body = %q, want body", got)
	}
}

func TestStreamWriterCloseIdle(t *testing.T) {
	t.Parallel()

	recorder := httptest.NewRecorder()
	c := &stargo.Ctx{W: recorder}
	writer := c.StreamWriter()
	if err := writer.Close(); err != nil {
		t.Fatalf("Close() error = %v", err)
	}
	if recorder.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", recorder.Code)
	}
	if recorder.Body.Len() != 0 {
		t.Fatalf("body = %q, want empty", recorder.Body.String())
	}
	if got := writer.State(); got != stargo.ResponseComplete {
		t.Fatalf("state = %v, want complete", got)
	}
}

func TestStreamWriterInformationalAndInvalidStatus(t *testing.T) {
	t.Parallel()

	recorder := httptest.NewRecorder()
	c := &stargo.Ctx{W: recorder}
	writer := c.StreamWriter()

	if err := writer.WriteHeader(42); err == nil {
		t.Fatal("WriteHeader(42) error = nil, want invalid status error")
	}
	if err := writer.WriteHeader(http.StatusEarlyHints); err != nil {
		t.Fatalf("WriteHeader(103) error = %v", err)
	}
	if got := writer.State(); got != stargo.ResponseIdle {
		t.Fatalf("state after 103 = %v, want idle", got)
	}
	if err := writer.WriteHeader(http.StatusOK); err != nil {
		t.Fatalf("WriteHeader(200) error = %v", err)
	}
}

func TestStreamWriterAfterWholeBodyHelper(t *testing.T) {
	t.Parallel()

	recorder := httptest.NewRecorder()
	c := &stargo.Ctx{W: recorder}
	if err := c.Text("done"); err != nil {
		t.Fatalf("Text() error = %v", err)
	}
	writer := c.StreamWriter()
	if _, err := writer.Write([]byte("more")); err == nil {
		t.Fatal("Write() error = nil, want a state error after a whole-body helper")
	}
}

func TestStreamWriterWriteAfterAbort(t *testing.T) {
	t.Parallel()

	recorder := httptest.NewRecorder()
	c := &stargo.Ctx{W: recorder}
	writer := c.StreamWriter()
	if _, err := writer.Write([]byte("partial")); err != nil {
		t.Fatalf("Write() error = %v", err)
	}
	if err := writer.Abort(errors.New("boom")); err == nil {
		t.Fatal("Abort() error = nil")
	}
	if got := writer.State(); got != stargo.ResponseAborted {
		t.Fatalf("state = %v, want aborted", got)
	}
	if _, err := writer.Write([]byte("late")); !errors.Is(err, stargo.ErrResponseAborted) {
		t.Fatalf("write after abort error = %v, want ErrResponseAborted", err)
	}
}

func TestStreamWriterProgressive(t *testing.T) {
	t.Parallel()

	release := make(chan struct{})
	var releaseOnce sync.Once
	defer releaseOnce.Do(func() { close(release) })

	app := stargo.New(stargo.WithTracer(nil))
	t.Cleanup(func() { _ = app.Close() })
	app.HandleFunc("GET /", func(c *stargo.Ctx) error {
		writer := c.StreamWriter()
		writer.Header().Set("Content-Type", "text/plain; charset=utf-8")
		if _, err := io.WriteString(writer, "first\n"); err != nil {
			return err
		}
		if err := writer.Flush(); err != nil {
			return err
		}
		<-release
		if _, err := io.WriteString(writer, "second\n"); err != nil {
			return err
		}
		return writer.Close()
	})

	server := httptest.NewServer(app)
	t.Cleanup(server.Close)

	response, err := http.Get(server.URL + "/")
	if err != nil {
		t.Fatalf("GET error = %v", err)
	}
	defer response.Body.Close()

	reader := bufio.NewReader(response.Body)
	type lineResult struct {
		line string
		err  error
	}
	lines := make(chan lineResult, 1)
	go func() {
		line, err := reader.ReadString('\n')
		lines <- lineResult{line: line, err: err}
	}()

	select {
	case result := <-lines:
		if result.err != nil {
			t.Fatalf("read first line error = %v", result.err)
		}
		if result.line != "first\n" {
			t.Fatalf("first line = %q, want first", result.line)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("first chunk did not arrive while the handler was blocked")
	}

	releaseOnce.Do(func() { close(release) })
	rest, err := io.ReadAll(reader)
	if err != nil {
		t.Fatalf("read rest error = %v", err)
	}
	if string(rest) != "second\n" {
		t.Fatalf("rest = %q, want second", rest)
	}
}

func TestStreamWriterCompressedProgressive(t *testing.T) {
	t.Parallel()

	release := make(chan struct{})
	var releaseOnce sync.Once
	defer releaseOnce.Do(func() { close(release) })

	app := stargo.New(stargo.WithTracer(nil))
	t.Cleanup(func() { _ = app.Close() })
	app.Use(stargo.Compress(stargo.CompressionMinSize(1)))
	app.HandleFunc("GET /", func(c *stargo.Ctx) error {
		writer := c.StreamWriter()
		writer.Header().Set("Content-Type", "text/plain; charset=utf-8")
		if _, err := io.WriteString(writer, "first\n"); err != nil {
			return err
		}
		if err := writer.Flush(); err != nil {
			return err
		}
		<-release
		if _, err := io.WriteString(writer, "second\n"); err != nil {
			return err
		}
		return writer.Close()
	})

	server := httptest.NewServer(app)
	t.Cleanup(server.Close)

	client := &http.Client{Transport: &http.Transport{DisableCompression: true}}
	request, err := http.NewRequest(http.MethodGet, server.URL+"/", nil)
	if err != nil {
		t.Fatalf("NewRequest error = %v", err)
	}
	request.Header.Set("Accept-Encoding", "gzip")
	response, err := client.Do(request)
	if err != nil {
		t.Fatalf("GET error = %v", err)
	}
	defer response.Body.Close()
	if got := response.Header.Get("Content-Encoding"); got != "gzip" {
		t.Fatalf("Content-Encoding = %q, want gzip", got)
	}

	gzipReader, err := gzip.NewReader(response.Body)
	if err != nil {
		t.Fatalf("gzip.NewReader error = %v", err)
	}
	reader := bufio.NewReader(gzipReader)
	type lineResult struct {
		line string
		err  error
	}
	lines := make(chan lineResult, 1)
	go func() {
		line, err := reader.ReadString('\n')
		lines <- lineResult{line: line, err: err}
	}()

	select {
	case result := <-lines:
		if result.err != nil {
			t.Fatalf("read first compressed line error = %v", result.err)
		}
		if result.line != "first\n" {
			t.Fatalf("first line = %q, want first", result.line)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("first compressed chunk did not arrive")
	}

	releaseOnce.Do(func() { close(release) })
	rest, err := io.ReadAll(reader)
	if err != nil {
		t.Fatalf("read rest error = %v", err)
	}
	if string(rest) != "second\n" {
		t.Fatalf("rest = %q, want second", rest)
	}
}

func TestStreamWriterEarlyFlushStaysIdentity(t *testing.T) {
	t.Parallel()

	app := stargo.New(stargo.WithTracer(nil))
	t.Cleanup(func() { _ = app.Close() })
	app.Use(stargo.Compress())
	app.HandleFunc("GET /", func(c *stargo.Ctx) error {
		writer := c.StreamWriter()
		writer.Header().Set("Content-Type", "text/plain; charset=utf-8")
		if _, err := io.WriteString(writer, "small"); err != nil {
			return err
		}
		if err := writer.Flush(); err != nil {
			return err
		}
		if _, err := io.WriteString(writer, strings.Repeat("x", 4096)); err != nil {
			return err
		}
		return writer.Close()
	})

	client := stargotest.NewClient(t, app)
	response := client.Get("/", stargotest.WithHeader("Accept-Encoding", "br")).
		AssertStatus(http.StatusOK)
	if got := response.Header.Get("Content-Encoding"); got != "" {
		t.Fatalf("Content-Encoding = %q, want identity", got)
	}
	if got := response.Body; len(got) != 5+4096 {
		t.Fatalf("body length = %d, want %d", len(got), 5+4096)
	}
}

func TestStreamWriterHeadKnownLengthAndChunked(t *testing.T) {
	t.Parallel()

	app := stargo.New(stargo.WithTracer(nil))
	t.Cleanup(func() { _ = app.Close() })
	app.HandleFunc("GET /known", func(c *stargo.Ctx) error {
		writer := c.StreamWriter()
		writer.Header().Set("Content-Type", "text/plain; charset=utf-8")
		writer.Header().Set("Content-Length", "5")
		if _, err := writer.Write([]byte("hello")); err != nil {
			return err
		}
		return writer.Close()
	})
	app.HandleFunc("GET /chunked", func(c *stargo.Ctx) error {
		writer := c.StreamWriter()
		writer.Header().Set("Content-Type", "text/plain; charset=utf-8")
		if _, err := writer.Write([]byte("hello")); err != nil {
			return err
		}
		return writer.Close()
	})

	server := httptest.NewServer(app)
	t.Cleanup(server.Close)

	head, err := http.Head(server.URL + "/known")
	if err != nil {
		t.Fatalf("HEAD error = %v", err)
	}
	head.Body.Close()
	if head.StatusCode != http.StatusOK {
		t.Fatalf("HEAD status = %d, want 200", head.StatusCode)
	}
	if got := head.Header.Get("Content-Length"); got != "5" {
		t.Fatalf("HEAD Content-Length = %q, want 5", got)
	}

	known, err := http.Get(server.URL + "/known")
	if err != nil {
		t.Fatalf("GET known error = %v", err)
	}
	knownBody, _ := io.ReadAll(known.Body)
	known.Body.Close()
	if string(knownBody) != "hello" {
		t.Fatalf("known body = %q, want hello", knownBody)
	}
	if got := known.Header.Get("Content-Length"); got != "5" {
		t.Fatalf("known Content-Length = %q, want 5", got)
	}

	chunked, err := http.Get(server.URL + "/chunked")
	if err != nil {
		t.Fatalf("GET chunked error = %v", err)
	}
	chunkedBody, _ := io.ReadAll(chunked.Body)
	chunked.Body.Close()
	if string(chunkedBody) != "hello" {
		t.Fatalf("chunked body = %q, want hello", chunkedBody)
	}
	if got := chunked.Header.Get("Content-Length"); got != "" {
		t.Fatalf("chunked Content-Length = %q, want none", got)
	}
	if len(chunked.TransferEncoding) == 0 || chunked.TransferEncoding[0] != "chunked" {
		t.Fatalf("chunked TransferEncoding = %v, want chunked", chunked.TransferEncoding)
	}
}

func TestStreamWriterConcurrentWritesDoNotInterleave(t *testing.T) {
	t.Parallel()

	app := stargo.New(stargo.WithTracer(nil))
	t.Cleanup(func() { _ = app.Close() })
	app.HandleFunc("GET /", func(c *stargo.Ctx) error {
		writer := c.StreamWriter()
		writer.Header().Set("Content-Type", "text/plain; charset=utf-8")
		var group sync.WaitGroup
		for _, line := range []string{"A", "B"} {
			group.Add(1)
			go func(line string) {
				defer group.Done()
				for range 100 {
					if _, err := io.WriteString(writer, line+"\n"); err != nil {
						return
					}
				}
			}(line)
		}
		group.Wait()
		return writer.Close()
	})

	response := stargotest.NewClient(t, app).Get("/").AssertStatus(http.StatusOK)
	lines := strings.Split(strings.TrimSuffix(response.Text(), "\n"), "\n")
	if len(lines) != 200 {
		t.Fatalf("line count = %d, want 200", len(lines))
	}
	for _, line := range lines {
		if line != "A" && line != "B" {
			t.Fatalf("interleaved line = %q", line)
		}
	}
}

func TestStreamWriterAbortBeforeStart(t *testing.T) {
	t.Parallel()

	app := newApp(t)
	app.HandleFunc("GET /", func(c *stargo.Ctx) error {
		writer := c.StreamWriter()
		return writer.Abort(stargo.NewHTTPError(http.StatusConflict, "conflict"))
	})

	recorder := serve(app, http.MethodGet, "/")
	if recorder.Code != http.StatusConflict {
		t.Fatalf("status = %d, want 409", recorder.Code)
	}
	if !strings.Contains(recorder.Body.String(), "conflict") {
		t.Fatalf("body = %q, want conflict", recorder.Body.String())
	}
}

func TestStreamWriterAbortAfterStart(t *testing.T) {
	t.Parallel()

	app := newApp(t)
	app.HandleFunc("GET /", func(c *stargo.Ctx) error {
		writer := c.StreamWriter()
		writer.Header().Set("Content-Type", "text/plain; charset=utf-8")
		if _, err := io.WriteString(writer, "partial"); err != nil {
			return err
		}
		if err := writer.Flush(); err != nil {
			return err
		}
		return writer.Abort(errors.New("boom"))
	})

	server := httptest.NewServer(app)
	t.Cleanup(server.Close)

	response, err := http.Get(server.URL + "/")
	if err != nil {
		t.Fatalf("GET error = %v", err)
	}
	defer response.Body.Close()
	body, err := io.ReadAll(response.Body)
	if err == nil {
		t.Fatalf("ReadAll error = nil, body = %q; want an incomplete transfer", body)
	}
	if !strings.Contains(err.Error(), "unexpected EOF") && !strings.Contains(err.Error(), "EOF") {
		t.Fatalf("ReadAll error = %v, want an incomplete transfer", err)
	}
}

func TestStreamWriterIgnoredAbortStillAborts(t *testing.T) {
	t.Parallel()

	app := newApp(t)
	app.HandleFunc("GET /", func(c *stargo.Ctx) error {
		writer := c.StreamWriter()
		writer.Header().Set("Content-Type", "text/plain; charset=utf-8")
		if _, err := io.WriteString(writer, "partial"); err != nil {
			return err
		}
		if err := writer.Flush(); err != nil {
			return err
		}
		_ = writer.Abort(errors.New("boom"))
		return nil
	})

	server := httptest.NewServer(app)
	t.Cleanup(server.Close)

	response, err := http.Get(server.URL + "/")
	if err != nil {
		t.Fatalf("GET error = %v", err)
	}
	defer response.Body.Close()
	if _, err := io.ReadAll(response.Body); err == nil {
		t.Fatal("ReadAll error = nil, want an incomplete transfer")
	}
}

type failingWriter struct {
	header http.Header
}

func (w *failingWriter) Header() http.Header {
	if w.header == nil {
		w.header = make(http.Header)
	}
	return w.header
}

func (w *failingWriter) WriteHeader(int) {}

func (w *failingWriter) Write([]byte) (int, error) {
	return 0, errors.New("broken pipe")
}

func TestStreamWriterClientGone(t *testing.T) {
	t.Parallel()

	app, buffer := newTracingApp(t)
	app.HandleFunc("GET /", func(c *stargo.Ctx) error {
		writer := c.StreamWriter()
		if _, err := writer.Write([]byte("first")); err == nil {
			t.Error("first Write() error = nil, want client gone")
		}
		if _, err := writer.Write([]byte("second")); err == nil {
			t.Error("second Write() error = nil, want the sticky client-gone error")
		}
		if got := writer.State(); got != stargo.ResponseClientGone {
			t.Errorf("state = %v, want client gone", got)
		}
		return nil
	})

	app.ServeHTTP(&failingWriter{}, httptest.NewRequest(http.MethodGet, "/", nil))
	if err := app.Close(); err != nil {
		t.Fatalf("Close() error = %v", err)
	}

	records := readSpans(t, buffer)
	if len(records) != 1 {
		t.Fatalf("span count = %d, want 1", len(records))
	}
	if left, ok := records[0].Attributes["request.client_left"].(bool); !ok || !left {
		t.Fatalf("request.client_left = %v, want true", records[0].Attributes["request.client_left"])
	}
}

func TestStreamWriterSpanStatus(t *testing.T) {
	t.Parallel()

	app, buffer := newTracingApp(t)
	app.HandleFunc("GET /", func(c *stargo.Ctx) error {
		writer := c.StreamWriter()
		writer.Header().Set("Content-Type", "text/plain; charset=utf-8")
		if err := writer.WriteHeader(http.StatusCreated); err != nil {
			return err
		}
		if _, err := writer.Write([]byte("created")); err != nil {
			return err
		}
		return writer.Close()
	})

	serve(app, http.MethodGet, "/")
	if err := app.Close(); err != nil {
		t.Fatalf("Close() error = %v", err)
	}

	records := readSpans(t, buffer)
	if len(records) != 1 {
		t.Fatalf("span count = %d, want 1", len(records))
	}
	if got, ok := records[0].Attributes["http.status"].(float64); !ok || got != http.StatusCreated {
		t.Fatalf("http.status = %v, want 201", records[0].Attributes["http.status"])
	}
}

func TestStreamWriterBrotliBody(t *testing.T) {
	t.Parallel()

	app := stargo.New(stargo.WithTracer(nil))
	t.Cleanup(func() { _ = app.Close() })
	app.Use(stargo.Compress(stargo.CompressionMinSize(1)))
	app.HandleFunc("GET /", func(c *stargo.Ctx) error {
		writer := c.StreamWriter()
		writer.Header().Set("Content-Type", "text/plain; charset=utf-8")
		if _, err := io.WriteString(writer, "first\n"); err != nil {
			return err
		}
		if err := writer.Flush(); err != nil {
			return err
		}
		if _, err := io.WriteString(writer, "second\n"); err != nil {
			return err
		}
		return writer.Close()
	})

	response := stargotest.NewClient(t, app).
		Get("/", stargotest.WithHeader("Accept-Encoding", "br")).
		AssertStatus(http.StatusOK).
		AssertHeader("Content-Encoding", "br")

	decoded, err := io.ReadAll(brotli.NewReader(bytes.NewReader(response.Body)))
	if err != nil {
		t.Fatalf("brotli decode error = %v", err)
	}
	if string(decoded) != "first\nsecond\n" {
		t.Fatalf("decoded body = %q, want both chunks", decoded)
	}
}
