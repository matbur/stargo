package debug

import (
	"bytes"
	"net/http"
	"os"
	"strings"
	"time"

	"github.com/matbur/stargo"
	"github.com/matbur/stargo/trace"
)

// Option configures an Inspector.
type Option func(*config)

type config struct {
	enabled    bool
	enabledSet bool
	routes     func() []stargo.RouteInfo
	relay      func() []string
}

// Enabled turns the inspector on or off. It takes precedence over the
// STARGO_DEBUG environment variable.
func Enabled(on bool) Option {
	return func(c *config) {
		c.enabled = on
		c.enabledSet = true
	}
}

// WithRoutes supplies the route inventory shown in the overlay.
func WithRoutes(routes func() []stargo.RouteInfo) Option {
	return func(c *config) {
		c.routes = routes
	}
}

// WithRelay supplies the active relay subscription patterns shown in the
// overlay.
func WithRelay(subjects func() []string) Option {
	return func(c *config) {
		c.relay = subjects
	}
}

// FromEnv reports whether STARGO_DEBUG enables the inspector. Only "1" and
// "true", case-insensitive and trimmed, count as enabled.
func FromEnv() bool {
	switch strings.ToLower(strings.TrimSpace(os.Getenv("STARGO_DEBUG"))) {
	case "1", "true":
		return true
	default:
		return false
	}
}

// Inspector injects the debug overlay into HTML responses.
type Inspector struct {
	enabled bool
	routes  func() []stargo.RouteInfo
	relay   func() []string
}

// New returns an inspector. It is disabled unless Enabled(true) or STARGO_DEBUG
// says otherwise.
func New(opts ...Option) *Inspector {
	var config config
	for _, opt := range opts {
		opt(&config)
	}
	if !config.enabledSet {
		config.enabled = FromEnv()
	}
	return &Inspector{
		enabled: config.enabled,
		routes:  config.routes,
		relay:   config.relay,
	}
}

// Middleware injects the overlay into complete HTML responses. When the
// inspector is disabled or nil it returns next unchanged.
func (i *Inspector) Middleware(next http.Handler) http.Handler {
	if i == nil || !i.enabled {
		return next
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		started := time.Now()
		recorder := &bufferWriter{
			ResponseWriter: w,
			noBuffer:       r.Method == http.MethodHead,
		}
		next.ServeHTTP(recorder, r)

		if !recorder.buffered {
			return
		}
		info := overlayInfo{
			Method:   r.Method,
			Path:     r.URL.Path,
			Route:    r.Pattern,
			Status:   recorder.status,
			Duration: time.Since(started),
		}
		if span := trace.SpanFromContext(r.Context()); span != nil {
			info.TraceID = span.TraceID().String()
			info.SpanID = span.ID().String()
		}
		if i.routes != nil {
			info.Routes = i.routes()
		}
		if i.relay != nil {
			info.Subjects = i.relay()
		}

		header := recorder.Header()
		header.Del("Content-Length")
		recorder.ResponseWriter.WriteHeader(recorder.status)
		_, _ = recorder.ResponseWriter.Write(inject(recorder.body.Bytes(), renderOverlay(info)))
	})
}

// bufferWriter holds a complete HTML response so the overlay can be appended.
// Other responses pass straight through.
type bufferWriter struct {
	http.ResponseWriter
	status   int
	noBuffer bool
	buffered bool
	body     bytes.Buffer
}

func (w *bufferWriter) WriteHeader(status int) {
	if w.status != 0 {
		return
	}
	w.status = status
	if !w.noBuffer && status == http.StatusOK && w.html() {
		w.buffered = true
		return
	}
	w.ResponseWriter.WriteHeader(status)
}

func (w *bufferWriter) Write(body []byte) (int, error) {
	if w.status == 0 {
		w.WriteHeader(http.StatusOK)
	}
	if w.buffered {
		return w.body.Write(body)
	}
	return w.ResponseWriter.Write(body)
}

// Flush forwards in pass-through mode. A buffered HTML response is written
// after the handler returns, so there is nothing to flush yet.
func (w *bufferWriter) Flush() {
	if w.buffered {
		return
	}
	http.NewResponseController(w.ResponseWriter).Flush()
}

// Unwrap exposes the underlying writer only in pass-through mode, so a
// controller call cannot commit a half-written buffered response.
func (w *bufferWriter) Unwrap() http.ResponseWriter {
	if w.buffered {
		return nil
	}
	return w.ResponseWriter
}

func (w *bufferWriter) html() bool {
	contentType := strings.ToLower(w.Header().Get("Content-Type"))
	if !strings.HasPrefix(contentType, "text/html") {
		return false
	}
	if w.Header().Get("Content-Encoding") != "" {
		return false
	}
	return true
}

// inject inserts overlay before the last closing body tag, or appends it when
// the document has none.
func inject(body, overlay []byte) []byte {
	closing := []byte("</body>")
	if index := bytes.LastIndex(bytes.ToLower(body), closing); index >= 0 {
		out := make([]byte, 0, len(body)+len(overlay))
		out = append(out, body[:index]...)
		out = append(out, overlay...)
		out = append(out, body[index:]...)
		return out
	}
	out := make([]byte, 0, len(body)+len(overlay))
	out = append(out, body...)
	out = append(out, overlay...)
	return out
}
