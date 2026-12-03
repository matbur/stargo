package markup

import (
	"fmt"
	"sort"
	"strings"
	"unicode"
	"unicode/utf8"

	g "maragu.dev/gomponents"
)

// Styles renders a style attribute from a CSS declaration map.
//
// Properties render in sorted order, and each value is escaped by gomponents.
// Styles panics when a property name or value could end its declaration, open
// a block, start a comment, or leave a quote, parenthesis, or bracket open.
func Styles(declarations map[string]string) g.Node {
	properties := make([]string, 0, len(declarations))
	for property := range declarations {
		properties = append(properties, property)
	}
	sort.Strings(properties)

	parts := make([]string, 0, len(properties))
	for _, property := range properties {
		value := declarations[property]
		validateCSSProperty(property)
		validateCSSValue(property, value)
		parts = append(parts, property+":"+value+";")
	}
	return g.Attr("style", strings.Join(parts, ""))
}

func validateCSSProperty(property string) {
	if property == "" {
		panic("markup: CSS property name is required")
	}
	if !utf8.ValidString(property) {
		panic(fmt.Sprintf("markup: invalid CSS property name %q: invalid UTF-8", property))
	}
	if strings.HasPrefix(property, "@") {
		panic(fmt.Sprintf("markup: CSS property name %q must not be an at-rule", property))
	}
	if strings.Contains(property, "/*") || strings.Contains(property, "*/") {
		panic(fmt.Sprintf("markup: invalid CSS property name %q: comment", property))
	}
	for _, r := range property {
		if r == ':' || r == ';' || r == '{' || r == '}' || r == '\\' || r == 0 ||
			r == '"' || r == '\'' || r == '(' || r == ')' || r == '[' || r == ']' ||
			unicode.IsSpace(r) || unicode.IsControl(r) {
			panic(fmt.Sprintf("markup: invalid CSS property name %q", property))
		}
	}
}

func validateCSSValue(property, value string) {
	if !utf8.ValidString(value) || strings.IndexByte(value, 0) >= 0 {
		panic(fmt.Sprintf("markup: invalid CSS value for property %q", property))
	}
	if strings.Contains(value, "/*") || strings.Contains(value, "*/") {
		panic(fmt.Sprintf("markup: invalid CSS value for property %q: comment", property))
	}

	var quote rune
	parentheses := 0
	brackets := 0
	for _, r := range value {
		switch {
		case r == ';' || r == '{' || r == '}' || r == '\\':
			panic(fmt.Sprintf("markup: invalid CSS value for property %q: separator", property))
		case quote != 0:
			if r == quote {
				quote = 0
			} else if r == '\n' || r == '\r' || r == '\f' {
				panic(fmt.Sprintf("markup: invalid CSS value for property %q: line break in quote", property))
			}
		case r == '"' || r == '\'':
			quote = r
		case r == '(':
			parentheses++
		case r == ')':
			parentheses--
			if parentheses < 0 {
				panic(fmt.Sprintf("markup: invalid CSS value for property %q: unmatched parenthesis", property))
			}
		case r == '[':
			brackets++
		case r == ']':
			brackets--
			if brackets < 0 {
				panic(fmt.Sprintf("markup: invalid CSS value for property %q: unmatched bracket", property))
			}
		}
	}
	if quote != 0 {
		panic(fmt.Sprintf("markup: invalid CSS value for property %q: unclosed quote", property))
	}
	if parentheses != 0 {
		panic(fmt.Sprintf("markup: invalid CSS value for property %q: unclosed parenthesis", property))
	}
	if brackets != 0 {
		panic(fmt.Sprintf("markup: invalid CSS value for property %q: unclosed bracket", property))
	}
}
