package datastar

import "net/http"

// IsDatastar reports whether request was sent by Datastar.
//
// Datastar adds a Datastar-Request header to its fetch actions. Branch on this
// when a page request and a Datastar request share one handler: answer the
// Datastar request with an SSE patch or navigation, and the page request with
// HTML or a redirect.
func IsDatastar(request *http.Request) bool {
	return request != nil && request.Header.Get("Datastar-Request") != ""
}
