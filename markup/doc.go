// Package markup builds common HTML attributes and trusted comments from
// typed inputs.
//
// Classes composes a class list, with ordered strings and conditional values:
//
//	markup.Classes("message", markup.If("own", isOwn))
//	markup.Classes("card", []string{"padded"}, map[string]bool{"active": active})
//
// Styles renders a CSS declaration map in sorted property order and rejects
// values that could leave their declaration:
//
//	markup.Styles(map[string]string{"color": color, "font-size": "16px"})
//
// Aria and Data render prefixed attribute maps in sorted name order:
//
//	markup.Aria(map[string]string{"expanded": "true"})
//	markup.Data(map[string]string{"message-id": id})
//
// Comment renders a trusted HTML comment with a safe default that cannot
// produce a double hyphen or an early comment close:
//
//	markup.Comment("build 42")
//
// Class tokens, attribute names, CSS property names, and comment content are
// trusted programmer input, but names and CSS shapes are validated and every
// value is escaped by gomponents. Never pass user-controlled text as an
// attribute name, a CSS property name, or raw markup. Validate untrusted style
// values before passing them, because Styles panics on an invalid shape. Raw
// markup stays explicit through g.Raw.
//
// The helpers are intentionally small. They do not parse CSS, merge utility
// classes, sanitize HTML or CSS, or compile templates.
package markup
