package csrf

import (
	"crypto/rand"
	"encoding/base64"
	"errors"

	g "maragu.dev/gomponents"
	h "maragu.dev/gomponents/html"

	"github.com/matbur/stargo/session"
)

// DefaultFieldName is the hidden input name the middleware reads.
const DefaultFieldName = "csrf_token"

// DefaultHeaderName is the request header the middleware reads first.
const DefaultHeaderName = "X-CSRF-Token"

// sessionKey is where the token lives in the session data map.
const sessionKey = "csrf.token"

// ErrNoSession is returned when a token or field is requested without a
// session.
var ErrNoSession = errors.New("csrf: no session")

// Token returns the session's CSRF token, generating and storing one on first
// use.
//
// The token is 32 random bytes encoded as unpadded base64url. It stays the same
// for the lifetime of the session, so parallel tabs and back-button resubmits
// keep working.
func Token(s *session.Session) (string, error) {
	if s == nil {
		return "", ErrNoSession
	}
	if token, ok := session.Value[string](s, sessionKey); ok && token != "" {
		return token, nil
	}
	token, err := newToken()
	if err != nil {
		return "", err
	}
	s.Set(sessionKey, token)
	return token, nil
}

// Field returns the token as a hidden form input.
//
// The value is rendered by gomponents, so it is escaped like any other
// attribute. Add the node inside the form that submits an unsafe method.
func Field(s *session.Session) (g.Node, error) {
	token, err := Token(s)
	if err != nil {
		return nil, err
	}
	return h.Input(h.Type("hidden"), h.Name(DefaultFieldName), h.Value(token)), nil
}

func newToken() (string, error) {
	buffer := make([]byte, 32)
	if _, err := rand.Read(buffer); err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(buffer), nil
}
