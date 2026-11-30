# Design

## Context

`Ctx` has no generic body reader, and `Serve` sets only a read-header timeout
and idle timeout. `forms.Read` and `signals.Read` each carry their own limit,
while a handler that reads `r.Body` directly has none. Roadmap item 6.3 asks for
one policy that bounds bodies before handler code, typed body errors, and
status mapping consistent with `HTTPError`.

## Decisions

### Policy shape and defaults

`RequestPolicy` is a plain value exported from the root package:

```go
type RequestPolicy struct {
	MaxBodyBytes      int64
	MaxHeaderBytes    int
	ReadHeaderTimeout time.Duration
	BodyTimeout       time.Duration
	IdleTimeout       time.Duration
	ShutdownTimeout   time.Duration
}
```

`DefaultRequestPolicy()` returns 10 MiB body, 1 MiB header, 5s read-header,
30s body, 120s idle, and 10s shutdown. `WithRequestPolicy` is an `App` option,
matching `WithTracer` and `WithName`. Zero keeps the default for every field
except `BodyTimeout`, where zero disables the timeout; a negative value panics
at construction. The defaults match the existing server and `forms` values
instead of introducing new ones.

### One body wrapper at the server boundary

`App.ServeHTTP` wraps each request body with an internal reader that enforces the
maximum and starts a timer for the body timeout. This placement is deliberate:
it covers `Ctx` handlers, `HandleFunc`, mounted `http.Handler`s, and middleware
that read the body, so a handler cannot bypass the cap by reading `r.Body`
directly. The timer closes the underlying body and records that the read timed
out, so a blocked read returns a timeout error instead of waiting for the
client.

The wrapper is constructed in `internal/request` because `forms` and `signals`
need the effective cap without importing the root package. The internal package
also carries the context key used to expose the cap to those readers.

`Serve` maps the policy onto `http.Server.MaxHeaderBytes` and the existing
timeout fields. `ServeOption`s run after the policy, so an explicit serve call
still wins, as it does today.

### Explicit limits and the policy cap

`Ctx.Body(limit)` and `Ctx.BodyJSON(target, limit)` take an explicit limit. The
effective limit is the smaller of the call limit and the policy cap; a zero
call limit means the policy cap alone. A content length above the effective
limit fails before reading. A `Ctx` flag makes the body single-read: after one
successful or failed read, a second call returns `ErrBodyConsumed`.

`forms.Read` keeps its options but computes its effective body limit as the
minimum of its configured limit and the policy cap supplied through the request
context. `signals.Read` does the same for its payload limit, so its 1 MiB
default stays in force under a larger policy cap, while a smaller policy cap
tightens both readers.

### Typed errors and status mapping

The root package exports sentinel errors:

```go
var (
	ErrBodyTooLarge          = errors.New("stargo: request body too large")
	ErrBodyTimeout           = errors.New("stargo: request body timeout")
	ErrBodyMalformed         = errors.New("stargo: malformed request body")
	ErrUnsupportedMediaType  = errors.New("stargo: unsupported request media type")
	ErrBodyConsumed          = errors.New("stargo: request body already read")
)
```

`handleError` checks `errors.Is` for these after `HTTPError`. Too large maps to
`413`, timeout to `408`, unsupported media type to `415`, and malformed to
`400`; a consumed body stays `500` because it is a handler bug, not client
input. `Span.Fail` and the existing `exception` event keep the underlying cause
for diagnosis.

`BodyJSON` accepts `application/json` and any `+json` suffix. It reports the
media type before reading, so a wrong content type does not consume the body.
Invalid JSON wraps `ErrBodyMalformed` with the decoder message.

### Timeout and close behavior

`sse.Stream` requests are unaffected: writes are never timed out, and the body
timer stops when the request body is closed by `net/http` at handler
completion. A streaming handler that never reads a request body sees no read
deadline. `http.NoBody` requests skip the wrapper entirely.

## Risks and trade-offs

- A default 30s body timeout changes behavior for very slow uploads. It is
  configurable through `WithRequestPolicy`; zero disables it.
- A global 10 MiB cap means an upload route raising `forms.WithMaxBytes` must
  also raise the policy cap. This is the intended single security boundary.
- Wrapping the body in `ServeHTTP` adds an allocation per request with a body.
  Requests with `http.NoBody` and no content length skip the wrapper.

## Validation

Tests cover: default and explicit policy values, invalid negative values, the
header limit and timeout through `Serve`, direct body reads hitting the cap,
`Ctx.Body`/`BodyJSON` success and every error class, second reads, empty bodies,
the body timeout, policy adoption in `forms` and `signals`, and the example's
too-large signals response.
