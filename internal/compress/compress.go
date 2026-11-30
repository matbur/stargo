// Package compress builds response encoders and shares the encoding header
// helpers used by whole responses and streams.
package compress

import (
	"compress/gzip"
	"io"
	"net/http"
	"strings"

	"github.com/andybalholm/brotli"
	"github.com/klauspost/compress/zstd"
)

// Writer is an encoder that writes a compressed body.
type Writer interface {
	io.Writer
	Flush() error
	Close() error
}

// Options configures encoder construction.
//
// Every field is explicit; use Defaults for the framework defaults.
type Options struct {
	GzipLevel     int
	BrotliQuality int
	ZstdLevel     zstd.EncoderLevel
	ZstdWindow    int
}

// Defaults returns the framework encoder settings: gzip and brotli default
// levels, zstd's fastest level, and a one mebibyte zstd window.
func Defaults() Options {
	return Options{
		GzipLevel:     gzip.DefaultCompression,
		BrotliQuality: brotli.DefaultCompression,
		ZstdLevel:     zstd.SpeedFastest,
		ZstdWindow:    1 << 20,
	}
}

// New returns an encoder for name, or nil for an unknown or identity encoding.
func New(name string, w io.Writer, opts Options) (Writer, error) {
	opts = opts.normalized()
	switch name {
	case "br":
		return brotli.NewWriterLevel(w, opts.BrotliQuality), nil
	case "zstd":
		return zstd.NewWriter(w,
			zstd.WithEncoderConcurrency(1),
			zstd.WithEncoderLevel(opts.ZstdLevel),
			zstd.WithWindowSize(opts.ZstdWindow),
		)
	case "gzip":
		return gzip.NewWriterLevel(w, opts.GzipLevel)
	default:
		return nil, nil
	}
}

// normalized clamps levels that an encoder would reject and restores the
// default window.
func (o Options) normalized() Options {
	if o.GzipLevel < gzip.HuffmanOnly || o.GzipLevel > gzip.BestCompression {
		o.GzipLevel = gzip.DefaultCompression
	}
	if o.BrotliQuality < brotli.BestSpeed || o.BrotliQuality > brotli.BestCompression {
		o.BrotliQuality = brotli.DefaultCompression
	}
	if o.ZstdWindow <= 0 {
		o.ZstdWindow = 1 << 20
	}
	return o
}

// AddVary adds Accept-Encoding to the response Vary header once.
func AddVary(header http.Header) {
	for _, value := range header.Values("Vary") {
		for _, token := range strings.Split(value, ",") {
			if strings.EqualFold(strings.TrimSpace(token), "Accept-Encoding") {
				return
			}
		}
	}
	header.Add("Vary", "Accept-Encoding")
}

// HasDirective reports whether a comma-separated header contains the directive.
func HasDirective(value, directive string) bool {
	for _, token := range strings.Split(value, ",") {
		name, _, _ := strings.Cut(token, "=")
		if strings.EqualFold(strings.TrimSpace(name), directive) {
			return true
		}
	}
	return false
}
