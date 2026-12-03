package datastar_test

import (
	"math"
	"net/http/httptest"
	"strings"
	"testing"

	ds "github.com/matbur/stargo/datastar"
)

func TestLiteral(t *testing.T) {
	tests := []struct {
		name  string
		value any
		want  string
	}{
		{"string", "O'Brien", `'O\'Brien'`},
		{"script close", "</script><script>alert(1)</script>", `'\x3c/script>\x3cscript>alert(1)\x3c/script>'`},
		{"backslash", `a\b`, `'a\x5cb'`},
		{"trailing backslash", `a\`, `'a\x5c'`},
		{"newline", "a\nb", `'a\nb'`},
		{"line separator", "a\u2028b", `'a\u2028b'`},
		{"double quote", `a"b`, `'a"b'`},
		{"integer", 42, `42`},
		{"float", 1.5, `1.5`},
		{"true", true, `true`},
		{"false", false, `false`},
		{"nil", nil, `null`},
		{"nil slice", []string(nil), `null`},
		{
			"object",
			map[string]any{"b": 2, "a": "x"},
			`{'a':'x','b':2}`,
		},
		{
			"nested",
			map[string]any{"ui": map[string]any{"open": true}, "items": []any{"a", 1}},
			`{'items':['a',1],'ui':{'open':true}}`,
		},
		{
			"typed map",
			map[string]int{"b": 2, "a": 1},
			`{'a':1,'b':2}`,
		},
		{
			"object injection",
			map[string]any{"</script>": "<script>"},
			`{'\x3c/script>':'\x3cscript>'}`,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := ds.Literal(tt.value); got != tt.want {
				t.Fatalf("Literal(%v) = %q, want %q", tt.value, got, tt.want)
			}
		})
	}
}

func TestLiteralStaysEscapedInAnAttribute(t *testing.T) {
	tag := "</script><script>alert(1)</script>"
	got := renderNode(t, ds.On("click", "$value = "+ds.Literal(tag)))
	if strings.Contains(got, "</script>") || strings.Contains(got, "<script>") {
		t.Fatalf("rendered attribute contains a raw script tag: %q", got)
	}
	if !strings.Contains(got, `\x3c`) {
		t.Fatalf("rendered attribute is missing the escaped less-than sign: %q", got)
	}
}

func TestLiteralPanics(t *testing.T) {
	tests := []struct {
		name  string
		value any
	}{
		{"nan", math.NaN()},
		{"infinity", math.Inf(-1)},
		{"channel", make(chan int)},
		{"function", func() {}},
		{"non-string key", map[int]string{1: "x"}},
		{"NUL", "a\x00b"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assertPanic(t, "datastar:", func() { ds.Literal(tt.value) })
		})
	}
}

func TestIsDatastar(t *testing.T) {
	request := httptest.NewRequest("GET", "/live", nil)
	if ds.IsDatastar(request) {
		t.Fatal("plain request reported as Datastar")
	}

	request.Header.Set("Datastar-Request", "true")
	if !ds.IsDatastar(request) {
		t.Fatal("Datastar request not detected")
	}

	lower := httptest.NewRequest("GET", "/live", nil)
	lower.Header.Set("datastar-request", "true")
	if !ds.IsDatastar(lower) {
		t.Fatal("lowercase header name not detected")
	}

	empty := httptest.NewRequest("GET", "/live", nil)
	empty.Header.Set("Datastar-Request", "")
	if ds.IsDatastar(empty) {
		t.Fatal("empty header value reported as Datastar")
	}

	if ds.IsDatastar(nil) {
		t.Fatal("nil request reported as Datastar")
	}
}

func TestModuleScript(t *testing.T) {
	got := renderNode(t, ds.ModuleScript())
	for _, want := range []string{
		`<script`,
		`type="module"`,
		`src="` + ds.CDNURL + `"`,
	} {
		if !strings.Contains(got, want) {
			t.Fatalf("default module script %q missing %q", got, want)
		}
	}
	if !strings.Contains(ds.CDNURL, "@v1.0.5/") {
		t.Fatalf("CDN URL %q is not pinned to a version tag", ds.CDNURL)
	}

	custom := renderNode(t, ds.ModuleScript("https://example.com/datastar.js"))
	if !strings.Contains(custom, `src="https://example.com/datastar.js"`) {
		t.Fatalf("custom module script = %q", custom)
	}

	assertPanic(t, "datastar:", func() { ds.ModuleScript("") })
	assertPanic(t, "datastar:", func() { ds.ModuleScript("a", "b") })
}
