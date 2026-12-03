package redirect

import (
	"errors"
	"net/url"
	"strings"
)

var (
	// ErrControlCharacter is returned for CR, LF, another ASCII control
	// character, or DEL in a target.
	ErrControlCharacter = errors.New("redirect: target must not contain control characters")
	// ErrBackslash is returned for a literal backslash in a target.
	ErrBackslash = errors.New("redirect: target must not contain backslashes")
	// ErrUnsafeTarget is returned for an empty, relative, non-http(s), or
	// hostless target.
	ErrUnsafeTarget = errors.New("redirect: target must be an app-relative path or absolute http(s) URL")
)

const safeBytes = ":/%#?=@[]!$&'()*+,;-._~"

const hexDigits = "0123456789ABCDEF"

// Normalize validates target and returns a percent-encoded URL string.
//
// The accepted shapes are an app-relative path beginning with "/", a
// network-path reference such as "//api.example.com/v1", and an absolute
// http(s) URL with a host. Everything else is rejected. CR, LF, other ASCII
// control characters, and backslashes are rejected first, because they can
// change how a header or a browser interprets the target.
//
// Encoding preserves URL delimiters and an existing "%" escape, so an already
// encoded target is not double-encoded. Every other byte is percent-encoded.
func Normalize(target string) (string, error) {
	if target == "" {
		return "", ErrUnsafeTarget
	}
	for i := 0; i < len(target); i++ {
		if target[i] < 0x20 || target[i] == 0x7f {
			return "", ErrControlCharacter
		}
	}
	if strings.ContainsRune(target, '\\') {
		return "", ErrBackslash
	}

	if strings.HasPrefix(target, "/") {
		if strings.HasPrefix(target, "//") {
			parsed, err := url.Parse(target)
			if err != nil || parsed.Host == "" {
				return "", ErrUnsafeTarget
			}
		}
		return encode(target), nil
	}

	parsed, err := url.Parse(target)
	if err != nil {
		return "", ErrUnsafeTarget
	}
	switch strings.ToLower(parsed.Scheme) {
	case "http", "https":
	default:
		return "", ErrUnsafeTarget
	}
	if parsed.Host == "" {
		return "", ErrUnsafeTarget
	}
	return encode(target), nil
}

func encode(target string) string {
	var b strings.Builder
	b.Grow(len(target))
	for i := 0; i < len(target); i++ {
		c := target[i]
		if safeByte(c) {
			b.WriteByte(c)
			continue
		}
		b.WriteByte('%')
		b.WriteByte(hexDigits[c>>4])
		b.WriteByte(hexDigits[c&0x0f])
	}
	return b.String()
}

func safeByte(c byte) bool {
	if c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' {
		return true
	}
	return strings.IndexByte(safeBytes, c) >= 0
}
