package svg

import g "maragu.dev/gomponents"

// Svg renders the svg root element.
func Svg(children ...g.Node) g.Node { return g.El("svg", children...) }

// G renders a g group element.
func G(children ...g.Node) g.Node { return g.El("g", children...) }

// Defs renders a defs element.
func Defs(children ...g.Node) g.Node { return g.El("defs", children...) }

// Symbol renders a symbol element.
func Symbol(children ...g.Node) g.Node { return g.El("symbol", children...) }

// Use renders a use element.
func Use(children ...g.Node) g.Node { return g.El("use", children...) }

// ClipPath renders a clipPath element.
func ClipPath(children ...g.Node) g.Node { return g.El("clipPath", children...) }

// Mask renders a mask element.
func Mask(children ...g.Node) g.Node { return g.El("mask", children...) }

// Pattern renders a pattern element.
func Pattern(children ...g.Node) g.Node { return g.El("pattern", children...) }

// LinearGradient renders a linearGradient element.
func LinearGradient(children ...g.Node) g.Node { return g.El("linearGradient", children...) }

// RadialGradient renders a radialGradient element.
func RadialGradient(children ...g.Node) g.Node { return g.El("radialGradient", children...) }

// Stop renders a stop element.
func Stop(children ...g.Node) g.Node { return g.El("stop", children...) }

// Path renders a path element.
func Path(children ...g.Node) g.Node { return g.El("path", children...) }

// Circle renders a circle element.
func Circle(children ...g.Node) g.Node { return g.El("circle", children...) }

// Rect renders a rect element.
func Rect(children ...g.Node) g.Node { return g.El("rect", children...) }

// Line renders a line element.
func Line(children ...g.Node) g.Node { return g.El("line", children...) }

// Polyline renders a polyline element.
func Polyline(children ...g.Node) g.Node { return g.El("polyline", children...) }

// Polygon renders a polygon element.
func Polygon(children ...g.Node) g.Node { return g.El("polygon", children...) }

// Text renders a text element.
func Text(children ...g.Node) g.Node { return g.El("text", children...) }

// Title renders a title element.
func Title(children ...g.Node) g.Node { return g.El("title", children...) }

// Desc renders a desc element.
func Desc(children ...g.Node) g.Node { return g.El("desc", children...) }
