package sse

import (
	"net/http"
	"strconv"
)

// LastEventID returns the relay cursor carried by the request's
// Last-Event-ID header.
//
// The second result reports whether the request carries a usable cursor.
// An absent, empty, zero, or malformed header reports false, so the caller
// starts the stream without replay.
func LastEventID(r *http.Request) (uint64, bool) {
	if r == nil {
		return 0, false
	}
	raw := r.Header.Get("Last-Event-ID")
	if raw == "" {
		return 0, false
	}
	cursor, err := strconv.ParseUint(raw, 10, 64)
	if err != nil || cursor == 0 {
		return 0, false
	}
	return cursor, true
}
