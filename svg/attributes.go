package svg

import (
	"fmt"
	"strings"
	"unicode"
	"unicode/utf8"

	g "maragu.dev/gomponents"
)

// Attr renders a custom SVG attribute.
//
// The name is trusted programmer input but is validated before rendering.
// Attr panics on an empty name, invalid UTF-8, a control character, whitespace,
// or one of " ' < > / = & ` \. The value is escaped by gomponents.
func Attr(name string, value ...string) g.Node {
	validateAttributeName(name)
	return g.Attr(name, value...)
}

// ViewBox renders the viewBox attribute.
func ViewBox(value string) g.Node { return g.Attr("viewBox", value) }

// Xmlns renders the xmlns attribute.
func Xmlns(value string) g.Node { return g.Attr("xmlns", value) }

// Fill renders the fill attribute.
func Fill(value string) g.Node { return g.Attr("fill", value) }

// Stroke renders the stroke attribute.
func Stroke(value string) g.Node { return g.Attr("stroke", value) }

// StrokeWidth renders the stroke-width attribute.
func StrokeWidth(value string) g.Node { return g.Attr("stroke-width", value) }

// StrokeLinecap renders the stroke-linecap attribute.
func StrokeLinecap(value string) g.Node { return g.Attr("stroke-linecap", value) }

// StrokeLinejoin renders the stroke-linejoin attribute.
func StrokeLinejoin(value string) g.Node { return g.Attr("stroke-linejoin", value) }

// D renders the d attribute.
func D(value string) g.Node { return g.Attr("d", value) }

// Cx renders the cx attribute.
func Cx(value string) g.Node { return g.Attr("cx", value) }

// Cy renders the cy attribute.
func Cy(value string) g.Node { return g.Attr("cy", value) }

// R renders the r attribute.
func R(value string) g.Node { return g.Attr("r", value) }

// X renders the x attribute.
func X(value string) g.Node { return g.Attr("x", value) }

// Y renders the y attribute.
func Y(value string) g.Node { return g.Attr("y", value) }

// Width renders the width attribute.
func Width(value string) g.Node { return g.Attr("width", value) }

// Height renders the height attribute.
func Height(value string) g.Node { return g.Attr("height", value) }

// Points renders the points attribute.
func Points(value string) g.Node { return g.Attr("points", value) }

// Transform renders the transform attribute.
func Transform(value string) g.Node { return g.Attr("transform", value) }

// Opacity renders the opacity attribute.
func Opacity(value string) g.Node { return g.Attr("opacity", value) }

// Href renders the href attribute.
func Href(value string) g.Node { return g.Attr("href", value) }

// Id renders the id attribute.
func Id(value string) g.Node { return g.Attr("id", value) }

// Class renders the class attribute.
func Class(value string) g.Node { return g.Attr("class", value) }

func validateAttributeName(name string) {
	if name == "" {
		panic("svg: attribute name is required")
	}
	if !utf8.ValidString(name) {
		panic(fmt.Sprintf("svg: invalid attribute name %q: invalid UTF-8", name))
	}
	for _, r := range name {
		if r < 0x20 || r == 0x7f || unicode.IsControl(r) || unicode.IsSpace(r) || strings.ContainsRune("\"'<>/=&`\\", r) {
			panic(fmt.Sprintf("svg: invalid attribute name %q", name))
		}
	}
}
