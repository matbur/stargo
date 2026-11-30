package stargo_test

import (
	"bytes"
	"compress/gzip"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/andybalholm/brotli"
	"github.com/klauspost/compress/zstd"

	"github.com/matbur/stargo"
)

func serveCompressed(t *testing.T, handler stargo.Handler, opts ...stargo.CompressionOption) *httptest.ResponseRecorder {
	t.Helper()

	app := stargo.New(stargo.WithTracer(nil))
	t.Cleanup(func() { _ = app.Close() })
	app.Use(stargo.Compress(opts...))
	app.HandleFunc("GET /", handler)

	request := httptest.NewRequest(http.MethodGet, "/", nil)
	request.Header.Set("Accept-Encoding", "gzip")
	recorder := httptest.NewRecorder()
	app.ServeHTTP(recorder, request)
	return recorder
}

func serveCompressedRequest(t *testing.T, method string, handler stargo.Handler, request *http.Request, opts ...stargo.CompressionOption) *httptest.ResponseRecorder {
	t.Helper()

	app := stargo.New(stargo.WithTracer(nil))
	t.Cleanup(func() { _ = app.Close() })
	app.Use(stargo.Compress(opts...))
	app.HandleFunc("/", handler)

	if request == nil {
		request = httptest.NewRequest(method, "/", nil)
	}
	recorder := httptest.NewRecorder()
	app.ServeHTTP(recorder, request)
	return recorder
}

func pageBody() string {
	return strings.Repeat("<p>repeated fragment</p>", 200)
}

func decodeBody(t *testing.T, encodingName string, body []byte) string {
	t.Helper()

	switch encodingName {
	case "":
		return string(body)
	case "br":
		decoded, err := io.ReadAll(brotli.NewReader(bytes.NewReader(body)))
		if err != nil {
			t.Fatalf("brotli decode error = %v", err)
		}
		return string(decoded)
	case "zstd":
		reader, err := zstd.NewReader(bytes.NewReader(body))
		if err != nil {
			t.Fatalf("zstd.NewReader() error = %v", err)
		}
		defer reader.Close()
		decoded, err := io.ReadAll(reader)
		if err != nil {
			t.Fatalf("zstd decode error = %v", err)
		}
		return string(decoded)
	case "gzip":
		reader, err := gzip.NewReader(bytes.NewReader(body))
		if err != nil {
			t.Fatalf("gzip.NewReader() error = %v", err)
		}
		defer reader.Close()
		decoded, err := io.ReadAll(reader)
		if err != nil {
			t.Fatalf("gzip decode error = %v", err)
		}
		return string(decoded)
	default:
		t.Fatalf("unknown encoding %q", encodingName)
		return ""
	}
}

func TestCompressionNegotiation(t *testing.T) {
	t.Parallel()

	cases := map[string]string{
		"br":                               "br",
		"zstd":                             "zstd",
		"gzip":                             "gzip",
		"br, zstd, gzip":                   "br",
		"zstd, gzip":                       "zstd",
		"br;q=0.2, zstd;q=0.5, gzip;q=0.9": "gzip",
		"gzip;q=0":                         "",
		"br;q=0":                           "",
		"br;q=0, *;q=1":                    "zstd",
		"identity":                         "",
		"":                                 "",
	}
	for header, want := range cases {
		request := httptest.NewRequest(http.MethodGet, "/", nil)
		if header != "" {
			request.Header.Set("Accept-Encoding", header)
		}
		recorder := serveCompressedRequest(t, http.MethodGet, func(c *stargo.Ctx) error {
			return c.HTML(pageBody())
		}, request)

		if got := recorder.Header().Get("Content-Encoding"); got != want {
			t.Errorf("%q: Content-Encoding = %q, want %q", header, got, want)
			continue
		}
		if want == "" {
			if body := recorder.Body.String(); body != pageBody() {
				t.Errorf("%q: identity body was changed", header)
			}
			continue
		}
		if got := decodeBody(t, want, recorder.Body.Bytes()); got != pageBody() {
			t.Errorf("%q: decoded body differs", header)
		}
		if got := recorder.Header().Get("Content-Length"); got != "" {
			t.Errorf("%q: Content-Length = %q, want empty", header, got)
		}
		if got := recorder.Header().Values("Vary"); len(got) != 1 || got[0] != "Accept-Encoding" {
			t.Errorf("%q: Vary = %v, want one Accept-Encoding", header, got)
		}
	}
}

func TestCompressionSkipsIneligibleResponses(t *testing.T) {
	t.Parallel()

	long := pageBody()
	cases := []struct {
		name    string
		method  string
		handler stargo.Handler
		want    string
	}{
		{
			name:   "small body",
			method: http.MethodGet,
			handler: func(c *stargo.Ctx) error {
				return c.HTML("<p>small</p>")
			},
		},
		{
			name:   "head",
			method: http.MethodHead,
			handler: func(c *stargo.Ctx) error {
				return c.HTML(long)
			},
		},
		{
			name:   "no content",
			method: http.MethodGet,
			handler: func(c *stargo.Ctx) error {
				return c.NoContent()
			},
		},
		{
			name:   "already encoded",
			method: http.MethodGet,
			handler: func(c *stargo.Ctx) error {
				c.W.Header().Set("Content-Encoding", "gzip")
				return c.HTML(long)
			},
			want: "gzip",
		},
		{
			name:   "no transform",
			method: http.MethodGet,
			handler: func(c *stargo.Ctx) error {
				c.W.Header().Set("Cache-Control", "no-transform")
				return c.HTML(long)
			},
		},
		{
			name:   "partial content",
			method: http.MethodGet,
			handler: func(c *stargo.Ctx) error {
				c.W.Header().Set("Content-Type", "text/html; charset=utf-8")
				c.W.WriteHeader(http.StatusPartialContent)
				_, err := c.W.Write([]byte(long))
				return err
			},
		},
		{
			name:   "disallowed type",
			method: http.MethodGet,
			handler: func(c *stargo.Ctx) error {
				c.W.Header().Set("Content-Type", "application/octet-stream")
				c.W.WriteHeader(http.StatusOK)
				_, err := c.W.Write([]byte(long))
				return err
			},
		},
	}
	for _, test := range cases {
		request := httptest.NewRequest(test.method, "/", nil)
		request.Header.Set("Accept-Encoding", "br")
		recorder := serveCompressedRequest(t, test.method, test.handler, request)
		if got := recorder.Header().Get("Content-Encoding"); got != test.want {
			t.Errorf("%s: Content-Encoding = %q, want %q", test.name, got, test.want)
		}
	}
}

func TestCompressionEarlyFlushStaysIdentity(t *testing.T) {
	t.Parallel()

	recorder := serveCompressed(t, func(c *stargo.Ctx) error {
		c.W.Header().Set("Content-Type", "text/plain; charset=utf-8")
		if _, err := c.W.Write([]byte("first")); err != nil {
			return err
		}
		c.W.(http.Flusher).Flush()
		_, err := c.W.Write([]byte(strings.Repeat("later", 500)))
		return err
	})

	if got := recorder.Header().Get("Content-Encoding"); got != "" {
		t.Fatalf("Content-Encoding = %q, want identity", got)
	}
	if !strings.HasPrefix(recorder.Body.String(), "first") {
		t.Fatalf("body = %q", recorder.Body.String())
	}
}

func TestCompressionFlushAfterCompressionStarted(t *testing.T) {
	t.Parallel()

	body := pageBody()
	recorder := serveCompressed(t, func(c *stargo.Ctx) error {
		c.W.Header().Set("Content-Type", "text/plain; charset=utf-8")
		if _, err := c.W.Write([]byte(body)); err != nil {
			return err
		}
		c.W.(http.Flusher).Flush()
		_, err := c.W.Write([]byte("tail"))
		return err
	}, stargo.CompressionMinSize(16))

	encodingName := recorder.Header().Get("Content-Encoding")
	if encodingName != "gzip" {
		t.Fatalf("Content-Encoding = %q, want gzip", encodingName)
	}
	if got := decodeBody(t, encodingName, recorder.Body.Bytes()); got != body+"tail" {
		t.Fatalf("decoded body differs")
	}
}

func TestCompressionCustomAllowlist(t *testing.T) {
	t.Parallel()

	octets := func(c *stargo.Ctx) error {
		c.W.Header().Set("Content-Type", "application/octet-stream")
		c.W.WriteHeader(http.StatusOK)
		_, err := c.W.Write([]byte(pageBody()))
		return err
	}

	request := httptest.NewRequest(http.MethodGet, "/", nil)
	request.Header.Set("Accept-Encoding", "gzip")
	recorder := serveCompressedRequest(t, http.MethodGet, octets, request, stargo.CompressionTypes("application/octet-stream"))
	if got := recorder.Header().Get("Content-Encoding"); got != "gzip" {
		t.Fatalf("octet-stream Content-Encoding = %q, want gzip", got)
	}

	request = httptest.NewRequest(http.MethodGet, "/", nil)
	request.Header.Set("Accept-Encoding", "gzip")
	recorder = serveCompressedRequest(t, http.MethodGet, func(c *stargo.Ctx) error {
		return c.HTML(pageBody())
	}, request, stargo.CompressionTypes("application/octet-stream"))
	if got := recorder.Header().Get("Content-Encoding"); got != "" {
		t.Fatalf("HTML Content-Encoding = %q, want identity", got)
	}
}

func TestCompressionVaryNotDuplicated(t *testing.T) {
	t.Parallel()

	recorder := serveCompressed(t, func(c *stargo.Ctx) error {
		c.W.Header().Set("Vary", "Accept-Encoding")
		return c.HTML(pageBody())
	})
	values := recorder.Header().Values("Vary")
	if len(values) != 1 || values[0] != "Accept-Encoding" {
		t.Fatalf("Vary = %v", values)
	}
}

func TestCompressionInvalidLevelUsesDefault(t *testing.T) {
	t.Parallel()

	request := httptest.NewRequest(http.MethodGet, "/", nil)
	request.Header.Set("Accept-Encoding", "gzip")
	recorder := serveCompressedRequest(t, http.MethodGet, func(c *stargo.Ctx) error {
		return c.HTML(pageBody())
	}, request, stargo.CompressionGzipLevel(99))
	if got := decodeBody(t, "gzip", recorder.Body.Bytes()); got != pageBody() {
		t.Fatal("gzip body is not decodable with the default level")
	}
}

func TestCompressionEnvironment(t *testing.T) {
	t.Run("disables", func(t *testing.T) {
		t.Setenv("STARGO_COMPRESSION", "0")
		request := httptest.NewRequest(http.MethodGet, "/", nil)
		request.Header.Set("Accept-Encoding", "br")
		recorder := serveCompressedRequest(t, http.MethodGet, func(c *stargo.Ctx) error {
			return c.HTML(pageBody())
		}, request)
		if got := recorder.Header().Get("Content-Encoding"); got != "" {
			t.Fatalf("Content-Encoding = %q, want identity", got)
		}
	})

	t.Run("explicit enable wins", func(t *testing.T) {
		t.Setenv("STARGO_COMPRESSION", "0")
		request := httptest.NewRequest(http.MethodGet, "/", nil)
		request.Header.Set("Accept-Encoding", "br")
		recorder := serveCompressedRequest(t, http.MethodGet, func(c *stargo.Ctx) error {
			return c.HTML(pageBody())
		}, request, stargo.CompressionEnabled(true))
		if got := recorder.Header().Get("Content-Encoding"); got != "br" {
			t.Fatalf("Content-Encoding = %q, want br", got)
		}
	})

	t.Run("minimum size", func(t *testing.T) {
		t.Setenv("STARGO_COMPRESSION_MIN_SIZE", "10000")
		request := httptest.NewRequest(http.MethodGet, "/", nil)
		request.Header.Set("Accept-Encoding", "br")
		recorder := serveCompressedRequest(t, http.MethodGet, func(c *stargo.Ctx) error {
			return c.HTML(pageBody())
		}, request)
		if got := recorder.Header().Get("Content-Encoding"); got != "" {
			t.Fatalf("Content-Encoding = %q, want identity", got)
		}
	})
}

func TestCompressionPassesEventStream(t *testing.T) {
	t.Parallel()

	request := httptest.NewRequest(http.MethodGet, "/", nil)
	request.Header.Set("Accept-Encoding", "br")
	recorder := serveCompressedRequest(t, http.MethodGet, func(c *stargo.Ctx) error {
		stream, err := c.Stream()
		if err != nil {
			return err
		}
		if err := stream.PatchElements("<div>x</div>"); err != nil {
			return err
		}
		return stream.Close()
	}, request)

	if got := recorder.Header().Get("Content-Encoding"); got != "br" {
		t.Fatalf("Content-Encoding = %q, want a single br", got)
	}
	if got := recorder.Header().Values("Vary"); len(got) != 1 || got[0] != "Accept-Encoding" {
		t.Fatalf("Vary = %v", got)
	}
	if body := decodeBody(t, "br", recorder.Body.Bytes()); !strings.Contains(body, "event: datastar-patch-elements") {
		t.Fatalf("decoded stream body = %q", body)
	}
}
