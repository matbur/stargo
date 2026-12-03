package markup

import (
	"fmt"
	"sort"
	"strings"

	g "maragu.dev/gomponents"
)

// Class is a conditional class token built by If.
type Class struct {
	Name string
	On   bool
}

// If returns a class token that renders when on is true.
func If(name string, on bool) Class {
	return Class{Name: name, On: on}
}

// Classes composes one class attribute from ordered tokens.
//
// Accepted values are string, []string, map[string]bool, Class, and nil.
// Strings and slices render in argument order, a map renders its true names in
// sorted key order, and a Class renders when On is true. Empty tokens are
// skipped and duplicate tokens are kept. The value is escaped by gomponents.
//
// Classes panics on any other value type.
func Classes(values ...any) g.Node {
	tokens := make([]string, 0, len(values))
	for _, value := range values {
		switch v := value.(type) {
		case nil:
			continue
		case string:
			tokens = appendClass(tokens, v)
		case []string:
			for _, token := range v {
				tokens = appendClass(tokens, token)
			}
		case map[string]bool:
			names := make([]string, 0, len(v))
			for name, on := range v {
				if on {
					names = append(names, name)
				}
			}
			sort.Strings(names)
			for _, name := range names {
				tokens = appendClass(tokens, name)
			}
		case Class:
			if v.On {
				tokens = appendClass(tokens, v.Name)
			}
		default:
			panic(fmt.Sprintf("markup: unsupported class value of type %T", value))
		}
	}
	return g.Attr("class", strings.Join(tokens, " "))
}

func appendClass(tokens []string, token string) []string {
	if token == "" {
		return tokens
	}
	return append(tokens, token)
}
