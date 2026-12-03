package datastar

import "strings"

// attrEscaper mirrors the replacements gomponents applies to attribute values.
var attrEscaper = strings.NewReplacer(
	"\x00", "\uFFFD",
	`"`, "&#34;",
	"'", "&#39;",
	"&", "&amp;",
	"<", "&lt;",
	">", "&gt;",
)

func escapeAttribute(value string) string {
	if !strings.ContainsAny(value, "\x00\"'&<>") {
		return value
	}
	return attrEscaper.Replace(value)
}

// quoteJSString renders value as a single-quoted JavaScript string literal.
//
// A backslash is written as \x5c, not \\, because Datastar's statement splitter
// treats the backslash before a closing quote as an escape without counting
// the preceding backslashes: a value that ends in a backslash would otherwise
// look like an unterminated string.
// A less-than sign is written as \x3c so the literal cannot close a script
// element early when it is embedded in page markup.
func quoteJSString(value string) string {
	if strings.IndexByte(value, 0) >= 0 {
		panic("datastar: value must not contain NUL")
	}
	var b strings.Builder
	b.Grow(len(value) + 2)
	b.WriteByte('\'')
	for _, r := range value {
		switch r {
		case '\\':
			b.WriteString(`\x5c`)
		case '<':
			b.WriteString(`\x3c`)
		case '\'':
			b.WriteString(`\'`)
		case '\n':
			b.WriteString(`\n`)
		case '\r':
			b.WriteString(`\r`)
		case '\u2028':
			b.WriteString(`\u2028`)
		case '\u2029':
			b.WriteString(`\u2029`)
		default:
			b.WriteRune(r)
		}
	}
	b.WriteByte('\'')
	return b.String()
}
