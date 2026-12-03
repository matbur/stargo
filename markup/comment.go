package markup

import (
	"strings"

	g "maragu.dev/gomponents"
)

// commentEscaper removes NUL, every hyphen, and every greater-than sign so the
// content cannot end the comment early or contain a double hyphen.
var commentEscaper = strings.NewReplacer(
	"\x00", "\uFFFD",
	"-", "&#45;",
	">", "&gt;",
)

// Comment renders content as a trusted HTML comment.
//
// The safe default encodes every hyphen and greater-than sign, so the content
// cannot contain -- or an early --> close.
// Invalid UTF-8 bytes and NUL become U+FFFD, so the output stays valid HTML.
// HTML parsers do not decode entities inside comments, so the comment text
// reads back literally as those entities.
// Use g.Raw only when you control the exact bytes and have validated them.
func Comment(content string) g.Node {
	content = strings.ToValidUTF8(content, "\uFFFD")
	return g.Raw("<!--" + commentEscaper.Replace(content) + "-->")
}
