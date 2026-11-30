package stargo

import (
	"bytes"
	"mime"
	"net/http"
	"os"
	"strconv"
	"strings"

	"github.com/klauspost/compress/zstd"
	"github.com/matbur/stargo/internal/compress"
	"github.com/matbur/stargo/internal/encoding"
)

// CompressionOption configures the whole-response compression middleware.
type CompressionOption func(*compressionConfig)

type compressionConfig struct {
	enabled       bool
	minSize       int
	types         []string
	gzipLevel     int
	brotliQuality int
	zstdLevel     zstd.EncoderLevel
	zstdWindow    int
}

// defaultCompressionTypes are the media types compressed when the handler does
// not replace the allowlist. text/event-stream is excluded separately.
var defaultCompressionTypes = []string{
	"text/*",
	"application/json",
	"application/javascript",
	"application/x-javascript",
	"application/xml",
	"application/xhtml+xml",
	"application/wasm",
	"image/svg+xml",
}

// supportedCompressionEncodings is ordered by server preference.
var supportedCompressionEncodings = []string{"br", "zstd", "gzip"}

// CompressionEnabled turns the middleware on or off. It takes precedence over
// STARGO_COMPRESSION.
func CompressionEnabled(on bool) CompressionOption {
	return func(c *compressionConfig) {
		c.enabled = on
	}
}

// CompressionMinSize sets the smallest body, in bytes, that the middleware
// compresses. Smaller bodies stay identity. It takes precedence over
// STARGO_COMPRESSION_MIN_SIZE.
func CompressionMinSize(bytes int) CompressionOption {
	return func(c *compressionConfig) {
		if bytes >= 0 {
			c.minSize = bytes
		}
	}
}

// CompressionTypes replaces the content-type allowlist. Each entry is an exact
// media type or a type with a trailing "/*" wildcard.
func CompressionTypes(types ...string) CompressionOption {
	return func(c *compressionConfig) {
		if types != nil {
			c.types = append([]string(nil), types...)
		}
	}
}

// CompressionGzipLevel sets the gzip level. Values outside the gzip range fall
// back to the default level.
func CompressionGzipLevel(level int) CompressionOption {
	return func(c *compressionConfig) {
		c.gzipLevel = level
	}
}

// CompressionBrotliQuality sets the brotli quality from 0 to 11. Values outside
// that range fall back to the default quality.
func CompressionBrotliQuality(quality int) CompressionOption {
	return func(c *compressionConfig) {
		c.brotliQuality = quality
	}
}

// CompressionZstdLevel sets the zstd level. Values are mapped to the nearest
// supported zstd level.
func CompressionZstdLevel(level int) CompressionOption {
	return func(c *compressionConfig) {
		c.zstdLevel = zstd.EncoderLevelFromZstd(level)
	}
}

// CompressionZstdWindow sets the zstd window size in bytes. Values below one
// fall back to the default window.
func CompressionZstdWindow(bytes int) CompressionOption {
	return func(c *compressionConfig) {
		c.zstdWindow = bytes
	}
}

// Compress returns middleware that compresses whole responses with brotli,
// zstd, or gzip when the client accepts one.
//
// The middleware buffers a response until the body reaches the minimum size,
// so it must be registered before middleware that buffers the final body, such
// as the debug inspector. Server-Sent Events already compress themselves and
// pass through unchanged.
//
// Compression is enabled once the middleware is registered. STARGO_COMPRESSION
// can turn it off, and STARGO_COMPRESSION_MIN_SIZE sets the minimum size when no
// explicit option overrides it.
func Compress(opts ...CompressionOption) Middleware {
	config := defaultCompressionConfig()
	for _, opt := range opts {
		if opt != nil {
			opt(&config)
		}
	}
	config = config.normalized()
	return func(next http.Handler) http.Handler {
		if !config.enabled {
			return next
		}
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.Method == http.MethodHead {
				next.ServeHTTP(w, r)
				return
			}
			writer := newCompressionWriter(w, r, config)
			next.ServeHTTP(writer, r)
			_ = writer.finish()
		})
	}
}

func defaultCompressionConfig() compressionConfig {
	config := compressionConfig{
		enabled:       true,
		minSize:       1024,
		types:         append([]string(nil), defaultCompressionTypes...),
		gzipLevel:     compress.Defaults().GzipLevel,
		brotliQuality: compress.Defaults().BrotliQuality,
		zstdLevel:     compress.Defaults().ZstdLevel,
		zstdWindow:    compress.Defaults().ZstdWindow,
	}
	if on, ok := compressionFromEnv(); ok {
		config.enabled = on
	}
	if size, ok := compressionMinSizeFromEnv(); ok {
		config.minSize = size
	}
	return config
}

func (c compressionConfig) normalized() compressionConfig {
	if c.minSize < 0 {
		c.minSize = 0
	}
	if c.types == nil {
		c.types = append([]string(nil), defaultCompressionTypes...)
	}
	options := compress.Options{
		GzipLevel:     c.gzipLevel,
		BrotliQuality: c.brotliQuality,
		ZstdLevel:     c.zstdLevel,
		ZstdWindow:    c.zstdWindow,
	}
	normalized := compress.Defaults()
	if options.GzipLevel >= -2 && options.GzipLevel <= 9 {
		normalized.GzipLevel = options.GzipLevel
	}
	if options.BrotliQuality >= 0 && options.BrotliQuality <= 11 {
		normalized.BrotliQuality = options.BrotliQuality
	}
	if options.ZstdWindow > 0 {
		normalized.ZstdWindow = options.ZstdWindow
	}
	normalized.ZstdLevel = options.ZstdLevel
	c.gzipLevel = normalized.GzipLevel
	c.brotliQuality = normalized.BrotliQuality
	c.zstdLevel = normalized.ZstdLevel
	c.zstdWindow = normalized.ZstdWindow
	return c
}

// compressionFromEnv maps STARGO_COMPRESSION to on, off, or the default.
func compressionFromEnv() (bool, bool) {
	switch strings.ToLower(strings.TrimSpace(os.Getenv("STARGO_COMPRESSION"))) {
	case "1", "true", "on":
		return true, true
	case "0", "false", "off":
		return false, true
	default:
		return false, false
	}
}

// compressionMinSizeFromEnv reads STARGO_COMPRESSION_MIN_SIZE.
func compressionMinSizeFromEnv() (int, bool) {
	value := strings.TrimSpace(os.Getenv("STARGO_COMPRESSION_MIN_SIZE"))
	if value == "" {
		return 0, false
	}
	size, err := strconv.Atoi(value)
	if err != nil || size < 0 {
		return 0, false
	}
	return size, true
}

// compressionWriter buffers a response until it can decide between identity
// and the negotiated encoding.
type compressionWriter struct {
	writer      http.ResponseWriter
	config      compressionConfig
	encoding    string
	status      int
	decided     bool
	passthrough bool
	body        bytes.Buffer
	encoder     compress.Writer
	err         error
}

func newCompressionWriter(w http.ResponseWriter, r *http.Request, config compressionConfig) *compressionWriter {
	encodingName := encoding.Select(r.Header.Get("Accept-Encoding"), supportedCompressionEncodings...)
	return &compressionWriter{
		writer:      w,
		config:      config,
		encoding:    encodingName,
		passthrough: encodingName == "",
	}
}

func (w *compressionWriter) Header() http.Header {
	return w.writer.Header()
}

func (w *compressionWriter) WriteHeader(status int) {
	if w.status != 0 {
		return
	}
	if status != http.StatusSwitchingProtocols && status >= 100 && status < 200 {
		w.writer.WriteHeader(status)
		return
	}
	if w.passthrough || !w.eligible(status) {
		w.passthrough = true
		w.status = status
		w.writer.WriteHeader(status)
		return
	}
	w.status = status
}

func (w *compressionWriter) Write(body []byte) (int, error) {
	if w.err != nil {
		return 0, w.err
	}
	if w.status == 0 {
		w.WriteHeader(http.StatusOK)
	}
	if w.passthrough {
		return w.writer.Write(body)
	}
	if w.decided {
		return w.writeDecided(body)
	}
	n, _ := w.body.Write(body)
	if w.body.Len() > 0 && w.body.Len() >= w.config.minSize {
		if err := w.start(); err != nil {
			w.err = err
			return 0, err
		}
	}
	return n, nil
}

// Flush satisfies http.Flusher.
func (w *compressionWriter) Flush() {
	_ = w.FlushError()
}

// FlushError commits an identity response below the minimum size and otherwise
// flushes the active encoder.
func (w *compressionWriter) FlushError() error {
	if w.err != nil {
		return w.err
	}
	if w.status == 0 {
		w.WriteHeader(http.StatusOK)
	}
	if w.passthrough {
		return http.NewResponseController(w.writer).Flush()
	}
	if !w.decided {
		if w.body.Len() > 0 && w.body.Len() >= w.config.minSize && w.eligible(w.status) {
			if err := w.start(); err != nil {
				w.err = err
				return err
			}
		} else {
			w.writeIdentity()
		}
	}
	if w.encoder != nil {
		if err := w.encoder.Flush(); err != nil {
			w.err = err
			return err
		}
	}
	return http.NewResponseController(w.writer).Flush()
}

// Unwrap exposes the underlying writer once the response is committed or in
// pass-through mode, so a controller call cannot commit a buffered response.
func (w *compressionWriter) Unwrap() http.ResponseWriter {
	if !w.passthrough && !w.decided {
		return nil
	}
	return w.writer
}

// finish writes the buffered response and closes the encoder.
func (w *compressionWriter) finish() error {
	if w.passthrough {
		return nil
	}
	if w.status == 0 {
		w.status = http.StatusOK
	}
	if !w.decided {
		if w.body.Len() > 0 && w.body.Len() >= w.config.minSize && w.eligible(w.status) {
			if err := w.start(); err != nil {
				return err
			}
		} else {
			w.writeIdentity()
		}
	}
	if w.encoder != nil {
		return w.encoder.Close()
	}
	return nil
}

// eligible reports whether the current header set and status allow compression.
func (w *compressionWriter) eligible(status int) bool {
	if status >= 100 && status < 200 {
		return false
	}
	switch status {
	case http.StatusNoContent, http.StatusPartialContent, http.StatusNotModified:
		return false
	}
	header := w.Header()
	if header.Get("Content-Encoding") != "" {
		return false
	}
	if compress.HasDirective(header.Get("Cache-Control"), "no-transform") {
		return false
	}
	return compressibleType(header.Get("Content-Type"), w.config.types)
}

func (w *compressionWriter) start() error {
	w.decided = true
	encoder, err := compress.New(w.encoding, w.writer, compress.Options{
		GzipLevel:     w.config.gzipLevel,
		BrotliQuality: w.config.brotliQuality,
		ZstdLevel:     w.config.zstdLevel,
		ZstdWindow:    w.config.zstdWindow,
	})
	if err != nil || encoder == nil {
		w.writeIdentity()
		return nil
	}
	w.encoder = encoder
	header := w.Header()
	header.Set("Content-Encoding", w.encoding)
	compress.AddVary(header)
	header.Del("Content-Length")
	w.writer.WriteHeader(w.status)
	if _, err := w.body.WriteTo(encoder); err != nil {
		return err
	}
	return nil
}

func (w *compressionWriter) writeIdentity() {
	w.decided = true
	w.writer.WriteHeader(w.status)
	_, _ = w.body.WriteTo(w.writer)
}

func (w *compressionWriter) writeDecided(body []byte) (int, error) {
	if w.encoder != nil {
		return w.encoder.Write(body)
	}
	return w.writer.Write(body)
}

// compressibleType reports whether mediaType is inside the allowlist.
func compressibleType(contentType string, types []string) bool {
	mediaType, _, err := mime.ParseMediaType(contentType)
	if err != nil {
		mediaType = strings.ToLower(strings.TrimSpace(strings.Split(contentType, ";")[0]))
	}
	if mediaType == "" || mediaType == "text/event-stream" {
		return false
	}
	for _, pattern := range types {
		pattern = strings.ToLower(strings.TrimSpace(pattern))
		if pattern == mediaType {
			return true
		}
		if strings.HasSuffix(pattern, "/*") && strings.HasPrefix(mediaType, strings.TrimSuffix(pattern, "*")) {
			return true
		}
	}
	return false
}
