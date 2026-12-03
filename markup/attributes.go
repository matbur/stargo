package markup

import (
	"fmt"
	"io"
	"sort"
	"strings"
	"unicode"
	"unicode/utf8"

	g "maragu.dev/gomponents"
)

// attributeGroup renders several attribute nodes in order.
type attributeGroup []g.Node

func (a attributeGroup) Render(w io.Writer) error {
	for _, node := range a {
		if err := node.Render(w); err != nil {
			return err
		}
	}
	return nil
}

func (attributeGroup) Type() g.NodeType {
	return g.AttributeType
}

// Aria renders an aria-* attribute for each map entry.
//
// Names render in sorted order with the aria- prefix, and values are escaped
// by gomponents. Aria panics when a name is empty or contains whitespace, a
// control character, or a character that could break out of the attribute
// position.
func Aria(attributes map[string]string) g.Node {
	return prefixed("aria", attributes)
}

// Data renders a data-* attribute for each map entry.
//
// Names render in sorted order with the data- prefix, and values are escaped
// by gomponents. Data panics when a name is empty or contains whitespace, a
// control character, or a character that could break out of the attribute
// position.
func Data(attributes map[string]string) g.Node {
	return prefixed("data", attributes)
}

func prefixed(prefix string, attributes map[string]string) g.Node {
	names := make([]string, 0, len(attributes))
	for name := range attributes {
		names = append(names, name)
	}
	sort.Strings(names)

	nodes := make(attributeGroup, 0, len(names))
	for _, name := range names {
		if name == "" {
			panic("markup: attribute name is required")
		}
		wireName := prefix + "-" + name
		mustAttributeName(wireName)
		value := attributes[name]
		validateAttributeValue(wireName, value)
		nodes = append(nodes, g.Attr(wireName, value))
	}
	return nodes
}

// ValidateAttributeName reports whether name is safe to place in an attribute
// position.
//
// A valid name is non-empty, valid UTF-8, and contains no control character,
// whitespace, or one of " ' < > / = & ` \. Other punctuation, including -,
// _, ., :, and @ is allowed.
func ValidateAttributeName(name string) error {
	if name == "" {
		return fmt.Errorf("markup: attribute name is required")
	}
	if !utf8.ValidString(name) {
		return fmt.Errorf("markup: invalid attribute name %q: invalid UTF-8", name)
	}
	for _, r := range name {
		if r < 0x20 || r == 0x7f || unicode.IsControl(r) || unicode.IsSpace(r) || strings.ContainsRune("\"'<>/=&`\\", r) {
			return fmt.Errorf("markup: invalid attribute name %q", name)
		}
	}
	return nil
}

func mustAttributeName(name string) {
	if err := ValidateAttributeName(name); err != nil {
		panic(err.Error())
	}
}

func validateAttributeValue(name, value string) {
	if !utf8.ValidString(value) || strings.IndexByte(value, 0) >= 0 {
		panic(fmt.Sprintf("markup: invalid value for attribute %q", name))
	}
}
