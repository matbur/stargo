package route

import (
	"net/url"
	"strconv"
	"strings"
	"unicode"
)

// Route is an immutable HTTP route handle.
//
// The zero value is invalid: declare routes with Get, Post, Put, Delete, Any,
// or New. Because all fields are unexported and hold only strings, two handles
// with the same method, host, and path compare equal.
type Route struct {
	method  string
	host    string
	path    string
	pattern string
}

// Get declares a route matching GET requests on path.
func Get(path string) Route { return New("GET", path) }

// Post declares a route matching POST requests on path.
func Post(path string) Route { return New("POST", path) }

// Put declares a route matching PUT requests on path.
func Put(path string) Route { return New("PUT", path) }

// Delete declares a route matching DELETE requests on path.
func Delete(path string) Route { return New("DELETE", path) }

// Any declares a route matching every method on path.
func Any(path string) Route { return New("", path) }

// New declares a route for an explicit method.
//
// The target is a path such as "/rooms/{id}" or a host-qualified target such
// as "//{tenant}.example.com/rooms/{id}". A host is a dot-separated sequence
// of exact labels, {name} labels, and one terminal {name...} label. Exact host
// labels are lowercased.
//
// The method is uppercased; an empty method matches every method. Construction
// panics on invalid input, because a route is a programmer-authored constant
// and a bad one must not start a server.
func New(method, target string) Route {
	method = strings.ToUpper(strings.TrimSpace(method))
	if strings.ContainsAny(method, " \t\r\n") {
		panic("route: method must be a single HTTP token")
	}
	host, path, ok := splitTarget(target)
	if !ok {
		panic("route: path must start with '/'")
	}
	if !strings.HasPrefix(path, "/") {
		panic("route: path must start with '/'")
	}
	if strings.ContainsAny(path, " \t\r\n") {
		panic("route: path must not contain a method or whitespace")
	}
	if strings.ContainsAny(path, "?#") {
		panic("route: path must not contain a query or fragment")
	}

	path = normalizePath(path)

	// Validate placeholders once, at construction. URL building re-parses the
	// templates from their canonical form.
	seen := make(map[string]struct{})
	hostSegments := parseHostSegments(host, seen)
	parsePathSegments(path, seen)

	host = joinHostSegments(hostSegments)
	pattern := path
	if host != "" {
		pattern = "//" + host + path
	}
	if method != "" {
		pattern = method + " " + pattern
	}
	return Route{method: method, host: host, path: path, pattern: pattern}
}

// splitTarget splits "/path" or "//host/path" into host and path.
func splitTarget(target string) (host, path string, ok bool) {
	if target == "" {
		panic("route: path is required")
	}
	if !strings.HasPrefix(target, "/") {
		return "", "", false
	}
	if !strings.HasPrefix(target, "//") {
		return "", target, true
	}

	rest := target[2:]
	slash := strings.IndexByte(rest, '/')
	if slash < 0 {
		host, path = rest, "/"
	} else {
		host, path = rest[:slash], rest[slash:]
	}
	if host == "" {
		panic("route: host must not be empty")
	}
	return host, path, true
}

// Method returns the HTTP method, or an empty string when the route matches
// every method.
func (r Route) Method() string { return r.method }

// Host returns the host template, or an empty string for a hostless route.
func (r Route) Host() string { return r.host }

// Target returns the path, or "//host/path" for a host-qualified route.
func (r Route) Target() string {
	if r.host == "" {
		return r.path
	}
	return "//" + r.host + r.path
}

// Path returns the path template.
func (r Route) Path() string { return r.path }

// Pattern returns the combined pattern used for registration and span names.
func (r Route) Pattern() string { return r.pattern }

// HasParams reports whether the host or path template contains placeholders.
func (r Route) HasParams() bool {
	for _, segment := range r.allSegments() {
		if segment.name != "" {
			return true
		}
	}
	return false
}

// Href builds a URL by substituting values for the host placeholders in order,
// then the path placeholders in order.
//
// Each value is percent-encoded so it cannot change the host or path structure.
// Href panics when the number of values does not match the number of
// placeholders, or when a static route receives values; both are programmer
// errors.
func (r Route) Href(values ...string) string {
	return r.URL(values...).String()
}

// HrefNamed builds a URL from alternating placeholder names and values.
//
// Every host and path placeholder must appear exactly once. HrefNamed panics on
// an odd argument count, an unknown name, a duplicate name, or a missing value;
// all are programmer errors.
func (r Route) HrefNamed(pairs ...string) string {
	return r.URLNamed(pairs...).String()
}

// URL starts a URL builder with path values substituted.
//
// Query parameters and a fragment are added with the builder's methods.
func (r Route) URL(values ...string) *URL {
	params := r.paramCount()
	if len(values) != params {
		panic("route: expected " + strconv.Itoa(params) + " values, got " + strconv.Itoa(len(values)))
	}

	next := 0
	return r.buildURL(func(segment segment) string {
		value := values[next]
		next++
		return escapeValue(value, segment)
	})
}

// URLNamed starts a URL builder with named values substituted.
//
// Arguments alternate name and value. Query parameters and a fragment are
// added with the builder's methods.
func (r Route) URLNamed(pairs ...string) *URL {
	if len(pairs)%2 != 0 {
		panic("route: named values must be name/value pairs")
	}

	values := make(map[string]string, len(pairs)/2)
	for i := 0; i < len(pairs); i += 2 {
		name := pairs[i]
		if _, ok := values[name]; ok {
			panic("route: duplicate named value " + name)
		}
		values[name] = pairs[i+1]
	}

	declared := make(map[string]struct{})
	for _, segment := range r.allSegments() {
		if segment.name == "" {
			continue
		}
		declared[segment.name] = struct{}{}
	}
	for name := range values {
		if _, ok := declared[name]; !ok {
			panic("route: unknown named value " + name)
		}
	}

	return r.buildURL(func(segment segment) string {
		value, ok := values[segment.name]
		if !ok {
			panic("route: missing named value " + segment.name)
		}
		return escapeValue(value, segment)
	})
}

// HostMatches reports whether host matches the route's host template, ignoring
// case and a trailing dot, and returns the matched placeholder values. A
// hostless route matches every host.
func (r Route) HostMatches(host string) (map[string]string, bool) {
	if r.host == "" {
		return nil, true
	}
	segments := parseHostSegments(r.host, make(map[string]struct{}))
	return matchHost(segments, normalizeHost(host))
}

// HostPrecedence returns a value that ranks host templates: a larger value is
// more specific when two templates match the same host. Exact labels dominate,
// then parameterized labels; a catch-all label is always less specific.
func (r Route) HostPrecedence() int {
	exact, wildcard, catchall := 0, 0, 0
	for _, segment := range parseHostSegments(r.host, make(map[string]struct{})) {
		switch {
		case segment.name == "":
			exact++
		case segment.catchall:
			catchall++
		default:
			wildcard++
		}
	}
	score := exact*100 + wildcard*10
	if catchall > 0 {
		score -= 1000
	}
	return score
}

// URL is an immutable URL builder for one route handle.
type URL struct {
	path     string
	query    url.Values
	fragment string
}

// Query adds query parameters. Keys are encoded in sorted order.
func (u *URL) Query(values url.Values) *URL {
	copied := *u
	copied.query = make(url.Values, len(u.query)+len(values))
	for key, value := range u.query {
		copied.query[key] = append([]string(nil), value...)
	}
	for key, value := range values {
		copied.query[key] = append([]string(nil), value...)
	}
	return &copied
}

// Fragment sets the fragment, escaped for a URL.
func (u *URL) Fragment(fragment string) *URL {
	copied := *u
	copied.fragment = fragment
	return &copied
}

// String returns the encoded URL.
func (u *URL) String() string {
	var b strings.Builder
	b.WriteString(u.path)
	if encoded := u.query.Encode(); encoded != "" {
		b.WriteByte('?')
		b.WriteString(encoded)
	}
	if u.fragment != "" {
		b.WriteByte('#')
		b.WriteString((&url.URL{Fragment: u.fragment}).EscapedFragment())
	}
	return b.String()
}

type segment struct {
	literal  string
	name     string
	catchall bool
	host     bool
}

func (s segment) pattern() string {
	if s.name == "" {
		return s.literal
	}
	if s.catchall {
		return "{" + s.name + "...}"
	}
	return "{" + s.name + "}"
}

func (r Route) allSegments() []segment {
	segments := make([]segment, 0, 8)
	segments = append(segments, parseHostSegments(r.host, make(map[string]struct{}))...)
	segments = append(segments, parsePathSegments(r.path, make(map[string]struct{}))...)
	return segments
}

func (r Route) paramCount() int {
	count := 0
	for _, segment := range r.allSegments() {
		if segment.name != "" {
			count++
		}
	}
	return count
}

func (r Route) buildURL(value func(segment) string) *URL {
	var b strings.Builder
	b.Grow(len(r.Target()) + 16)

	hostSegments := parseHostSegments(r.host, make(map[string]struct{}))
	if len(hostSegments) > 0 {
		b.WriteString("//")
		for i, segment := range hostSegments {
			if i > 0 {
				b.WriteByte('.')
			}
			if segment.name == "" {
				b.WriteString(segment.literal)
				continue
			}
			b.WriteString(value(segment))
		}
	}

	pathSegments := parsePathSegments(r.path, make(map[string]struct{}))
	if len(pathSegments) == 0 {
		b.WriteString("/")
	} else {
		for _, segment := range pathSegments {
			b.WriteByte('/')
			if segment.name == "" {
				b.WriteString(segment.literal)
				continue
			}
			b.WriteString(value(segment))
		}
	}
	return &URL{path: b.String(), query: url.Values{}}
}

// parseHostSegments returns one entry per host label, in order. Exact labels
// are lowercased. A catch-all label is allowed only in the first position.
func parseHostSegments(host string, seen map[string]struct{}) []segment {
	if host == "" {
		return nil
	}
	parts := splitHostLabels(host)
	segments := make([]segment, 0, len(parts))
	for i, part := range parts {
		if part == "" {
			panic("route: host pattern contains an empty label")
		}
		segment := parseSegment(part)
		segment.host = true
		if segment.name == "" {
			validateHostLabel(segment.literal)
			segment.literal = strings.ToLower(segment.literal)
		} else {
			if segment.catchall && i != 0 {
				panic("route: host catch-all placeholder must be the first label")
			}
			recordName(seen, segment.name)
		}
		segments = append(segments, segment)
	}
	return segments
}

// splitHostLabels splits a host on dots, ignoring dots inside placeholders so
// a catch-all "{name...}" stays one label.
func splitHostLabels(host string) []string {
	labels := make([]string, 0, 4)
	depth := 0
	start := 0
	for i := 0; i < len(host); i++ {
		switch host[i] {
		case '{':
			depth++
		case '}':
			if depth > 0 {
				depth--
			}
		case '.':
			if depth == 0 {
				labels = append(labels, host[start:i])
				start = i + 1
			}
		}
	}
	return append(labels, host[start:])
}

func validateHostLabel(label string) {
	if label == "" {
		panic("route: host pattern contains an empty label")
	}
	for _, r := range label {
		if r == '/' || r == ':' || r == '@' || r == '[' || r == ']' ||
			r == '?' || r == '#' || r == '\\' || unicode.IsSpace(r) {
			panic("route: host label contains invalid character")
		}
	}
}

func joinHostSegments(segments []segment) string {
	var b strings.Builder
	for i, segment := range segments {
		if i > 0 {
			b.WriteByte('.')
		}
		b.WriteString(segment.pattern())
	}
	return b.String()
}

// parsePathSegments returns one entry per path segment, in order. Static
// segments carry a literal; placeholder segments carry the placeholder name.
// An empty result means the route is exactly "/".
func parsePathSegments(path string, seen map[string]struct{}) []segment {
	if path == "/" {
		return nil
	}
	parts := strings.Split(path[1:], "/")
	segments := make([]segment, 0, len(parts))
	for i, part := range parts {
		segment := parseSegment(part)
		if segment.name != "" {
			if segment.catchall && i != len(parts)-1 {
				panic("route: catch-all placeholder must be the last segment")
			}
			recordName(seen, segment.name)
		}
		segments = append(segments, segment)
	}
	return segments
}

func parseSegment(raw string) segment {
	if !strings.ContainsAny(raw, "{}") {
		return segment{literal: raw}
	}
	if len(raw) < 3 || raw[0] != '{' || raw[len(raw)-1] != '}' {
		panic("route: malformed placeholder in segment " + raw)
	}
	name := raw[1 : len(raw)-1]
	if strings.ContainsAny(name, "{}") {
		panic("route: malformed placeholder in segment " + raw)
	}
	catchall := strings.HasSuffix(name, "...")
	if catchall {
		name = strings.TrimSuffix(name, "...")
	}
	if !validName(name) {
		panic("route: invalid placeholder name " + name)
	}
	return segment{name: name, catchall: catchall}
}

func recordName(seen map[string]struct{}, name string) {
	if _, ok := seen[name]; ok {
		panic("route: duplicate placeholder name " + name)
	}
	seen[name] = struct{}{}
}

func validName(name string) bool {
	if name == "" {
		return false
	}
	for i, r := range name {
		if r == '_' || r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' {
			continue
		}
		if i > 0 && r >= '0' && r <= '9' {
			continue
		}
		return false
	}
	return true
}

func normalizeHost(host string) string {
	return strings.TrimSuffix(strings.ToLower(host), ".")
}

func matchHost(segments []segment, host string) (map[string]string, bool) {
	labels := strings.Split(host, ".")
	values := make(map[string]string, len(segments))
	next := 0
	for i, segment := range segments {
		if segment.catchall {
			remaining := len(segments) - i - 1
			take := len(labels) - next - remaining
			if take < 1 {
				return nil, false
			}
			values[segment.name] = strings.Join(labels[next:next+take], ".")
			next += take
			continue
		}
		if next >= len(labels) {
			return nil, false
		}
		if segment.name == "" {
			if !strings.EqualFold(labels[next], segment.literal) {
				return nil, false
			}
		} else {
			values[segment.name] = labels[next]
		}
		next++
	}
	if next != len(labels) {
		return nil, false
	}
	return values, true
}

func escapeValue(value string, s segment) string {
	if value == "" {
		name := s.name
		if name == "" {
			name = s.literal
		}
		panic("route: value for " + name + " must not be empty")
	}
	if s.host {
		return escapeHostValue(value, s)
	}
	if s.catchall {
		parts := strings.Split(value, "/")
		for i, part := range parts {
			if part == "" || part == "." || part == ".." {
				panic("route: invalid catch-all path value for " + s.name)
			}
			parts[i] = url.PathEscape(part)
		}
		return strings.Join(parts, "/")
	}
	if value == "." || value == ".." {
		panic("route: path value for " + s.name + " is a dot segment")
	}
	return url.PathEscape(value)
}

func escapeHostValue(value string, s segment) string {
	value = strings.ToLower(value)
	if value == "" {
		panic("route: host value for " + s.name + " must not be empty")
	}
	if strings.ContainsAny(value, "/:@[]?#\\") || strings.ContainsAny(value, " \t\r\n") {
		panic("route: host value for " + s.name + " contains an invalid character")
	}
	if s.catchall {
		labels := strings.Split(value, ".")
		for i, label := range labels {
			if label == "" {
				panic("route: invalid catch-all host value for " + s.name)
			}
			labels[i] = url.PathEscape(label)
		}
		return strings.Join(labels, ".")
	}
	if strings.Contains(value, ".") {
		panic("route: host value for " + s.name + " contains a dot")
	}
	return url.PathEscape(value)
}

func normalizePath(path string) string {
	path = strings.TrimRight(path, "/")
	if path == "" {
		return "/"
	}
	return path
}
