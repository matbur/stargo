package flash

import (
	"encoding/json"
	"errors"
	"strings"

	"github.com/matbur/stargo/session"
)

// ErrNoSession is returned by Add without a session.
var ErrNoSession = errors.New("flash: no session")

// Kind classifies a message for rendering.
type Kind string

// Common message kinds. A Kind is an open string, so applications may use
// their own.
const (
	KindInfo    Kind = "info"
	KindSuccess Kind = "success"
	KindWarning Kind = "warning"
	KindError   Kind = "error"
)

// Message is one flash notice.
type Message struct {
	// Kind classifies the message for styling.
	Kind Kind `json:"kind"`
	// Text is the rendered notice.
	Text string `json:"text"`
}

// MaxMessages is the number of messages a queue keeps. Adding more drops the
// oldest.
const MaxMessages = 8

const key = "flash.messages"

// Add appends a message to the session queue.
//
// The text is trimmed, and empty or whitespace-only text is ignored. An empty
// kind becomes KindInfo.
func Add(s *session.Session, kind Kind, text string) error {
	if s == nil {
		return ErrNoSession
	}
	text = strings.TrimSpace(text)
	if text == "" {
		return nil
	}
	if kind == "" {
		kind = KindInfo
	}

	messages := stored(s)
	if len(messages) >= MaxMessages {
		messages = messages[len(messages)-MaxMessages+1:]
	}
	messages = append(messages, Message{Kind: kind, Text: text})
	return save(s, messages)
}

// Read returns the pending messages in order and removes them from the
// session.
//
// A nil session, an absent queue, or a malformed stored value returns no
// messages.
func Read(s *session.Session) []Message {
	if s == nil {
		return nil
	}
	messages := stored(s)
	if _, ok := s.Get(key); ok {
		s.Delete(key)
	}
	return messages
}

func stored(s *session.Session) []Message {
	raw, ok := session.Value[string](s, key)
	if !ok || raw == "" {
		return nil
	}
	var messages []Message
	if err := json.Unmarshal([]byte(raw), &messages); err != nil {
		return nil
	}
	return messages
}

func save(s *session.Session, messages []Message) error {
	payload, err := json.Marshal(messages)
	if err != nil {
		return err
	}
	s.Set(key, string(payload))
	return nil
}
