package security

import (
	"net/http"
	"strconv"
	"time"
)

// HeaderOption configures Headers.
type HeaderOption func(*headerConfig)

type headerConfig struct {
	frame    string
	referrer string
	hsts     time.Duration
	hstsSet  bool
}

// WithFrameOptions sets the X-Frame-Options value. The default is "DENY". Pass
// an empty string to omit the header. Any other value must be "DENY" or
// "SAMEORIGIN"; Headers panics otherwise.
func WithFrameOptions(value string) HeaderOption {
	return func(config *headerConfig) {
		config.frame = value
	}
}

// WithReferrerPolicy sets the Referrer-Policy value. The default is
// "strict-origin-when-cross-origin". Pass an empty string to omit the header.
func WithReferrerPolicy(value string) HeaderOption {
	return func(config *headerConfig) {
		config.referrer = value
	}
}

// WithHSTS enables Strict-Transport-Security with max-age from maxAge and
// includeSubDomains. A negative duration panics. Use it only when the site is
// served over HTTPS. Without this option the header is absent.
func WithHSTS(maxAge time.Duration) HeaderOption {
	return func(config *headerConfig) {
		config.hsts = maxAge
		config.hstsSet = true
	}
}

// Headers returns middleware that sets baseline security response headers
// before the next handler runs, so a handler may override them deliberately.
//
// X-Content-Type-Options is always "nosniff". X-Frame-Options defaults to
// "DENY" and Referrer-Policy to "strict-origin-when-cross-origin". HSTS is
// opt-in through WithHSTS. Invalid options panic because a security
// configuration error must not start a server that silently omits protection.
func Headers(opts ...HeaderOption) func(http.Handler) http.Handler {
	config := headerConfig{
		frame:    "DENY",
		referrer: "strict-origin-when-cross-origin",
	}
	for _, opt := range opts {
		if opt != nil {
			opt(&config)
		}
	}
	if config.frame != "" && config.frame != "DENY" && config.frame != "SAMEORIGIN" {
		panic("security: frame options must be DENY, SAMEORIGIN, or empty")
	}
	if hasControl(config.frame) || hasControl(config.referrer) {
		panic("security: header value must not contain control characters")
	}
	if config.hstsSet && config.hsts < 0 {
		panic("security: HSTS max age must not be negative")
	}

	hsts := ""
	if config.hstsSet {
		hsts = "max-age=" + strconv.FormatInt(int64(config.hsts/time.Second), 10) + "; includeSubDomains"
	}

	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			header := w.Header()
			header.Set("X-Content-Type-Options", "nosniff")
			if config.frame != "" {
				header.Set("X-Frame-Options", config.frame)
			}
			if config.referrer != "" {
				header.Set("Referrer-Policy", config.referrer)
			}
			if config.hstsSet {
				header.Set("Strict-Transport-Security", hsts)
			}
			next.ServeHTTP(w, r)
		})
	}
}

func hasControl(value string) bool {
	for i := 0; i < len(value); i++ {
		if value[i] < 0x20 || value[i] == 0x7f {
			return true
		}
	}
	return false
}
