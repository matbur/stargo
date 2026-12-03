package datastar

import (
	"strconv"
	"time"
)

// RafOption configures one animation frame listener.
type RafOption func(*rafConfig)

type rafConfig struct {
	throttle    Timing
	hasThrottle bool
}

// WithRafThrottle throttles the listener by d.
func WithRafThrottle(d time.Duration, opts ...TimingOption) RafOption {
	return func(c *rafConfig) {
		c.throttle = Throttle(d, opts...)
		c.hasThrottle = true
	}
}

// WithRafThrottleTiming throttles the listener with a typed timing value.
func WithRafThrottleTiming(t Timing) RafOption {
	return func(c *rafConfig) {
		c.throttle = t.expect(timingThrottle, "WithRafThrottleTiming")
		c.hasThrottle = true
	}
}

// OnRaf renders a data-on-raf attribute with the standard data- prefix.
func OnRaf(expression string, opts ...RafOption) Attribute {
	return Default().OnRaf(expression, opts...)
}

// OnRaf renders a listener that runs on every animation frame.
//
// The expression is trusted JavaScript and is HTML-escaped as an attribute
// value. Invalid options panic.
func (a Attributes) OnRaf(expression string, opts ...RafOption) Attribute {
	var cfg rafConfig
	for _, opt := range opts {
		opt(&cfg)
	}
	modifiers := make([]string, 0, 1)
	if cfg.hasThrottle {
		modifiers = append(modifiers, cfg.throttle.modifier())
	}
	return a.named(modifierName("on-raf", modifiers), expression)
}

// ResizeOption configures one resize listener.
type ResizeOption func(*resizeConfig)

type resizeConfig struct {
	debounce    Timing
	hasDebounce bool
	throttle    Timing
	hasThrottle bool
}

// WithResizeDebounce debounces the listener by d.
func WithResizeDebounce(d time.Duration, opts ...TimingOption) ResizeOption {
	return func(c *resizeConfig) {
		c.debounce = Debounce(d, opts...)
		c.hasDebounce = true
	}
}

// WithResizeDebounceTiming debounces the listener with a typed timing value.
func WithResizeDebounceTiming(t Timing) ResizeOption {
	return func(c *resizeConfig) {
		c.debounce = t.expect(timingDebounce, "WithResizeDebounceTiming")
		c.hasDebounce = true
	}
}

// WithResizeThrottle throttles the listener by d.
func WithResizeThrottle(d time.Duration, opts ...TimingOption) ResizeOption {
	return func(c *resizeConfig) {
		c.throttle = Throttle(d, opts...)
		c.hasThrottle = true
	}
}

// WithResizeThrottleTiming throttles the listener with a typed timing value.
func WithResizeThrottleTiming(t Timing) ResizeOption {
	return func(c *resizeConfig) {
		c.throttle = t.expect(timingThrottle, "WithResizeThrottleTiming")
		c.hasThrottle = true
	}
}

// OnResize renders a data-on-resize attribute with the standard data- prefix.
func OnResize(expression string, opts ...ResizeOption) Attribute {
	return Default().OnResize(expression, opts...)
}

// OnResize renders a listener that reacts to element resize.
//
// The expression is trusted JavaScript and is HTML-escaped as an attribute
// value. Invalid options panic.
func (a Attributes) OnResize(expression string, opts ...ResizeOption) Attribute {
	var cfg resizeConfig
	for _, opt := range opts {
		opt(&cfg)
	}
	modifiers := make([]string, 0, 2)
	if cfg.hasDebounce {
		modifiers = append(modifiers, cfg.debounce.modifier())
	}
	if cfg.hasThrottle {
		modifiers = append(modifiers, cfg.throttle.modifier())
	}
	return a.named(modifierName("on-resize", modifiers), expression)
}

// QueryStringOption configures one URL query synchronization attribute.
type QueryStringOption func(*queryStringConfig)

type queryStringConfig struct {
	filters     signalFilters
	filterEmpty bool
	history     bool
}

// WithQueryStringInclude syncs only signals matching pattern.
func WithQueryStringInclude(pattern string) QueryStringOption {
	return func(c *queryStringConfig) { c.filters.setInclude(pattern) }
}

// WithQueryStringExclude skips signals matching pattern.
func WithQueryStringExclude(pattern string) QueryStringOption {
	return func(c *queryStringConfig) { c.filters.setExclude(pattern) }
}

// WithQueryStringFilterEmpty omits empty values from the URL.
func WithQueryStringFilterEmpty() QueryStringOption {
	return func(c *queryStringConfig) { c.filterEmpty = true }
}

// WithQueryStringHistory adds URL history entries instead of replacing the
// current one.
func WithQueryStringHistory() QueryStringOption {
	return func(c *queryStringConfig) { c.history = true }
}

// QueryString renders a data-query-string attribute with the standard data-
// prefix.
func QueryString(opts ...QueryStringOption) Attribute {
	return Default().QueryString(opts...)
}

// QueryString renders an attribute that syncs signals with the URL.
//
// Patterns are trusted regular expressions; an invalid pattern panics.
func (a Attributes) QueryString(opts ...QueryStringOption) Attribute {
	var cfg queryStringConfig
	for _, opt := range opts {
		opt(&cfg)
	}
	modifiers := make([]string, 0, 2)
	if cfg.filterEmpty {
		modifiers = append(modifiers, "filter")
	}
	if cfg.history {
		modifiers = append(modifiers, "history")
	}
	suffix := modifierName("query-string", modifiers)
	if filters, ok := cfg.filters.object(); ok {
		return a.named(suffix, filters)
	}
	return a.bareNamed(suffix)
}

// ReplaceURL renders a data-replace-url attribute with the standard data-
// prefix.
func ReplaceURL(expression string) Attribute {
	return Default().ReplaceURL(expression)
}

// ReplaceURL renders an attribute that replaces the current browser URL from
// a trusted JavaScript expression.
func (a Attributes) ReplaceURL(expression string) Attribute {
	return a.named("replace-url", expression)
}

// ViewTransition renders a data-view-transition attribute with the standard
// data- prefix.
func ViewTransition(expression string) Attribute {
	return Default().ViewTransition(expression)
}

// ViewTransition renders an attribute that sets the element's
// view-transition-name from a trusted JavaScript expression.
func (a Attributes) ViewTransition(expression string) Attribute {
	return a.named("view-transition", expression)
}

// ScrollBehavior is a scroll-into-view behavior value.
type ScrollBehavior string

// Supported scroll behaviors.
const (
	ScrollAuto    ScrollBehavior = "auto"
	ScrollSmooth  ScrollBehavior = "smooth"
	ScrollInstant ScrollBehavior = "instant"
)

// ScrollAlign is a scroll-into-view alignment value.
type ScrollAlign string

// Supported scroll alignments.
const (
	ScrollStart   ScrollAlign = "start"
	ScrollCenter  ScrollAlign = "center"
	ScrollEnd     ScrollAlign = "end"
	ScrollNearest ScrollAlign = "nearest"
)

// ScrollIntoViewOption configures one scroll-into-view attribute.
type ScrollIntoViewOption func(*scrollIntoViewConfig)

type scrollIntoViewConfig struct {
	behavior      ScrollBehavior
	hasBehavior   bool
	horizontal    ScrollAlign
	hasHorizontal bool
	vertical      ScrollAlign
	hasVertical   bool
	focus         bool
}

// WithScrollBehavior sets the scroll behavior.
func WithScrollBehavior(behavior ScrollBehavior) ScrollIntoViewOption {
	return func(c *scrollIntoViewConfig) {
		validateScrollBehavior(behavior)
		c.behavior = behavior
		c.hasBehavior = true
	}
}

// WithScrollHorizontal sets the horizontal alignment.
func WithScrollHorizontal(alignment ScrollAlign) ScrollIntoViewOption {
	return func(c *scrollIntoViewConfig) {
		validateScrollAlign("horizontal", alignment)
		c.horizontal = alignment
		c.hasHorizontal = true
	}
}

// WithScrollVertical sets the vertical alignment.
func WithScrollVertical(alignment ScrollAlign) ScrollIntoViewOption {
	return func(c *scrollIntoViewConfig) {
		validateScrollAlign("vertical", alignment)
		c.vertical = alignment
		c.hasVertical = true
	}
}

// WithScrollFocus focuses the element after scrolling it into view.
func WithScrollFocus() ScrollIntoViewOption {
	return func(c *scrollIntoViewConfig) { c.focus = true }
}

// ScrollIntoView renders a data-scroll-into-view attribute with the standard
// data- prefix.
func ScrollIntoView(opts ...ScrollIntoViewOption) Attribute {
	return Default().ScrollIntoView(opts...)
}

// ScrollIntoView renders an attribute that scrolls the element into view.
//
// Invalid behavior or alignment values panic.
func (a Attributes) ScrollIntoView(opts ...ScrollIntoViewOption) Attribute {
	var cfg scrollIntoViewConfig
	for _, opt := range opts {
		opt(&cfg)
	}
	modifiers := make([]string, 0, 4)
	if cfg.hasBehavior {
		modifiers = append(modifiers, string(cfg.behavior))
	}
	if cfg.hasHorizontal {
		modifiers = append(modifiers, "h"+string(cfg.horizontal))
	}
	if cfg.hasVertical {
		modifiers = append(modifiers, "v"+string(cfg.vertical))
	}
	if cfg.focus {
		modifiers = append(modifiers, "focus")
	}
	return a.bareNamed(modifierName("scroll-into-view", modifiers))
}

func validateScrollBehavior(behavior ScrollBehavior) {
	switch behavior {
	case ScrollAuto, ScrollSmooth, ScrollInstant:
		return
	}
	panic("datastar: unknown scroll behavior " + strconv.Quote(string(behavior)))
}

func validateScrollAlign(axis string, alignment ScrollAlign) {
	switch alignment {
	case ScrollStart, ScrollCenter, ScrollEnd, ScrollNearest:
		return
	}
	panic("datastar: unknown " + axis + " scroll alignment " + strconv.Quote(string(alignment)))
}

// SignalOption configures one single signal patch.
type SignalOption func(*signalConfig)

type signalConfig struct {
	ifMissing bool
}

// WithSignalIfMissing creates only a signal that does not exist yet.
func WithSignalIfMissing() SignalOption {
	return func(c *signalConfig) { c.ifMissing = true }
}

// Signal renders a data-signals attribute with the standard data- prefix.
func Signal(name, expression string, opts ...SignalOption) Attribute {
	return Default().Signal(name, expression, opts...)
}

// Signal renders one signal patch from a trusted JavaScript expression.
//
// The expression is not data: use Signals for JSON values. A dotted name
// expands into a nested object.
func (a Attributes) Signal(name, expression string, opts ...SignalOption) Attribute {
	if expression == "" {
		panic("datastar: signal expression is required")
	}
	var cfg signalConfig
	for _, opt := range opts {
		opt(&cfg)
	}
	validateSignalName(name)
	payload := expandSignalPaths(map[string]any{name: "(" + expression + ")"})
	suffix := "signals"
	if cfg.ifMissing {
		suffix += "__ifmissing"
	}
	return a.named(suffix, encodeJSObject(payload))
}
