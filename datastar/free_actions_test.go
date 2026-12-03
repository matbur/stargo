package datastar_test

import (
	"math"
	"testing"
	"time"

	ds "github.com/matbur/stargo/datastar"
)

func TestFreeActions(t *testing.T) {
	tests := []struct {
		name string
		got  string
		want string
	}{
		{"query", ds.Query("/search"), `@query('/search')`},
		{"clipboard", ds.Clipboard("hello"), `@clipboard('hello')`},
		{"clipboard quote", ds.Clipboard("a'b"), `@clipboard('a\'b')`},
		{"clipboard backslash", ds.Clipboard(`a\b`), `@clipboard('a\x5cb')`},
		{"clipboard script close", ds.Clipboard("</script>"), `@clipboard('\x3c/script>')`},
		{"clipboard base64", ds.Clipboard("aGVsbG8=", ds.WithClipboardBase64()), `@clipboard('aGVsbG8=', true)`},
		{"peek", ds.Peek("$value"), `@peek($value)`},
		{"set all", ds.SetAll("false"), `@setAll(false)`},
		{"set all filtered", ds.SetAll("false", ds.WithFilterInclude("draft")), `@setAll(false, {'include':'draft'})`},
		{"toggle all", ds.ToggleAll(), `@toggleAll()`},
		{"toggle all filtered", ds.ToggleAll(ds.WithFilterExclude("secret")), `@toggleAll({'exclude':'secret'})`},
		{"intl locale", ds.Intl(ds.IntlDateTime, "$date", ds.WithIntlLocale("en")), `@intl('datetime', $date, undefined, 'en')`},
		{"intl locales", ds.Intl(ds.IntlNumber, "$n", ds.WithIntlLocale("en", "pl")), `@intl('number', $n, undefined, ['en', 'pl'])`},
		{
			"intl options",
			ds.Intl(ds.IntlDateTime, "$date", ds.WithIntlOptions(map[string]any{"year": "numeric", "month": "short"})),
			`@intl('datetime', $date, {'month':'short','year':'numeric'})`,
		},
		{
			"intl option escaping",
			ds.Intl(ds.IntlDateTime, "$date", ds.WithIntlOptions(map[string]any{"timeZone": `a'b`})),
			`@intl('datetime', $date, {'timeZone':'a\'b'})`,
		},
		{"fit", ds.Fit("$v", 0, 100, 0, 1), `@fit($v, 0, 100, 0, 1, false, false)`},
		{"fit flags", ds.Fit("$v", 0, 100, 0, 1, ds.WithFitClamp(), ds.WithFitRound()), `@fit($v, 0, 100, 0, 1, true, true)`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if tt.got != tt.want {
				t.Fatalf("got %q, want %q", tt.got, tt.want)
			}
		})
	}
}

func TestActionQueries(t *testing.T) {
	got := ds.Get("/search", ds.WithQueries(map[string]string{"q": "a b", "page": "2"}))
	want := `@get('/search?page=2&q=a+b')`
	if got != want {
		t.Fatalf("Get() = %q, want %q", got, want)
	}

	existing := ds.Get("/search?sort=new", ds.WithQueries(map[string]string{"page": "2"}))
	if existing != `@get('/search?sort=new&page=2')` {
		t.Fatalf("existing query = %q", existing)
	}

	empty := ds.Get("/search", ds.WithQueries(nil))
	if empty != `@get('/search')` {
		t.Fatalf("empty query = %q", empty)
	}

	escaped := ds.Get("/search", ds.WithQueries(map[string]string{"q": "a&b=c/d", "page": "2"}))
	if escaped != `@get('/search?page=2&q=a%26b%3Dc%2Fd')` {
		t.Fatalf("escaped query = %q", escaped)
	}

	withOptions := ds.Query("/items", ds.WithQueries(map[string]string{"page": "2"}), ds.WithRetry(ds.RetryAlways))
	if withOptions != `@query('/items?page=2', {retry: 'always'})` {
		t.Fatalf("query with options = %q", withOptions)
	}
}

func TestFreeActionPanics(t *testing.T) {
	tests := []struct {
		name string
		fn   func()
	}{
		{"unknown intl type", func() { ds.Intl(ds.IntlType("currency"), "$v") }},
		{"empty intl value", func() { ds.Intl(ds.IntlNumber, "") }},
		{"empty intl locale", func() { ds.Intl(ds.IntlNumber, "$v", ds.WithIntlLocale()) }},
		{"empty intl locale name", func() { ds.Intl(ds.IntlNumber, "$v", ds.WithIntlLocale("")) }},
		{"nan fit bound", func() { ds.Fit("$v", 0, 1, 2, math.NaN()) }},
		{"infinite fit bound", func() { ds.Fit("$v", 0, math.Inf(1), 2, 3) }},
		{"empty fit expression", func() { ds.Fit("", 0, 1, 2, 3) }},
		{"empty peek", func() { ds.Peek("") }},
		{"empty set all", func() { ds.SetAll("") }},
		{"invalid filter", func() { ds.SetAll("false", ds.WithFilterInclude("a/b")) }},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assertPanic(t, "datastar:", tt.fn)
		})
	}
}

func TestTimingModifiers(t *testing.T) {
	tests := []struct {
		name string
		got  ds.Attribute
		want string
	}{
		{
			"debounce default",
			ds.On("input", "save()", ds.WithDebounce(300*time.Millisecond)),
			` data-on:input__debounce.300ms="save()"`,
		},
		{
			"debounce leading",
			ds.On("input", "save()", ds.WithDebounce(300*time.Millisecond, ds.WithLeading())),
			` data-on:input__debounce.300ms.leading="save()"`,
		},
		{
			"debounce leading only",
			ds.On("input", "save()", ds.WithDebounce(300*time.Millisecond, ds.WithLeading(), ds.WithoutTrailing())),
			` data-on:input__debounce.300ms.leading.notrailing="save()"`,
		},
		{
			"throttle default",
			ds.On("scroll", "save()", ds.WithThrottle(100*time.Millisecond)),
			` data-on:scroll__throttle.100ms="save()"`,
		},
		{
			"throttle trailing",
			ds.On("scroll", "save()", ds.WithThrottle(100*time.Millisecond, ds.WithTrailing())),
			` data-on:scroll__throttle.100ms.trailing="save()"`,
		},
		{
			"throttle no leading",
			ds.On("scroll", "save()", ds.WithThrottle(100*time.Millisecond, ds.WithoutLeading(), ds.WithTrailing())),
			` data-on:scroll__throttle.100ms.noleading.trailing="save()"`,
		},
		{
			"typed debounce",
			ds.On("input", "save()", ds.WithDebounceTiming(ds.Debounce(300*time.Millisecond, ds.WithLeading()))),
			` data-on:input__debounce.300ms.leading="save()"`,
		},
		{
			"typed throttle",
			ds.On("scroll", "save()", ds.WithThrottleTiming(ds.Throttle(100*time.Millisecond, ds.WithTrailing()))),
			` data-on:scroll__throttle.100ms.trailing="save()"`,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := renderNode(t, tt.got); got != tt.want {
				t.Fatalf("got %q, want %q", got, tt.want)
			}
		})
	}
}

func TestTimingPanics(t *testing.T) {
	tests := []struct {
		name string
		fn   func()
	}{
		{"debounce without edges", func() { ds.Debounce(time.Second, ds.WithoutTrailing()) }},
		{"throttle without edges", func() { ds.Throttle(time.Second, ds.WithoutLeading()) }},
		{"short debounce", func() { ds.Debounce(time.Microsecond) }},
		{"wrong typed timing", func() { ds.On("click", "x()", ds.WithDebounceTiming(ds.Throttle(time.Second))) }},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assertPanic(t, "datastar:", tt.fn)
		})
	}
}

func TestMultiStatementComposition(t *testing.T) {
	tests := []struct {
		name string
		got  ds.Attribute
		want string
	}{
		{
			"effect",
			ds.Effect("el.focus()", "save()"),
			` data-effect="el.focus(); save()"`,
		},
		{
			"on",
			ds.On("submit", "save()", ds.WithOnStatements("$open = false", "el.close()")),
			` data-on:submit="save(); $open = false; el.close()"`,
		},
		{
			"init",
			ds.Init("setup()", ds.WithInitStatements("$ready = true")),
			` data-init="setup(); $ready = true"`,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := renderNode(t, tt.got); got != tt.want {
				t.Fatalf("got %q, want %q", got, tt.want)
			}
		})
	}
}

func TestCompositionPanics(t *testing.T) {
	tests := []struct {
		name string
		fn   func()
	}{
		{"no effect statements", func() { ds.Effect() }},
		{"empty effect statement", func() { ds.Effect("a()", "") }},
		{"empty on statement", func() { ds.On("click", "") }},
		{"empty init statement", func() { ds.Init("") }},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assertPanic(t, "datastar:", tt.fn)
		})
	}
}
