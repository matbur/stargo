// Package svg builds inline SVG with gomponents nodes.
//
// The catalog is intentionally small and covers the elements the examples use:
//
//	Svg, G, Defs, Symbol, Use, ClipPath, Mask, Pattern, LinearGradient,
//	RadialGradient, Stop, Path, Circle, Rect, Line, Polyline, Polygon,
//	Text, Title, Desc
//
// Attribute helpers use the casing required by the SVG specification, for
// example ViewBox renders viewBox and StrokeWidth renders stroke-width.
//
// Element and attribute names are trusted programmer input. Attribute values
// and text are escaped by gomponents. Use Attr for an attribute outside the
// catalog; it validates the name and delegates escaping to gomponents. Raw
// markup stays explicit through g.Raw.
//
// Escaping prevents attribute breakout; it does not make a URL, event-handler,
// or style value safe, so keep those values trusted.
//
// The catalog is not full SVG coverage. Animation, filters, and SVG 2 mesh and
// hatch elements stay out until an example needs them.
//
// Elements render with explicit closing tags, so an empty path is
// <path></path>. That form is valid SVG both in an HTML document and in a
// standalone SVG document.
package svg
