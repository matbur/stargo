package sse_test

import (
	"net/http"
	"testing"

	"github.com/matbur/stargo/sse"
)

func TestLastEventID(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name   string
		header string
		want   uint64
		ok     bool
	}{
		{name: "present", header: "42", want: 42, ok: true},
		{name: "absent", header: ""},
		{name: "zero", header: "0"},
		{name: "negative", header: "-1"},
		{name: "not a number", header: "event-7"},
		{name: "leading space", header: " 42"},
		{name: "overflow", header: "18446744073709551616"},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			request := &http.Request{Header: http.Header{}}
			if test.header != "" {
				request.Header.Set("Last-Event-ID", test.header)
			}

			cursor, ok := sse.LastEventID(request)
			if cursor != test.want || ok != test.ok {
				t.Fatalf("LastEventID() = %d, %v, want %d, %v", cursor, ok, test.want, test.ok)
			}
		})
	}
}

func TestLastEventIDNilRequest(t *testing.T) {
	t.Parallel()

	if cursor, ok := sse.LastEventID(nil); cursor != 0 || ok {
		t.Fatalf("LastEventID(nil) = %d, %v", cursor, ok)
	}
}
