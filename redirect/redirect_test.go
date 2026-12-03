package redirect_test

import (
	"errors"
	"testing"

	"github.com/matbur/stargo/redirect"
)

func TestNormalizeAcceptsSafeTargets(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name   string
		target string
		want   string
	}{
		{name: "app relative", target: "/dashboard", want: "/dashboard"},
		{name: "network path", target: "//api.example.com/v1/users", want: "//api.example.com/v1/users"},
		{
			name:   "absolute URL",
			target: "https://example.com/rooms/42?tab=members#top",
			want:   "https://example.com/rooms/42?tab=members#top",
		},
		{
			name:   "spaces",
			target: "/dashboard with spaces?tab=team settings#profile section",
			want:   "/dashboard%20with%20spaces?tab=team%20settings#profile%20section",
		},
		{name: "quote", target: `/a"b`, want: "/a%22b"},
		{name: "non ASCII", target: "/café", want: "/caf%C3%A9"},
		{name: "existing escape", target: "/a%20b", want: "/a%20b"},
		{name: "uppercase scheme", target: "HTTPS://EXAMPLE.COM/x", want: "HTTPS://EXAMPLE.COM/x"},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			got, err := redirect.Normalize(test.target)
			if err != nil {
				t.Fatalf("Normalize(%q) error = %v", test.target, err)
			}
			if got != test.want {
				t.Fatalf("Normalize(%q) = %q, want %q", test.target, got, test.want)
			}
		})
	}
}

func TestNormalizeRejectsUnsafeTargets(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name   string
		target string
		want   error
	}{
		{name: "empty", target: "", want: redirect.ErrUnsafeTarget},
		{name: "bare relative path", target: "login", want: redirect.ErrUnsafeTarget},
		{name: "javascript", target: "javascript:alert(1)", want: redirect.ErrUnsafeTarget},
		{name: "data", target: "data:text/html,x", want: redirect.ErrUnsafeTarget},
		{name: "ftp", target: "ftp://example.com/file", want: redirect.ErrUnsafeTarget},
		{name: "http without host", target: "http://", want: redirect.ErrUnsafeTarget},
		{name: "https with empty host", target: "https:///path", want: redirect.ErrUnsafeTarget},
		{name: "empty network path", target: "//", want: redirect.ErrUnsafeTarget},
		{name: "network path without host", target: "///path", want: redirect.ErrUnsafeTarget},
		{name: "CR", target: "/safe\rx", want: redirect.ErrControlCharacter},
		{name: "LF", target: "/safe\nx", want: redirect.ErrControlCharacter},
		{name: "NUL", target: "/safe\x00x", want: redirect.ErrControlCharacter},
		{name: "DEL", target: "/safe\x7fx", want: redirect.ErrControlCharacter},
		{name: "backslash", target: `/safe\evil`, want: redirect.ErrBackslash},
		{name: "leading backslash", target: `\\evil`, want: redirect.ErrBackslash},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			got, err := redirect.Normalize(test.target)
			if !errors.Is(err, test.want) {
				t.Fatalf("Normalize(%q) error = %v, want %v", test.target, err, test.want)
			}
			if got != "" {
				t.Fatalf("Normalize(%q) = %q, want no target", test.target, got)
			}
		})
	}
}
