package sse

import (
	"net/http"
	"strings"

	"github.com/matbur/stargo/internal/compress"
	"github.com/matbur/stargo/internal/encoding"
)

// supportedEncodings is ordered by server preference.
var supportedEncodings = []string{"br", "zstd", "gzip"}

// WithRequest supplies the request that opened the stream. The stream uses its
// Accept-Encoding header to negotiate brotli, zstd, or gzip compression.
//
// Ctx.Stream passes the request automatically. Direct sse.New callers opt in
// by passing it; without a request the stream stays uncompressed.
func WithRequest(r *http.Request) StreamOption {
	return func(s *Stream) {
		if r != nil {
			s.request = r
		}
	}
}

// selectEncoding returns the preferred accepted encoding, or "" for identity.
func selectEncoding(header string) string {
	return encoding.Select(header, supportedEncodings...)
}

// hasDirective reports whether a comma-separated header contains the directive.
func hasDirective(value, directive string) bool {
	return compress.HasDirective(value, directive)
}

// ensureNoCache preserves existing cache directives and adds no-cache.
func ensureNoCache(header http.Header) {
	if hasDirective(header.Get("Cache-Control"), "no-cache") {
		return
	}
	if current := strings.TrimSpace(header.Get("Cache-Control")); current != "" {
		header.Set("Cache-Control", current+", no-cache")
		return
	}
	header.Set("Cache-Control", "no-cache")
}
