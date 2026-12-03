package route

import (
	"net/url"
	"reflect"
	"testing"
)

func TestConstructors(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name    string
		route   Route
		method  string
		host    string
		path    string
		target  string
		pattern string
		params  bool
	}{
		{"get", Get("/rooms/{id}"), "GET", "", "/rooms/{id}", "/rooms/{id}", "GET /rooms/{id}", true},
		{"post", Post("/rooms"), "POST", "", "/rooms", "/rooms", "POST /rooms", false},
		{"put", Put("/rooms/{id}"), "PUT", "", "/rooms/{id}", "/rooms/{id}", "PUT /rooms/{id}", true},
		{"delete", Delete("/rooms/{id}"), "DELETE", "", "/rooms/{id}", "/rooms/{id}", "DELETE /rooms/{id}", true},
		{"any", Any("/rooms/{id}"), "", "", "/rooms/{id}", "/rooms/{id}", "/rooms/{id}", true},
		{"root", Get("/"), "GET", "", "/", "/", "GET /", false},
		{"lowercase method", New("post", "/x"), "POST", "", "/x", "/x", "POST /x", false},
		{"catch-all", Get("/files/{path...}"), "GET", "", "/files/{path...}", "/files/{path...}", "GET /files/{path...}", true},
		{
			"exact host",
			Get("//API.example.com/rooms/{id}"),
			"GET", "api.example.com", "/rooms/{id}",
			"//api.example.com/rooms/{id}", "GET //api.example.com/rooms/{id}", true,
		},
		{
			"host without path",
			Get("//example.com"),
			"GET", "example.com", "/",
			"//example.com/", "GET //example.com/", false,
		},
		{
			"parameterized host",
			Get("//{tenant}.example.com/rt/{id}"),
			"GET", "{tenant}.example.com", "/rt/{id}",
			"//{tenant}.example.com/rt/{id}", "GET //{tenant}.example.com/rt/{id}", true,
		},
		{
			"catch-all host",
			Get("//{sub...}.example.com/"),
			"GET", "{sub...}.example.com", "/",
			"//{sub...}.example.com/", "GET //{sub...}.example.com/", true,
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()
			if got := test.route.Method(); got != test.method {
				t.Errorf("Method() = %q, want %q", got, test.method)
			}
			if got := test.route.Host(); got != test.host {
				t.Errorf("Host() = %q, want %q", got, test.host)
			}
			if got := test.route.Path(); got != test.path {
				t.Errorf("Path() = %q, want %q", got, test.path)
			}
			if got := test.route.Target(); got != test.target {
				t.Errorf("Target() = %q, want %q", got, test.target)
			}
			if got := test.route.Pattern(); got != test.pattern {
				t.Errorf("Pattern() = %q, want %q", got, test.pattern)
			}
			if got := test.route.HasParams(); got != test.params {
				t.Errorf("HasParams() = %v, want %v", got, test.params)
			}
		})
	}
}

func TestTrailingSlashNormalized(t *testing.T) {
	t.Parallel()
	if got := Get("/rooms/").Path(); got != "/rooms" {
		t.Fatalf("Path() = %q, want /rooms", got)
	}
	if got := Get("//example.com/").Target(); got != "//example.com/" {
		t.Fatalf("Target() = %q, want //example.com/", got)
	}
}

func TestInvalidDefinitions(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name  string
		build func()
	}{
		{"missing path", func() { New("GET", "") }},
		{"path without slash", func() { Get("rooms") }},
		{"query in path", func() { Get("/rooms?x=1") }},
		{"fragment in path", func() { Get("/rooms#top") }},
		{"method in path", func() { Get("GET /rooms") }},
		{"space in method", func() { New("GE T", "/rooms") }},
		{"unclosed placeholder", func() { Get("/rooms/{id") }},
		{"empty placeholder", func() { Get("/rooms/{}") }},
		{"invalid placeholder name", func() { Get("/rooms/{1id}") }},
		{"catch-all not last", func() { Get("/files/{path...}/x") }},
		{"duplicate placeholder", func() { Get("/rooms/{id}/{id}") }},
		{"empty host", func() { Get("///rooms") }},
		{"empty host label", func() { Get("//api..example.com/rooms") }},
		{"mixed host label", func() { Get("//a{b}.example.com/rooms") }},
		{"invalid host character", func() { Get("//api?x/rooms") }},
		{"catch-all host not first", func() { Get("//api.{rest...}/rooms") }},
		{"duplicate host and path placeholder", func() { Get("//{id}.example.com/rooms/{id}") }},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()
			defer func() {
				if recover() == nil {
					t.Fatal("expected a panic")
				}
			}()
			test.build()
		})
	}
}

func TestHref(t *testing.T) {
	t.Parallel()

	room := Get("/rooms/{id}")

	tests := []struct {
		name string
		got  string
		want string
	}{
		{"plain", room.Href("42"), "/rooms/42"},
		{"space", room.Href("a b"), "/rooms/a%20b"},
		{"slash", room.Href("a/b"), "/rooms/a%2Fb"},
		{"question", room.Href("a?b"), "/rooms/a%3Fb"},
		{"hash", room.Href("a#b"), "/rooms/a%23b"},
		{"unicode", room.Href("pokój"), "/rooms/pok%C3%B3j"},
		{"static", Get("/rooms").Href(), "/rooms"},
		{"root", Get("/").Href(), "/"},
		{"catch-all", Get("/files/{path...}").Href("a/b c"), "/files/a/b%20c"},
		{
			"host and path",
			Get("//{tenant}.example.com/rooms/{id}").Href("ACME", "42"),
			"//acme.example.com/rooms/42",
		},
		{
			"static host",
			Get("//API.example.com/rooms").Href(),
			"//api.example.com/rooms",
		},
		{
			"catch-all host",
			Get("//{sub...}.example.com/").Href("a.b"),
			"//a.b.example.com/",
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()
			if test.got != test.want {
				t.Errorf("href = %q, want %q", test.got, test.want)
			}
		})
	}
}

func TestHrefLiteralAndPlaceholder(t *testing.T) {
	t.Parallel()

	// Placeholders occupy whole segments, so a segment that mixes braces is
	// rejected at construction instead of being half-parsed.
	defer func() {
		if recover() == nil {
			t.Fatal("expected a panic for a mixed segment")
		}
	}()
	Get("/v{version}/x")
}

func TestHrefWrongValueCount(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name  string
		build func()
	}{
		{"too few", func() { Get("/rooms/{id}").Href() }},
		{"too many", func() { Get("/rooms/{id}").Href("42", "43") }},
		{"static with values", func() { Get("/rooms").Href("42") }},
		{"empty value", func() { Get("/rooms/{id}").Href("") }},
		{"dot segment", func() { Get("/rooms/{id}").Href("..") }},
		{"empty catch-all segment", func() { Get("/files/{path...}").Href("a//b") }},
		{"host value missing", func() { Get("//{tenant}.example.com/rooms/{id}").Href("acme") }},
		{"host value with dot", func() { Get("//{tenant}.example.com/").Href("a.b") }},
		{"host value with slash", func() { Get("//{tenant}.example.com/").Href("a/b") }},
		{"host value with space", func() { Get("//{tenant}.example.com/").Href("a b") }},
		{"empty catch-all host label", func() { Get("//{sub...}.example.com/").Href("a..b") }},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()
			defer func() {
				if recover() == nil {
					t.Fatal("expected a panic")
				}
			}()
			test.build()
		})
	}
}

func TestHrefNamed(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		got  string
		want string
	}{
		{"path", Get("/rooms/{id}").HrefNamed("id", "42"), "/rooms/42"},
		{
			"host and path",
			Get("//{tenant}.example.com/rooms/{id}").HrefNamed("id", "42", "tenant", "ACME"),
			"//acme.example.com/rooms/42",
		},
		{"static", Get("/rooms").HrefNamed(), "/rooms"},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()
			if test.got != test.want {
				t.Errorf("href = %q, want %q", test.got, test.want)
			}
		})
	}
}

func TestHrefNamedErrors(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name  string
		build func()
	}{
		{"odd arguments", func() { Get("/rooms/{id}").HrefNamed("id") }},
		{"missing", func() { Get("/rooms/{id}").HrefNamed() }},
		{"unknown", func() { Get("/rooms/{id}").HrefNamed("id", "42", "x", "y") }},
		{"duplicate", func() { Get("/rooms/{id}").HrefNamed("id", "42", "id", "43") }},
		{"missing host", func() { Get("//{tenant}.example.com/rooms/{id}").HrefNamed("id", "42") }},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()
			defer func() {
				if recover() == nil {
					t.Fatal("expected a panic")
				}
			}()
			test.build()
		})
	}
}

func TestHrefQueryAndFragment(t *testing.T) {
	t.Parallel()

	got := Get("/rooms/{id}").
		URL("42").
		Query(url.Values{"b": {"2"}, "a": {"1", "3"}}).
		Fragment("a b#c").
		String()

	want := "/rooms/42?a=1&a=3&b=2#a%20b%23c"
	if got != want {
		t.Fatalf("url = %q, want %q", got, want)
	}
}

func TestURLNamedQueryAndFragment(t *testing.T) {
	t.Parallel()

	got := Get("//{tenant}.example.com/rooms/{id}").
		URLNamed("tenant", "acme", "id", "42").
		Query(url.Values{"a": {"1"}}).
		Fragment("top").
		String()

	want := "//acme.example.com/rooms/42?a=1#top"
	if got != want {
		t.Fatalf("url = %q, want %q", got, want)
	}
}

func TestURLBuilderIsImmutable(t *testing.T) {
	t.Parallel()

	base := Get("/rooms").URL()
	withQuery := base.Query(url.Values{"a": {"1"}})
	withFragment := withQuery.Fragment("top")

	if got := base.String(); got != "/rooms" {
		t.Errorf("base changed: %q", got)
	}
	if got := withQuery.String(); got != "/rooms?a=1" {
		t.Errorf("query changed: %q", got)
	}
	if got := withFragment.String(); got != "/rooms?a=1#top" {
		t.Errorf("fragment = %q", got)
	}
	if got := withQuery.String(); got != "/rooms?a=1" {
		t.Errorf("fragment mutated the query URL: %q", got)
	}
}

func TestHostMatches(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name   string
		route  Route
		host   string
		ok     bool
		values map[string]string
	}{
		{"hostless", Get("/rooms"), "anything.example", true, nil},
		{"exact", Get("//api.example.com/rooms"), "API.Example.COM.", true, map[string]string{}},
		{"exact mismatch", Get("//api.example.com/rooms"), "www.example.com", false, nil},
		{"wildcard", Get("//{tenant}.example.com/rooms"), "acme.example.com", true, map[string]string{"tenant": "acme"}},
		{"wildcard needs one label", Get("//{tenant}.example.com/rooms"), "example.com", false, nil},
		{"catch-all", Get("//{sub...}.example.com/rooms"), "a.b.example.com", true, map[string]string{"sub": "a.b"}},
		{"catch-all trailing", Get("//{sub...}.example.com/rooms"), "example.com", false, nil},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()
			values, ok := test.route.HostMatches(test.host)
			if ok != test.ok {
				t.Fatalf("HostMatches() ok = %v, want %v", ok, test.ok)
			}
			if !reflect.DeepEqual(values, test.values) {
				t.Fatalf("HostMatches() values = %#v, want %#v", values, test.values)
			}
		})
	}
}

func TestHostPrecedence(t *testing.T) {
	t.Parallel()

	exact := Get("//api.example.com/rooms").HostPrecedence()
	wildcard := Get("//{tenant}.example.com/rooms").HostPrecedence()
	catchall := Get("//{sub...}.example.com/rooms").HostPrecedence()

	if exact <= wildcard {
		t.Fatalf("exact precedence %d <= wildcard %d", exact, wildcard)
	}
	if wildcard <= catchall {
		t.Fatalf("wildcard precedence %d <= catchall %d", wildcard, catchall)
	}
	if got := Get("/rooms").HostPrecedence(); got != 0 {
		t.Fatalf("hostless precedence = %d, want 0", got)
	}
}

func TestComparableAndUnexported(t *testing.T) {
	t.Parallel()

	if Get("/rooms/{id}") != Get("/rooms/{id}") {
		t.Fatal("identical routes do not compare equal")
	}
	if Get("/rooms") == Get("/rooms/{id}") {
		t.Fatal("different routes compare equal")
	}
	if Post("/rooms") == Get("/rooms") {
		t.Fatal("routes with different methods compare equal")
	}
	if Get("//a.example.com/rooms") == Get("//b.example.com/rooms") {
		t.Fatal("routes with different hosts compare equal")
	}

	typ := reflect.TypeOf(Route{})
	for i := 0; i < typ.NumField(); i++ {
		if typ.Field(i).IsExported() {
			t.Fatalf("field %s is exported", typ.Field(i).Name)
		}
	}
}
