package datastar

import (
	g "maragu.dev/gomponents"
	h "maragu.dev/gomponents/html"
)

// CDNURL is the pinned Datastar browser module.
const CDNURL = "https://cdn.jsdelivr.net/gh/starfederation/datastar@v1.0.5/bundles/datastar.js"

// ModuleScript renders the Datastar module script tag.
//
// Without an argument it loads CDNURL. Pass one source URL to load a
// self-hosted or differently versioned bundle instead. An empty source panics.
func ModuleScript(source ...string) g.Node {
	if len(source) > 1 {
		panic("datastar: ModuleScript accepts at most one source")
	}
	url := CDNURL
	if len(source) == 1 {
		url = source[0]
	}
	if url == "" {
		panic("datastar: module script source is required")
	}
	return h.Script(h.Type("module"), h.Src(url))
}
