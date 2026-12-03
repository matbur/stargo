package markup_test

import (
	"strings"
	"testing"

	g "maragu.dev/gomponents"

	"github.com/matbur/stargo/markup"
)

func renderNode(t *testing.T, node g.Node) string {
	t.Helper()
	var b strings.Builder
	if err := node.Render(&b); err != nil {
		t.Fatalf("render: %v", err)
	}
	return b.String()
}

func TestClasses(t *testing.T) {
	tests := []struct {
		name   string
		values []any
		want   string
	}{
		{
			name:   "unconditional and conditional",
			values: []any{"message", markup.If("own", true)},
			want:   ` class="message own"`,
		},
		{
			name:   "false conditional",
			values: []any{"message", markup.If("own", false)},
			want:   ` class="message"`,
		},
		{
			name:   "map sorted",
			values: []any{map[string]bool{"primary": true, "active": true, "ghost": false}},
			want:   ` class="active primary"`,
		},
		{
			name:   "slice order",
			values: []any{[]string{"one", "two", "three"}},
			want:   ` class="one two three"`,
		},
		{
			name:   "empty tokens skipped",
			values: []any{"", nil, []string{"", "kept"}},
			want:   ` class="kept"`,
		},
		{
			name:   "no tokens",
			values: nil,
			want:   ` class=""`,
		},
		{
			name:   "escaped token",
			values: []any{`a"b&<c>`},
			want:   ` class="a&#34;b&amp;&lt;c&gt;"`,
		},
		{
			name:   "duplicate tokens kept",
			values: []any{"a", "a", markup.If("a", true)},
			want:   ` class="a a a"`,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := renderNode(t, markup.Classes(tt.values...)); got != tt.want {
				t.Fatalf("Classes() = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestClassesPanicsOnUnsupportedType(t *testing.T) {
	assertPanic(t, "markup: unsupported class value of type int", func() {
		markup.Classes(42)
	})
}

func TestStyles(t *testing.T) {
	tests := []struct {
		name         string
		declarations map[string]string
		want         string
	}{
		{
			name:         "sorted",
			declarations: map[string]string{"font-size": "16px", "color": "red"},
			want:         ` style="color:red;font-size:16px;"`,
		},
		{
			name:         "empty",
			declarations: map[string]string{},
			want:         ` style=""`,
		},
		{
			name:         "function value",
			declarations: map[string]string{"background": `url("/a.png")`},
			want:         ` style="background:url(&#34;/a.png&#34;);"`,
		},
		{
			name:         "escaped value",
			declarations: map[string]string{"content": `"a&b"`},
			want:         ` style="content:&#34;a&amp;b&#34;;"`,
		},
		{
			name:         "calc value",
			declarations: map[string]string{"width": "calc(100% - 1px)"},
			want:         ` style="width:calc(100% - 1px);"`,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := renderNode(t, markup.Styles(tt.declarations)); got != tt.want {
				t.Fatalf("Styles() = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestStylesEscapesStyleClose(t *testing.T) {
	got := renderNode(t, markup.Styles(map[string]string{"content": `</style><script>alert(1)</script>`}))
	want := ` style="content:&lt;/style&gt;&lt;script&gt;alert(1)&lt;/script&gt;;"`
	if got != want {
		t.Fatalf("Styles() = %q, want %q", got, want)
	}
}

func TestMapHelpersDeterministic(t *testing.T) {
	for i := 0; i < 20; i++ {
		if got := renderNode(t, markup.Classes(map[string]bool{"b": true, "a": true, "c": true})); got != ` class="a b c"` {
			t.Fatalf("Classes() = %q, want sorted output", got)
		}
		if got := renderNode(t, markup.Styles(map[string]string{"b": "2", "a": "1"})); got != ` style="a:1;b:2;"` {
			t.Fatalf("Styles() = %q, want sorted output", got)
		}
		if got := renderNode(t, markup.Aria(map[string]string{"b": "2", "a": "1"})); got != ` aria-a="1" aria-b="2"` {
			t.Fatalf("Aria() = %q, want sorted output", got)
		}
		if got := renderNode(t, markup.Data(map[string]string{"b": "2", "a": "1"})); got != ` data-a="1" data-b="2"` {
			t.Fatalf("Data() = %q, want sorted output", got)
		}
	}
}

func TestStylesRejectsInvalidValues(t *testing.T) {
	values := []string{
		"red;position:fixed",
		"red{",
		"red}",
		`red\3b color:blue`,
		"red/*comment*/",
		"red*/",
		`"unclosed`,
		"url(https://example.com/a",
		"[unclosed",
		")",
		"]",
		"\"line\nbreak\"",
		"red\x00",
		string([]byte{0xff}),
	}
	for _, value := range values {
		t.Run(value, func(t *testing.T) {
			assertPanic(t, "markup:", func() {
				markup.Styles(map[string]string{"color": value})
			})
		})
	}
}

func TestStylesRejectsInvalidProperties(t *testing.T) {
	properties := []string{
		"",
		"@media",
		"bad name",
		"x;background:red",
		"x:y",
		"x{",
		"x}",
		`x\y`,
		"x\ny",
		"x/*",
		"x*/",
		`x"`,
		"x'",
		"x(",
		"x)",
		"x[",
		"x]",
		string([]byte{0xff}),
	}
	for _, property := range properties {
		t.Run(property, func(t *testing.T) {
			assertPanic(t, "markup:", func() {
				markup.Styles(map[string]string{property: "red"})
			})
		})
	}
}

func TestAria(t *testing.T) {
	got := renderNode(t, markup.Aria(map[string]string{"label": "Close", "expanded": "true"}))
	want := ` aria-expanded="true" aria-label="Close"`
	if got != want {
		t.Fatalf("Aria() = %q, want %q", got, want)
	}
}

func TestData(t *testing.T) {
	got := renderNode(t, markup.Data(map[string]string{"user-id": "42", "role": "admin"}))
	want := ` data-role="admin" data-user-id="42"`
	if got != want {
		t.Fatalf("Data() = %q, want %q", got, want)
	}
}

func TestAriaAndDataEmptyValue(t *testing.T) {
	if got := renderNode(t, markup.Aria(map[string]string{"hidden": ""})); got != ` aria-hidden=""` {
		t.Fatalf("Aria() = %q", got)
	}
	if got := renderNode(t, markup.Data(map[string]string{"state": ""})); got != ` data-state=""` {
		t.Fatalf("Data() = %q", got)
	}
}

func TestAriaAndDataEscapeValues(t *testing.T) {
	want := ` aria-label="a&#34;b&amp;&lt;c&gt;"`
	if got := renderNode(t, markup.Aria(map[string]string{"label": `a"b&<c>`})); got != want {
		t.Fatalf("Aria() = %q, want %q", got, want)
	}
	want = ` data-note="a&#34;b&amp;&lt;c&gt;"`
	if got := renderNode(t, markup.Data(map[string]string{"note": `a"b&<c>`})); got != want {
		t.Fatalf("Data() = %q, want %q", got, want)
	}
}

func TestAriaAndDataRejectInvalidNames(t *testing.T) {
	names := []string{
		"",
		"bad name",
		"bad\tname",
		"bad\nname",
		`bad"name`,
		"bad'name",
		"bad<name",
		"bad>name",
		"bad/name",
		"bad=name",
		"bad&name",
		"bad`name",
		`bad\name`,
		string([]byte{0xff}),
	}
	for _, name := range names {
		t.Run(name, func(t *testing.T) {
			assertPanic(t, "markup:", func() {
				markup.Aria(map[string]string{name: "value"})
			})
			assertPanic(t, "markup:", func() {
				markup.Data(map[string]string{name: "value"})
			})
		})
	}
}

func TestAriaAndDataRejectInvalidValues(t *testing.T) {
	assertPanic(t, "markup:", func() {
		markup.Aria(map[string]string{"label": "bad\x00value"})
	})
	assertPanic(t, "markup:", func() {
		markup.Data(map[string]string{"note": string([]byte{0xff})})
	})
}

func TestValidateAttributeName(t *testing.T) {
	valid := []string{"id", "data-user-id", "@click", ":class", "xlink:href", "aria-label"}
	for _, name := range valid {
		t.Run("valid "+name, func(t *testing.T) {
			if err := markup.ValidateAttributeName(name); err != nil {
				t.Fatalf("ValidateAttributeName(%q) = %v", name, err)
			}
		})
	}

	invalid := []string{
		"",
		"bad name",
		"bad\tname",
		"bad\nname",
		"bad\x01name",
		"bad\x7fname",
		`s"`,
		`s'`,
		"s<",
		"s>",
		"s/",
		"s=",
		"s&",
		"s`",
		`s\`,
		string([]byte{0xff}),
	}
	for _, name := range invalid {
		t.Run("invalid "+name, func(t *testing.T) {
			if err := markup.ValidateAttributeName(name); err == nil {
				t.Fatalf("ValidateAttributeName(%q) = nil, want error", name)
			}
		})
	}
}

func TestComment(t *testing.T) {
	if got := renderNode(t, markup.Comment("build 42")); got != "<!--build 42-->" {
		t.Fatalf("Comment() = %q", got)
	}
	if got := renderNode(t, markup.Comment("")); got != "<!---->" {
		t.Fatalf("Comment() = %q", got)
	}
	if got := renderNode(t, markup.Comment("a-b")); got != "<!--a&#45;b-->" {
		t.Fatalf("Comment() = %q", got)
	}
}

func TestCommentInjection(t *testing.T) {
	inputs := []string{
		`--><script>alert(1)</script>`,
		`<!--`,
		`--!>`,
		`a--b`,
		`a->b`,
		`a>b`,
		`<!--x-->`,
	}
	for _, input := range inputs {
		t.Run(input, func(t *testing.T) {
			got := renderNode(t, markup.Comment(input))
			if !strings.HasPrefix(got, "<!--") || !strings.HasSuffix(got, "-->") {
				t.Fatalf("Comment() = %q, want comment delimiters", got)
			}
			content := strings.TrimSuffix(strings.TrimPrefix(got, "<!--"), "-->")
			if strings.Contains(content, "--") {
				t.Fatalf("comment content contains --: %q", content)
			}
			if strings.Contains(content, ">") {
				t.Fatalf("comment content contains an early close: %q", content)
			}
			if strings.Contains(got, "--><script>") {
				t.Fatalf("comment closes early: %q", got)
			}
		})
	}
}

func TestCommentReplacesNUL(t *testing.T) {
	got := renderNode(t, markup.Comment("a\x00b"))
	want := "<!--a\uFFFDb-->"
	if got != want {
		t.Fatalf("Comment() = %q, want %q", got, want)
	}
}

func TestCommentReplacesInvalidUTF8(t *testing.T) {
	got := renderNode(t, markup.Comment(string([]byte{'a', 0xff, 'b'})))
	want := "<!--a\uFFFDb-->"
	if got != want {
		t.Fatalf("Comment() = %q, want %q", got, want)
	}
}

func assertPanic(t *testing.T, prefix string, fn func()) {
	t.Helper()
	defer func() {
		recovered := recover()
		if recovered == nil {
			t.Fatal("expected panic")
		}
		message, ok := recovered.(string)
		if !ok {
			t.Fatalf("panic = %v, want string", recovered)
		}
		if !strings.HasPrefix(message, prefix) {
			t.Fatalf("panic = %q, want prefix %q", message, prefix)
		}
	}()
	fn()
}
