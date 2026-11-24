# Design

## Why a separate package

`session` exposes a generic data map and `auth` adds one typed value on top. Flash
is the same shape: policy over the session map, not a new store or a second
cookie. A `flash` package keeps that policy reusable and leaves `session`
generic. It imports `session` and the standard library only.

## Storage

One key, `flash.messages`, holding a JSON string:

```json
[{"kind":"success","text":"Signed in as demo."}]
```

`session.Record.Values` is values that durable stores serialize, and a slice of
structs would come back as `[]any` of `map[string]any` after a JSON round trip.
Storing the encoded string keeps one shape for every store, matches how `auth`
stores its user, and makes the bound and ordering trivial. The key is
unexported, so applications never depend on the encoding.

`Add` reads the string, appends, re-encodes, and writes it back through
`Session.Set`, which marks the session for saving. `Read` decodes, deletes the
key, and returns the messages. Every read is a drain:

- a redirect chain cannot repeat a notice on a refresh;
- a handler that forgets to read leaves the queue for the next page;
- concurrent requests on one session are serialized by the session mutex per
  call, but two readers are not atomic together. A session is normally bound to
  one browser tab flow, so the package documents exactly-once per read rather
  than promising cross-request atomicity.

## API

```go
type Kind string

const (
	KindInfo    Kind = "info"
	KindSuccess Kind = "success"
	KindWarning Kind = "warning"
	KindError   Kind = "error"
)

type Message struct {
	Kind Kind   `json:"kind"`
	Text string `json:"text"`
}

const MaxMessages = 8

var ErrNoSession = errors.New("flash: no session")

func Add(s *session.Session, kind Kind, text string) error
func Read(s *session.Session) []Message
```

- `Kind` is an open string; the constants cover the common cases and answer
  "what class do I render". An empty kind becomes `KindInfo`.
- `Add` trims the text and ignores an empty result. `ErrNoSession` matches the
  `auth` and `csrf` behaviour and tells a handler it forgot the session
  middleware.
- `Read` returns nil for a nil session, an absent key, or malformed JSON, and
  deletes the key when it exists.
- `MaxMessages` bounds growth; the oldest message is dropped first, so the most
  recent notice survives a handler that adds in a loop.

No rendering helper: markup and CSS classes belong to the application, and the
`csrf` precedent shows a helper is only worth it when the output has fixed
semantics (a hidden input). A `Message` renders in one line per kind.

## Example flow

`examples/auth`:

- A successful login adds a success flash before redirecting to `/`.
- The protected page reads the flash queue and renders it above the heading.
- Logout destroys the session, so it cannot carry a flash; the example does not
  pretend otherwise.
- A failed login still re-renders the form with an inline error, because no
  redirect happens and the error belongs next to the fields.

This covers both halves: a notice that must survive a redirect, and a message
that should stay inline.

## Out of scope

Server-side acknowledgement tokens, auto-expiry by age, deduplication, and a
gomponents renderer stay out. The queue is consumed on the next read, which is
the behaviour every example needs.
