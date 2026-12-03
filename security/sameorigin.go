package security

import (
	"io"
	"net"
	"net/http"
	"net/url"
	"strings"

	"github.com/matbur/stargo/redirect"
)

// SameOriginOption configures SameOrigin.
type SameOriginOption func(*sameOriginConfig)

type sameOriginConfig struct {
	allowSameSite bool
	trusted       []string
	exempt        []string
}

// WithAllowSameSite accepts Sec-Fetch-Site: same-site in addition to
// same-origin and none. It is off by default because same-site includes every
// sibling subdomain.
func WithAllowSameSite() SameOriginOption {
	return func(config *sameOriginConfig) {
		config.allowSameSite = true
	}
}

// WithTrustedOrigins accepts cross-origin requests whose Origin exactly matches
// one of origins. An origin must be http(s)://host[:port] with no path, query,
// fragment, or userinfo. SameOrigin panics on an invalid origin.
func WithTrustedOrigins(origins ...string) SameOriginOption {
	return func(config *sameOriginConfig) {
		config.trusted = append(config.trusted, origins...)
	}
}

// WithExemptPaths skips the check for requests under each path prefix. A prefix
// must start with "/" and matches on a path boundary, so "/hooks" covers
// "/hooks" and "/hooks/github" but not "/hooksx". The prefix is compared with
// the raw escaped path, so "/hooks%2Fx" is not exempt through decoding.
func WithExemptPaths(paths ...string) SameOriginOption {
	return func(config *sameOriginConfig) {
		config.exempt = append(config.exempt, paths...)
	}
}

// SameOrigin returns middleware that rejects a state-changing request whose
// browser headers show it came from another origin.
//
// GET, HEAD, OPTIONS, and TRACE pass. For other methods:
//
//   - Sec-Fetch-Site same-origin and none pass; same-site passes only with
//     WithAllowSameSite; every other value is cross-origin.
//   - Without Sec-Fetch-Site, an Origin authority must equal the Host authority
//     after lowercasing and stripping ports 80 and 443. null or an invalid
//     origin is cross-origin.
//   - Without either header the request passes. A non-browser client such as
//     curl or a server webhook carries no user cookies to misuse.
//
// A cross-origin request passes only when its Origin exactly matches a trusted
// origin. A rejected request receives 403 and the next handler does not run.
//
// This gate is not a replacement for csrf on browsers that send neither header;
// both may run together.
func SameOrigin(opts ...SameOriginOption) func(http.Handler) http.Handler {
	config := sameOriginConfig{}
	for _, opt := range opts {
		if opt != nil {
			opt(&config)
		}
	}

	trusted := make(map[string]struct{}, len(config.trusted))
	for _, value := range config.trusted {
		origin, ok := parseOrigin(value)
		if !ok {
			panic("security: trusted origin must be http(s)://host[:port] with no path")
		}
		trusted[origin.String()] = struct{}{}
	}

	exempt := make([]string, 0, len(config.exempt))
	for _, prefix := range config.exempt {
		if !strings.HasPrefix(prefix, "/") {
			panic("security: exempt path must start with '/'")
		}
		normalized, err := redirect.Normalize(prefix)
		if err != nil {
			panic("security: invalid exempt path: " + err.Error())
		}
		exempt = append(exempt, strings.TrimRight(normalized, "/"))
	}

	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if blocked(r, config.allowSameSite, trusted, exempt) {
				w.Header().Set("Content-Type", "text/plain; charset=utf-8")
				w.WriteHeader(http.StatusForbidden)
				_, _ = io.WriteString(w, "Cross-origin request blocked")
				return
			}
			next.ServeHTTP(w, r)
		})
	}
}

func blocked(r *http.Request, allowSameSite bool, trusted map[string]struct{}, exempt []string) bool {
	if safeMethod(r.Method) {
		return false
	}
	if exemptPath(r.URL.EscapedPath(), exempt) {
		return false
	}

	fetchSites := r.Header.Values("Sec-Fetch-Site")
	if len(fetchSites) > 0 {
		switch strings.ToLower(strings.TrimSpace(fetchSites[0])) {
		case "same-origin", "none":
			return false
		case "same-site":
			if allowSameSite {
				return false
			}
		}
		return !trustedRequest(r, trusted)
	}

	origins := r.Header.Values("Origin")
	if len(origins) == 0 {
		return false
	}
	origin, ok := parseOrigin(origins[0])
	if !ok {
		return true
	}
	if origin.authority == hostAuthority(r.Host) {
		return false
	}
	_, ok = trusted[origin.String()]
	return !ok
}

func safeMethod(method string) bool {
	switch method {
	case http.MethodGet, http.MethodHead, http.MethodOptions, http.MethodTrace:
		return true
	default:
		return false
	}
}

func exemptPath(raw string, prefixes []string) bool {
	for _, prefix := range prefixes {
		if prefix == "" || raw == prefix || strings.HasPrefix(raw, prefix+"/") {
			return true
		}
	}
	return false
}

func trustedRequest(r *http.Request, trusted map[string]struct{}) bool {
	origins := r.Header.Values("Origin")
	if len(origins) == 0 {
		return false
	}
	origin, ok := parseOrigin(origins[0])
	if !ok {
		return false
	}
	_, ok = trusted[origin.String()]
	return ok
}

type origin struct {
	scheme    string
	authority string
}

func (o origin) String() string {
	return o.scheme + "://" + o.authority
}

func parseOrigin(value string) (origin, bool) {
	value = strings.TrimSpace(value)
	parsed, err := url.Parse(value)
	if err != nil || parsed.Host == "" || parsed.User != nil {
		return origin{}, false
	}
	if parsed.Path != "" || parsed.RawQuery != "" || parsed.Fragment != "" {
		return origin{}, false
	}
	scheme := strings.ToLower(parsed.Scheme)
	if scheme != "http" && scheme != "https" {
		return origin{}, false
	}
	authority := hostAuthority(parsed.Host)
	if authority == "" {
		return origin{}, false
	}
	return origin{scheme: scheme, authority: authority}, true
}

func hostAuthority(host string) string {
	host = strings.ToLower(strings.TrimSpace(host))
	if host == "" {
		return ""
	}
	parsedHost, port, err := net.SplitHostPort(host)
	if err != nil {
		return host
	}
	if port == "" || port == "80" || port == "443" {
		return parsedHost
	}
	return net.JoinHostPort(parsedHost, port)
}
