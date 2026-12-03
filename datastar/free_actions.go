package datastar

import (
	"math"
	"reflect"
	"strconv"
	"strings"
)

// ClipboardOption configures one clipboard action.
type ClipboardOption func(*clipboardConfig)

type clipboardConfig struct {
	base64 bool
}

// WithClipboardBase64 marks the copied text as base64-encoded data.
func WithClipboardBase64() ClipboardOption {
	return func(c *clipboardConfig) { c.base64 = true }
}

// Clipboard builds a Datastar @clipboard action.
func Clipboard(text string, opts ...ClipboardOption) string {
	var cfg clipboardConfig
	for _, opt := range opts {
		opt(&cfg)
	}
	var b strings.Builder
	b.WriteString("@clipboard(")
	b.WriteString(quoteJSString(text))
	if cfg.base64 {
		b.WriteString(", true")
	}
	b.WriteByte(')')
	return b.String()
}

// IntlType is a value formatter supported by the Datastar @intl action.
type IntlType string

// Supported internationalization value types.
const (
	IntlDateTime     IntlType = "datetime"
	IntlNumber       IntlType = "number"
	IntlPluralRules  IntlType = "pluralRules"
	IntlRelativeTime IntlType = "relativeTime"
	IntlList         IntlType = "list"
	IntlDisplayNames IntlType = "displayNames"
)

// IntlOption configures one @intl action.
type IntlOption func(*intlConfig)

type intlConfig struct {
	options    map[string]any
	hasOptions bool
	locales    []string
	hasLocale  bool
}

// WithIntlOptions passes formatter options. String values are data and are
// quoted; numbers and booleans render as JavaScript literals.
func WithIntlOptions(options map[string]any) IntlOption {
	return func(c *intlConfig) {
		c.options = options
		c.hasOptions = true
	}
}

// WithIntlLocale sets one or more locales for the formatter.
func WithIntlLocale(locales ...string) IntlOption {
	return func(c *intlConfig) {
		c.locales = append([]string(nil), locales...)
		c.hasLocale = true
	}
}

// Intl builds a Datastar @intl action. The value is a trusted JavaScript
// expression, not a string.
func Intl(kind IntlType, value string, opts ...IntlOption) string {
	validateIntlType(kind)
	if value == "" {
		panic("datastar: intl value is required")
	}
	var cfg intlConfig
	for _, opt := range opts {
		opt(&cfg)
	}

	parts := []string{quoteJSString(string(kind)), value}
	if cfg.hasOptions {
		parts = append(parts, encodeIntlOptions(cfg.options))
	} else if cfg.hasLocale {
		parts = append(parts, "undefined")
	}
	if cfg.hasLocale {
		parts = append(parts, encodeLocales(cfg.locales))
	}
	return "@intl(" + strings.Join(parts, ", ") + ")"
}

func validateIntlType(kind IntlType) {
	switch kind {
	case IntlDateTime, IntlNumber, IntlPluralRules, IntlRelativeTime, IntlList, IntlDisplayNames:
		return
	}
	panic("datastar: unknown intl type " + strconv.Quote(string(kind)))
}

func encodeIntlOptions(options map[string]any) string {
	if options == nil {
		return "{}"
	}
	return literalValue(reflect.ValueOf(options))
}

func encodeLocales(locales []string) string {
	if len(locales) == 0 {
		panic("datastar: intl locale is required")
	}
	if len(locales) == 1 {
		if locales[0] == "" {
			panic("datastar: intl locale must not be empty")
		}
		return quoteJSString(locales[0])
	}
	parts := make([]string, 0, len(locales))
	for _, locale := range locales {
		if locale == "" {
			panic("datastar: intl locale must not be empty")
		}
		parts = append(parts, quoteJSString(locale))
	}
	return "[" + strings.Join(parts, ", ") + "]"
}

// FitOption configures one @fit action.
type FitOption func(*fitConfig)

type fitConfig struct {
	clamp bool
	round bool
}

// WithFitClamp clamps the remapped value to the new range.
func WithFitClamp() FitOption {
	return func(c *fitConfig) { c.clamp = true }
}

// WithFitRound rounds the remapped value.
func WithFitRound() FitOption {
	return func(c *fitConfig) { c.round = true }
}

// Fit builds a Datastar @fit action that remaps a numeric expression from one
// range to another.
func Fit(expression string, oldMin, oldMax, newMin, newMax float64, opts ...FitOption) string {
	if expression == "" {
		panic("datastar: fit expression is required")
	}
	bounds := []struct {
		name  string
		value float64
	}{
		{"old min", oldMin},
		{"old max", oldMax},
		{"new min", newMin},
		{"new max", newMax},
	}
	for _, bound := range bounds {
		if math.IsNaN(bound.value) || math.IsInf(bound.value, 0) {
			panic("datastar: fit " + bound.name + " must be finite")
		}
	}
	var cfg fitConfig
	for _, opt := range opts {
		opt(&cfg)
	}
	return "@fit(" + expression + ", " +
		formatNumber(oldMin) + ", " + formatNumber(oldMax) + ", " +
		formatNumber(newMin) + ", " + formatNumber(newMax) + ", " +
		strconv.FormatBool(cfg.clamp) + ", " + strconv.FormatBool(cfg.round) + ")"
}

func formatNumber(value float64) string {
	return strconv.FormatFloat(value, 'g', -1, 64)
}

// Peek builds a Datastar @peek action that reads an expression without
// subscribing to its signals.
func Peek(expression string) string {
	if expression == "" {
		panic("datastar: peek expression is required")
	}
	return "@peek(" + expression + ")"
}

// FilterOption configures include and exclude patterns for a bulk signal
// action.
type FilterOption func(*signalFilters)

// WithFilterInclude limits the action to signals matching pattern.
func WithFilterInclude(pattern string) FilterOption {
	return func(filters *signalFilters) { filters.setInclude(pattern) }
}

// WithFilterExclude skips signals matching pattern.
func WithFilterExclude(pattern string) FilterOption {
	return func(filters *signalFilters) { filters.setExclude(pattern) }
}

// SetAll builds a Datastar @setAll action that assigns value to matching
// signals. The value is a trusted JavaScript expression.
func SetAll(value string, opts ...FilterOption) string {
	if value == "" {
		panic("datastar: setAll value is required")
	}
	action := "@setAll(" + value
	if filters, ok := bulkFilters(opts).object(); ok {
		action += ", " + filters
	}
	return action + ")"
}

// ToggleAll builds a Datastar @toggleAll action that flips matching boolean
// signals.
func ToggleAll(opts ...FilterOption) string {
	action := "@toggleAll("
	if filters, ok := bulkFilters(opts).object(); ok {
		action += filters
	}
	return action + ")"
}

func bulkFilters(opts []FilterOption) signalFilters {
	var filters signalFilters
	for _, opt := range opts {
		opt(&filters)
	}
	return filters
}
