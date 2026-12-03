package svg_test

import (
	"context"
	"strings"
	"testing"

	g "maragu.dev/gomponents"
	h "maragu.dev/gomponents/html"

	"github.com/matbur/stargo/internal/render"
	"github.com/matbur/stargo/svg"
)

func renderNode(t *testing.T, node g.Node) string {
	t.Helper()
	var b strings.Builder
	if err := node.Render(&b); err != nil {
		t.Fatalf("render: %v", err)
	}
	return b.String()
}

func TestElements(t *testing.T) {
	tests := []struct {
		name string
		node g.Node
		want string
	}{
		{"svg", svg.Svg(), "<svg></svg>"},
		{"g", svg.G(), "<g></g>"},
		{"defs", svg.Defs(), "<defs></defs>"},
		{"symbol", svg.Symbol(), "<symbol></symbol>"},
		{"use", svg.Use(), "<use></use>"},
		{"clipPath", svg.ClipPath(), "<clipPath></clipPath>"},
		{"mask", svg.Mask(), "<mask></mask>"},
		{"pattern", svg.Pattern(), "<pattern></pattern>"},
		{"linearGradient", svg.LinearGradient(), "<linearGradient></linearGradient>"},
		{"radialGradient", svg.RadialGradient(), "<radialGradient></radialGradient>"},
		{"stop", svg.Stop(), "<stop></stop>"},
		{"path", svg.Path(), "<path></path>"},
		{"circle", svg.Circle(), "<circle></circle>"},
		{"rect", svg.Rect(), "<rect></rect>"},
		{"line", svg.Line(), "<line></line>"},
		{"polyline", svg.Polyline(), "<polyline></polyline>"},
		{"polygon", svg.Polygon(), "<polygon></polygon>"},
		{"text", svg.Text(), "<text></text>"},
		{"title", svg.Title(), "<title></title>"},
		{"desc", svg.Desc(), "<desc></desc>"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := renderNode(t, tt.node); got != tt.want {
				t.Fatalf("element = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestAttributes(t *testing.T) {
	tests := []struct {
		name string
		node g.Node
		want string
	}{
		{"viewBox", svg.ViewBox("0 0 24 24"), ` viewBox="0 0 24 24"`},
		{"xmlns", svg.Xmlns("http://www.w3.org/2000/svg"), ` xmlns="http://www.w3.org/2000/svg"`},
		{"fill", svg.Fill("none"), ` fill="none"`},
		{"stroke", svg.Stroke("currentColor"), ` stroke="currentColor"`},
		{"stroke-width", svg.StrokeWidth("2"), ` stroke-width="2"`},
		{"stroke-linecap", svg.StrokeLinecap("round"), ` stroke-linecap="round"`},
		{"stroke-linejoin", svg.StrokeLinejoin("round"), ` stroke-linejoin="round"`},
		{"d", svg.D("M0 0"), ` d="M0 0"`},
		{"cx", svg.Cx("5"), ` cx="5"`},
		{"cy", svg.Cy("5"), ` cy="5"`},
		{"r", svg.R("5"), ` r="5"`},
		{"x", svg.X("5"), ` x="5"`},
		{"y", svg.Y("5"), ` y="5"`},
		{"width", svg.Width("20"), ` width="20"`},
		{"height", svg.Height("20"), ` height="20"`},
		{"points", svg.Points("0,0 1,1"), ` points="0,0 1,1"`},
		{"transform", svg.Transform("rotate(45)"), ` transform="rotate(45)"`},
		{"opacity", svg.Opacity("0.5"), ` opacity="0.5"`},
		{"href", svg.Href("#icon"), ` href="#icon"`},
		{"id", svg.Id("icon"), ` id="icon"`},
		{"class", svg.Class("icon"), ` class="icon"`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := renderNode(t, tt.node); got != tt.want {
				t.Fatalf("attribute = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestAttributeEscaping(t *testing.T) {
	tests := []struct {
		name string
		node g.Node
		want string
	}{
		{
			name: "quotes and angle brackets",
			node: svg.Fill(`"><script>`),
			want: ` fill="&#34;&gt;&lt;script&gt;"`,
		},
		{
			name: "apostrophe and ampersand",
			node: svg.Stroke(`a&'b`),
			want: ` stroke="a&amp;&#39;b"`,
		},
		{
			name: "escape hatch value",
			node: svg.Attr("data-note", `"><script>`),
			want: ` data-note="&#34;&gt;&lt;script&gt;"`,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := renderNode(t, tt.node); got != tt.want {
				t.Fatalf("attribute = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestTextEscaping(t *testing.T) {
	got := renderNode(t, svg.Text(g.Text(`<b>&`)))
	want := "<text>&lt;b&gt;&amp;</text>"
	if got != want {
		t.Fatalf("text = %q, want %q", got, want)
	}
}

func TestAttrEscapeHatch(t *testing.T) {
	if got := renderNode(t, svg.Attr("stroke-dasharray", "1 2")); got != ` stroke-dasharray="1 2"` {
		t.Fatalf("Attr() = %q", got)
	}
	if got := renderNode(t, svg.Attr("focusable", "false")); got != ` focusable="false"` {
		t.Fatalf("Attr() = %q", got)
	}
}

func TestAttrPreservesNameCasing(t *testing.T) {
	names := []string{
		"preserveAspectRatio",
		"gradientUnits",
		"patternUnits",
		"clipPathUnits",
		"xlink:href",
		"stroke-dasharray",
	}
	for _, name := range names {
		t.Run(name, func(t *testing.T) {
			got := renderNode(t, svg.Attr(name, "value"))
			want := " " + name + `="value"`
			if got != want {
				t.Fatalf("Attr(%q) = %q, want %q", name, got, want)
			}
		})
	}
}

func TestAttrPanicsOnInvalidName(t *testing.T) {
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
			assertPanic(t, "svg:", func() { svg.Attr(name, "value") })
		})
	}
}

func TestNesting(t *testing.T) {
	node := svg.Svg(
		svg.ViewBox("0 0 24 24"),
		svg.G(
			svg.Circle(svg.Cx("5"), svg.Cy("5"), svg.R("4")),
			svg.Path(svg.D("M0 0L24 24")),
		),
	)
	want := `<svg viewBox="0 0 24 24"><g><circle cx="5" cy="5" r="4"></circle><path d="M0 0L24 24"></path></g></svg>`
	if got := renderNode(t, node); got != want {
		t.Fatalf("nested = %q, want %q", got, want)
	}
}

func TestEmbeddedInHTML(t *testing.T) {
	icon := svg.Svg(
		svg.Xmlns("http://www.w3.org/2000/svg"),
		svg.Width("20"),
		svg.Height("20"),
		svg.ViewBox("0 0 24 24"),
		svg.Fill("none"),
		svg.Stroke("currentColor"),
		svg.Path(svg.D("M0 0L24 24")),
	)
	page := h.HTML(h.Body(h.Span(g.Attr("class", "icon"), icon)))

	body, err := render.HTML(context.Background(), page)
	if err != nil {
		t.Fatalf("render HTML: %v", err)
	}
	got := string(body)
	if !strings.Contains(got, `<span class="icon"><svg xmlns="http://www.w3.org/2000/svg"`) {
		t.Fatalf("page does not contain inline SVG: %s", got)
	}
	if !strings.Contains(got, `<path d="M0 0L24 24"></path></svg></span>`) {
		t.Fatalf("page does not contain the icon path: %s", got)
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
