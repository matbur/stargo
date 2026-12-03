# stargo

A small Go web framework modeled on [Stario](https://github.com/stariodev/stario):

- HTML built in Go with [gomponents](https://maragu.dev/gomponents), no adapter package.
- Live pages over Datastar Server-Sent Events.
- A process-local relay for waking live handlers.
- Human-readable console output in a terminal: startup, requests, shutdown.
- Opt-in whole-response compression with brotli, zstd, and gzip.
- A request body, header, and timeout policy applied before handlers.
- Request tracing as newline-delimited JSON, off by default.
- `net/http` underneath, with a framework-owned server lifecycle.

Go 1.27 or newer. The module has three direct dependencies: gomponents for
HTML, brotli, and zstd for response compression.

```sh
go get github.com/matbur/stargo
```

## Hello

A route handle is declared once and used both for registration and for links:

```go
var HOME = route.Get("/")

func home(c *stargo.Ctx) error {
	return c.HTML(h.Doctype(h.HTML(
		h.Head(h.TitleEl(g.Text("Hello"))),
		h.Body(h.H1(g.Text("Hello, Stargo"))),
	)))
}

func main() {
	app := stargo.New()
	defer app.Close()
	app.Handle(HOME, home)

	if err := app.ListenAndServe(":8080"); err != nil {
		log.Fatal(err)
	}
}
```

`c.HTML` accepts a gomponents node, a value implementing
`Render(context.Context, io.Writer) error`, a value implementing
`Render(io.Writer) error`, a `string`, or a `[]byte`. Strings and bytes are
trusted HTML and are written unchanged; escaping belongs to the renderer.

## The live-page model

A live page uses three routes:

| Route | Purpose |
|---|---|
| `GET /` | Render the complete document once. |
| `GET /live` | Own a long-lived SSE response for one browser connection. |
| `POST /command` | Read intent, change state, publish. Never render. |

Commands change state and publish a value. Live handlers subscribe, re-render,
and stream element patches. They never mutate shared state, so the same view
component serves both the initial page and every patch.

The runnable example in `examples/hello` is a counter:

```sh
make run
# open http://localhost:8080
```

Its routes:

```go
var (
	Home    = route.Get("/")
	Live    = route.Get("/live")
	Command = route.Post("/command")
)
```

The live handler opens a stream, subscribes to the relay, sends the current
view, then patches on each published value:

```go
stream, err := c.Stream()
subscription, err := hub.Subscribe(c.R.Context(), "counter")
defer subscription.Close()

stream.PatchElements(views.Counter(count),
	sse.WithSelector("#counter"), sse.WithMode(sse.ModeOuter))

for {
	_, value, err := subscription.Next(c.R.Context())
	stream.PatchElements(views.Counter(value),
		sse.WithSelector("#counter"), sse.WithMode(sse.ModeOuter))
}
```

SSE rules:

- One event is one buffered write followed by a flush.
- The protocol default `retry: 1000` is omitted from events.
- Selectors and event ids must not contain line breaks; event ids must not
  contain NUL. Violations return an error before anything is written.
- Streams compress with brotli, zstd, or gzip when the request advertises one.
  Q-values are honored, an explicit `q=0` refuses that encoding, and equal
  qualities prefer brotli, then zstd, then gzip. Each zstd response uses one
  encoder goroutine and a bounded window. Compression is skipped when the
  response already has a `Content-Encoding`, when the application sets
  `Cache-Control: no-transform`,
  and for `HEAD` requests. `Content-Type: text/event-stream` and
  `Cache-Control: no-cache` stay in place, and `Vary: Accept-Encoding` is
  added. Every event flushes the compressor and the connection.
- Compression starts with the first event; there is no size threshold, because
  a stream would have to delay its first event to measure one. To keep a
  response identity-encoded, add `no-transform` or strip `Accept-Encoding`
  before opening the stream.
- A proxy that buffers responses defeats streaming even when compressed. The
  stream sets `X-Accel-Buffering: no`; configure the proxy to pass
  `text/event-stream` through without buffering.
- A failed write marks the stream disconnected; the request span records
  `request.client_left` and is not marked failed.

Relay rules:

- Subjects are exact dotted strings. Patterns are exact, `prefix.*`, or `*`.
- Publish never blocks. Each subscription keeps at most one value per subject,
  so a slow browser sees the newest value rather than a backlog.
- `relay.MaxSize(n)` bounds pending subjects and drops the oldest;
  `relay.Latest()` is `MaxSize(1)`. Drops are counted in `Dropped()`.
- Every published value gets a cursor; `Publish` returns it.
- By default delivery is process-local: no durability and no cross-process
  fanout. `relay.NewWithTransport` adds a transport, described below.
- With `relay.WithHistory(n)` the relay retains the newest `n` events, and
  `relay.SubscribeFrom` replays the matching ones published after a cursor.
- `relay.WithPersistentHistory(store)` makes that window durable. The relay
  reloads it at construction, continues cursors after the newest stored event,
  and appends every local or injected event.

### Resuming a stream

A browser remembers the `id` of the last SSE event it saw and sends it back as
`Last-Event-ID` when it reconnects. `sse.LastEventID` turns that header into a
relay cursor:

```go
cursor, _ := sse.LastEventID(c.R)
subscription, err := hub.SubscribeFrom(ctx, "room.7.*", cursor)
if errors.Is(err, relay.ErrHistoryEvicted) {
	// The gap is gone: render the current page and subscribe live.
	subscription, err = hub.Subscribe(ctx, "room.7.*")
}
if err != nil {
	return err
}
defer subscription.Close()

for {
	event, err := subscription.NextEvent(ctx)
	if err != nil {
		return err
	}
	stream.PatchElements(view(event.Value),
		sse.WithSelector("#row"),
		sse.WithEventID(event.ID()))
}
```

Replay is at most once per subscription and in publication order; live values
still coalesce per subject. History is bounded, so a cursor older than the
retained window returns `ErrHistoryEvicted`; the handler then renders the full
state instead of silently patching a truncated gap. Patches must stay
idempotent, because a replayed value can be followed by a live value for the
same subject.

### Durable history

`relay.SQLHistoryStore` keeps the window in a SQL table through
`database/sql`, so a restart does not reset cursors or force every browser to
render from scratch. Append the option to the normal relay options:

```go
store, err := relay.NewSQLHistoryStore(database,
	relay.WithSQLHistoryScope("hub"),
)
if err != nil {
	return err
}
if err := store.EnsureSchema(ctx); err != nil {
	return err
}
hub, err := relay.Open[struct{}](ctx,
	relay.WithHistory(256),
	relay.WithPersistentHistory(store),
)
if err != nil {
	return err
}
defer hub.Close()
```

Durable history rules:

- `WithPersistentHistory` requires `WithHistory(n)` with `n > 0`; the size is
  both the in-memory ring and the store's retention bound.
- Construction loads the retained records and continues the cursor sequence.
  A cursor inside the stored window replays; one older than it still returns
  `ErrHistoryEvicted`. A load failure aborts `Open` instead of starting with a
  truncated window.
- Every local and injected event is appended with its local cursor. The append
  happens outside the relay lock; a store failure increments
  `HistoryFailures()` and is available from `HistoryError()` without stopping
  delivery.
- The SQL store supports SQLite and Postgres placeholders and column types,
  and a configurable table. Rows carry a scope, so a hub and its nodes can share
  one table with distinct scope names without mixing cursor sequences.
- `New` and `NewWithTransport` panic on a load failure. Use `relay.Open` or
  `relay.OpenWithTransport` when the store can fail.

## Cross-process relay

`relay.Transport` carries events between processes. A relay built with
`NewWithTransport` forwards its local publications through the transport and
injects matching remote events into its own cursors, history, and subscriptions:

```go
node := relay.NewWithTransport[struct{}](
	httptransport.NewClient[struct{}]("http://hub:8080/relay"),
	relay.WithHistory(256),
)
defer node.Close()
```

The `relay/httptransport` package provides one transport: a hub handler plus a
client. The hub mounts two method-scoped handlers so they coexist with the
application's own routes:

```go
app.HandleHTTP("POST /relay/publish", httptransport.PublishHandler(hub))
app.HandleHTTP("GET /relay/events", httptransport.EventsHandler(hub))
```

Transport rules:

- Every event carries an origin. A relay with a transport generates one unless
  `relay.WithOrigin` sets a stable value, and drops a received event with its
  own origin, so a fan-out transport can echo without a second local delivery.
- `PublishFrom(origin, subject, value)` stamps an explicit origin. The HTTP hub
  uses it to preserve the publisher's origin while relaying.
- A received event gets the receiving relay's next cursor and enters its
  history, so `Last-Event-ID` stays consistent for the relay a browser talks to.
  Cursors are not comparable across processes.
- Ordering is preserved within a subject as delivered by the transport; nothing
  is promised across subjects or processes.
- The built-in transports deliver at most once. A publisher queues outbound
  events and drops when the queue is full, and a disconnected node misses live
  events until it reconnects. Consumers re-read state on the next event.
- `relay.NewMemoryTransport` fans out inside one process for tests and for
  connecting two relays without a network. It is not a cross-process transport.
- `Close` stops forwarding and receiving and closes the transport. No new
  framework dependency is involved; the HTTP transport uses the standard
  library.

The chat-room example runs in cluster mode with `CHAT_HUB=1` on the hub and
`CHAT_HUB_URL=...` on each node against one SQLite file. See
[`examples/chat-room/README.md`](examples/chat-room/README.md).

## Route handles and links

A handle may be hostless or host-qualified. A target that starts with `//` is a
host template; the rest is the path:

```go
var ROOM  = route.Get("/rooms/{id}")
var TENANT = route.Get("//{tenant}.example.com/rooms/{id}")
```

Host templates contain exact labels, `{name}` labels, and one terminal
`{name...}` label. Exact labels are lowercased. A catch-all label is the first
label and consumes the remaining subdomain prefix:

```go
var APP  = route.Get("//api.example.com/health")
var SITE = route.Get("//{sub...}.example.com/")
```

`Href` substitutes values in placeholder order, host placeholders first and then
path placeholders, and percent-encodes each value so it cannot add a host label
or path segment:

```go
ROOM.Href("42")                       // /rooms/42
ROOM.Href("a/b")                      // /rooms/a%2Fb
TENANT.Href("acme", "42")             // //acme.example.com/rooms/42
TENANT.HrefNamed("id", "42", "tenant", "acme") // //acme.example.com/rooms/42
ROOM.URL("42").Query(q).Fragment("top") // /rooms/42?...?...#top
```

`HrefNamed` and `URLNamed` take alternating names and values. They panic on an
odd argument count, an unknown name, a duplicate name, or a missing value.
Positional `Href` and `URL` keep working unchanged.

`Href` panics when the value count is wrong or when a static route receives
values. Those are programmer errors; the request panic recovery turns them into
`500` and a `panic` span event instead of a process exit.

At dispatch, an exact host wins over a parameterized host, and a parameterized
host wins over a catch-all host. A host-qualified route that matches the path
wins over a hostless route for the same path. When no host-qualified route
matches the path, a matching hostless route still serves the request. Host and
path placeholder values are available through `c.R.PathValue`.

## Datastar attributes and actions

`datastar` builds Datastar attributes and fetch actions from typed inputs.
Import it as `ds`:

```go
import (
	"time"

	ds "github.com/matbur/stargo/datastar"
)

// A click handler with a POST action.
h.Button(ds.On("click", ds.Post("/cart")), g.Text("Add to cart"))

// Modifiers compose into one attribute name.
h.Input(ds.On("input", ds.Post("/typing"), ds.WithDebounce(300*time.Millisecond)))

// A form request with an explicit selector.
h.Form(
	ds.On("submit",
		ds.Post("/rooms", ds.WithForm(), ds.WithSelector("#create-room")),
		ds.WithPrevent(),
	),
)

// Initialize the page and seed signals that do not exist yet.
h.Body(
	ds.Init(ds.Get("/live")),
	ds.Signals(map[string]any{"count": 0, "open": false}, ds.WithIfMissing()),
)

// Bind an input and one attribute reactively.
h.Input(ds.Bind("message"))
h.Button(ds.Attr("disabled", "!$message"), g.Text("Send"))
```

`On` validates the event name and panics on an invalid one, so a typo fails at
startup instead of silently doing nothing. The same applies to attribute keys
and signal names. `New(prefix)` returns an `Attributes` value for a Datastar
bundle built with another prefix; the prefix must match the bundle, and the
same value must be used for initial pages, SSE patches, and raw HTML.

Action paths are quoted as JavaScript string literals. Payload values and
signal filter patterns are trusted JavaScript, not strings; never pass
user-controlled text there. Signal payloads passed to `Signals` are the
opposite: they are encoded as JSON data, never evaluated as JavaScript.

Map forms render several reactive values in one object, and the event variants
cover viewport, interval, and signal patch listeners:

```go
h.Div(
	ds.Attrs(map[string]string{"open": "sidebarOpen", "busy": "$pending"}),
	ds.Classes(map[string]string{"hidden": "!$open"}),
	ds.Styles(map[string]string{"width": "$pct + '%'"}),
	ds.Computeds(map[string]string{"total": "$a + $b"}),
)

h.Div(ds.OnIntersect("load()", ds.WithIntersectThreshold(0.25), ds.WithIntersectOnce()))
h.Div(ds.OnInterval("tick()", ds.WithIntervalDuration(2*time.Second)))
h.Div(ds.OnSignalPatch("save()",
	ds.WithSignalPatchDebounce(500*time.Millisecond),
	ds.WithSignalPatchInclude("draft"),
))
```

The remaining attributes skip processing, track requests, reference elements,
persist signals, preserve attributes during morphing, and render signals as
JSON:

```go
h.Div(ds.Ignore())
h.Div(ds.IgnoreMorph())
h.Button(ds.Indicator("saving"), g.Text("Save"))
h.Input(ds.Ref("searchInput"))
h.Div(ds.Persist(ds.WithPersistKey("prefs"), ds.WithPersistSession()))
h.Div(ds.PreserveAttr("data-testid", "id"))
h.Pre(ds.JSONSignals(ds.WithJSONSignalsTerse()))
```

Map values and signal filter patterns are trusted JavaScript expressions, so
never pass user-controlled text there.

`IsDatastar` branches one handler between an SSE answer and a page or redirect.
`ModuleScript` loads the pinned Datastar browser module, and `ReplaceURL` keeps
the address bar in step with an SSE patch:

```go
if ds.IsDatastar(c.R) {
	return stream.ReplaceURL("/search?page=2")
}
return c.HTML(page())

h.Head(ds.ModuleScript())
```

The action surface adds `Query`, `Clipboard`, `Intl`, and `Fit`, the bulk
actions `Peek`, `SetAll`, and `ToggleAll`, and URL query parameters:

```go
ds.Query("/search", ds.WithQueries(map[string]string{"page": "2"}))
ds.Clipboard("copied")
ds.Intl(ds.IntlDateTime, "$date", ds.WithIntlLocale("en"))
ds.Fit("$value", 0, 100, 0, 1, ds.WithFitRound())
ds.SetAll("false", ds.WithFilterInclude("draft"))
ds.ToggleAll(ds.WithFilterExclude("secret"))
```

`Clipboard`, `Intl`, `Fit`, and the URL, scroll, resize, animation, and
view-transition attributes below are Pro in the upstream Datastar SDK, so the
free browser bundle ignores them.
Load the Pro bundle to use those helpers; the rest work with the pinned free
bundle.

The attributes add animation frame and resize listeners, URL synchronization,
scroll control, and single signal patches:

```go
h.Div(ds.OnRaf("draw()", ds.WithRafThrottle(100*time.Millisecond)))
h.Div(ds.OnResize("layout()", ds.WithResizeDebounce(50*time.Millisecond)))
h.Div(ds.QueryString(ds.WithQueryStringHistory()))
h.Div(ds.ReplaceURL("`/page/${$page}`"))
h.Ul(ds.ScrollIntoView(ds.WithScrollBehavior(ds.ScrollSmooth)))
h.Div(ds.ViewTransition("$id"))
h.Div(ds.Signal("ui.open", "$open"))
```

`Effect` takes several expressions, and `On` and `Init` append extra statements
through options. `Debounce` and `Throttle` are typed timings with edge control:

```go
ds.Effect("el.focus()", "save()")
ds.On("submit", "save()", ds.WithOnStatements("$open = false"), ds.WithPrevent())
ds.Init("setup()", ds.WithInitStatements("$ready = true"))

h.Input(ds.On("input", "save()",
	ds.WithDebounce(300*time.Millisecond, ds.WithLeading(), ds.WithoutTrailing()),
))
```

`Literal` turns a data value into a JavaScript literal for use inside an
expression. Expressions stay trusted input; `Literal` is for data:

```go
expr := "$tags = $tags.filter(t => t !== " + ds.Literal(userInput))
```

## Inline SVG

`svg` builds inline SVG as gomponents nodes, so an icon drops into a page without raw markup:

```go
import svg "github.com/matbur/stargo/svg"

h.Span(
	g.Attr("class", "send-icon"),
	svg.Svg(
		svg.Xmlns("http://www.w3.org/2000/svg"),
		svg.Width("20"),
		svg.Height("20"),
		svg.ViewBox("0 0 24 24"),
		svg.Fill("none"),
		svg.Stroke("currentColor"),
		svg.StrokeWidth("2"),
		svg.StrokeLinecap("round"),
		svg.StrokeLinejoin("round"),
		svg.Path(svg.D("M0 0L24 24")),
	),
)
```

The catalog covers the structure, shape, text, gradient, clip, mask, and pattern elements the examples use: `Svg`, `G`, `Defs`, `Symbol`, `Use`, `ClipPath`, `Mask`, `Pattern`, `LinearGradient`, `RadialGradient`, `Stop`, `Path`, `Circle`, `Rect`, `Line`, `Polyline`, `Polygon`, `Text`, `Title`, and `Desc`.
It is not full SVG coverage; animation, filters, and SVG 2 mesh and hatch elements stay out until an example needs them.

Attribute helpers keep the casing the SVG specification requires.
`ViewBox` renders `viewBox` and `StrokeWidth` renders `stroke-width`.
`Href` renders the modern `href` attribute; use `svg.Attr("xlink:href", ...)` only for legacy consumers.
Use `svg.Attr` for anything outside the catalog, including `preserveAspectRatio`, `gradientUnits`, `patternUnits`, and `clipPathUnits`:

```go
svg.Attr("stroke-dasharray", "1 2")
```

Element and attribute names are trusted programmer input.
Attribute values and text are escaped by gomponents, and raw markup stays explicit through `g.Raw`.
Escaping prevents attribute breakout; it does not make a URL, event-handler, or style value safe, so keep those values trusted.
`svg.Attr` validates its name and panics on an empty name, invalid UTF-8, whitespace, control characters, or characters that could break out of the attribute position.

Elements render with explicit closing tags, so an empty path is `<path></path>`.
That form is valid SVG both in an HTML document and in a standalone SVG document.

## Markup helpers

`markup` builds common attributes that would otherwise be hand-written strings:

```go
import "github.com/matbur/stargo/markup"

h.Div(
	markup.Classes("message", markup.If("own", isOwn)),
	markup.Styles(map[string]string{"color": color}),
	markup.Data(map[string]string{"message-id": id}),
	markup.Aria(map[string]string{"hidden": "false"}),
)
```

`Classes` accepts strings, string slices, `map[string]bool`, `Class` values from `If`, and `nil`.
Strings and slices keep argument order, map entries render in sorted key order, and a `Class` renders only when its condition is true.
Empty tokens are skipped, duplicate tokens are kept, and any other value type panics.

`Styles` renders `property:value;` pairs in sorted property order.
A property name cannot be empty, start with `@`, or contain `:`, `;`, `{`, `}`, `\`, `/*`, `*/`, quotes, parentheses, brackets, or whitespace.
A value cannot contain `;`, `{`, `}`, `\`, `/*`, or `*/`, and its quotes, parentheses, and brackets must be balanced.
The helper panics on a shape that could end the declaration or start another declaration or comment.
Semicolon-containing values such as base64 data URIs are rejected; the helper trades full CSS coverage for a small, literal validator.
Style values are escaped by gomponents, but validate untrusted values before passing them because an invalid shape panics.

`Aria` and `Data` render `aria-*` and `data-*` attributes in sorted name order.
Names are suffixes, so `Data(map[string]string{"user-id": id})` renders `data-user-id`.
Names are validated with `ValidateAttributeName`, values are escaped, and an empty value renders an empty attribute.

```go
if err := markup.ValidateAttributeName("data-user-id"); err != nil {
	// The name is unsafe for an attribute position.
}
```

`Comment` renders a trusted HTML comment with a safe default:

```go
markup.Comment("build 42") // <!--build 42-->
```

The safe default encodes `-` as `&#45;` and `>` as `&gt;`, so the comment content cannot contain `--` or close the comment early.
Invalid UTF-8 bytes and NUL become U+FFFD.
HTML parsers do not decode entities inside comments, so the text reads back with those entities.
Use `g.Raw` only when you control the exact bytes and have validated them.

Attribute names, CSS property names, class tokens, and comment content are trusted programmer input.
Values are escaped by gomponents, and raw markup stays explicit.
Validate untrusted style values against the documented shape before passing them, because `Styles` panics on an invalid shape.
These helpers do not parse CSS, merge utility classes, sanitize HTML or CSS, or compile templates.

## Lifecycle

`ListenAndServe` owns start and shutdown. On `SIGINT` or `SIGTERM` it:

1. cancels the application root context, which every request context derives
   from, so live streams end immediately;
2. calls `http.Server.Shutdown` with the shutdown timeout, giving handlers time
   to finish;
3. drains and closes the tracer before returning.

Defaults are stream-safe: `ReadHeaderTimeout` 5s, `WriteTimeout` 0 (a write
timeout would kill SSE), `IdleTimeout` 120s, shutdown timeout 10s.

The request policy supplies these defaults and also bounds request bodies and
headers. `stargo.WithRequestPolicy` changes it:

```go
policy := stargo.DefaultRequestPolicy()
policy.MaxBodyBytes = 4 << 20
policy.BodyTimeout = 10 * time.Second
app := stargo.New(stargo.WithRequestPolicy(policy))
```

`MaxBodyBytes`, `MaxHeaderBytes`, `ReadHeaderTimeout`, `BodyTimeout`,
`IdleTimeout`, and `ShutdownTimeout` are applied when the app serves. A
`ServeOption` passed to `ListenAndServe` or `Serve` still overrides the matching
server value. A zero field keeps the default, except `BodyTimeout`, where zero
disables the body timeout.

```go
app.ListenAndServe(":8080",
	stargo.ShutdownTimeout(15*time.Second),
	stargo.ReadHeaderTimeout(5*time.Second),
	stargo.HTTP2Streaming(),
	stargo.Server(func(server *http.Server) {
		server.MaxHeaderBytes = 1 << 20
	}),
)
```

`HTTP2Streaming` tunes HTTP/2 for many concurrent live streams: 250 concurrent
streams per connection, larger receive buffers, health-check pings every 30s,
and a one-minute write-byte timeout. It applies before the `Server` callback,
so individual fields stay overridable. Plain HTTP/1.1 is unaffected; `net/http`
negotiates HTTP/2 on TLS listeners.

For tests, unix sockets, or a custom listener, use `Serve` with a root context;
it installs no signal handling:

```go
err := app.Serve(ctx, listener)
```

Handlers must watch `c.R.Context()`. `Shutdown` stops accepting connections and
waits for handlers, but it does not cancel their contexts; a handler that
ignores cancellation is cut off when the shutdown timeout expires, and the entry
point returns `context.DeadlineExceeded`.

## Static assets

`assets` serves a fixed set of files from an embedded filesystem or a
directory. It indexes and hashes everything at startup, so URLs are stable for
the lifetime of the process:

```go
//go:embed public
var public embed.FS

files, err := assets.FS(public, assets.Prefix("/assets"))
if err != nil {
	return err
}
app.HandleHTTP("/assets/", files)
```

Use `assets.Dir("public")` for files on disk. The prefix must match the pattern
you mount; `URL` and `StableURL` include it:

```go
h.Link(h.Rel("stylesheet"), h.Href(files.URL("app.css")))       // /assets/app.<hash>.css
h.Img(h.Src(files.StableURL("logo.png")), h.Alt("Logo"))        // /assets/logo.png
```

Hashed paths are sent with `Cache-Control: public, max-age=31536000, immutable`.
Stable paths use `no-cache` and revalidate through a content ETag. Both support
`If-None-Match`, ranges, and `HEAD`. `URL` panics for an unknown name, because
asset names are constants in the application code.

Only an explicit allowlist of extensions is served: CSS, JavaScript, JSON,
images, fonts, WASM, text, CSV, XML, and source maps. Anything else, hidden
files, traversal paths, and symlinks inside a directory return 404. Methods
other than `GET` and `HEAD` return 405.

Precompressed siblings are served when they exist: `app.css.br`, `app.css.zst`,
and `app.css.gz`. The best accepted encoding wins with `br`, `zstd`, `gzip`
preference, `Vary: Accept-Encoding` is set, and the identity file is the
fallback. Generate siblings in the build; the handler never compresses at
request time. A stale sibling is served under the hashed identity URL, so
regenerate both together.

## Filesystem helpers

`filesystem` loads files from a root directory with the same containment rules
as `assets`, plus change-aware reloading for development:

```go
css, err := filesystem.Load("public", "app.css")
if err != nil {
	return err
}

file, err := filesystem.Open("public", "report.csv") // caller closes
if err != nil {
	return err
}
defer file.Close()
```

Names are cleaned and joined under the root, and symlinks are resolved before a
second containment check, so `../`, absolute names, and symlinks that point
outside the root are rejected. Failures wrap one of three sentinels:
`filesystem.ErrOutsideRoot`, `filesystem.ErrNotFound`, or
`filesystem.ErrNotReadable`. Use `errors.Is` to distinguish them.

`ReloadOnChange` caches a parsed value and reparses it only when the file's
modification time or size changes. It is safe for concurrent use:

```go
var stylesheet = filesystem.ReloadOnChange("views", "app.css",
	func(data []byte) (string, error) { return string(data), nil },
)

style, err := stylesheet.Load()
```

A read or parse failure is returned and retried on the next call instead of
serving the previous value. There is no file watcher and no background
goroutine; reloading happens on the next `Load`.

The precompressed naming is shared with `assets`:
`filesystem.VariantName("app.css", "br")` returns `app.css.br`,
`filesystem.VariantEncoding("app.css.zst")` returns `zstd` and `app.css`, and
`filesystem.Variants(root, "app.css")` lists the readable siblings in `br`,
`zstd`, `gzip` order.

`examples/hello` loads its stylesheet from the package's source directory, so
editing `style.css` changes the page on the next request. A real application
takes the root from configuration instead of `runtime.Caller`.

## Responses and errors

`Ctx` provides `HTML`, `JSON`, `Text`, `NoContent`, `Redirect`, `Stream`, and
`StreamWriter`. A second complete response returns an error. A handler that
returns `nil` without writing anything produces `204`.

`Ctx.Redirect` validates and percent-encodes its target with the `redirect`
package. It accepts an app-relative path, a `//host/path` network-path reference
such as a route handle's host href, and an absolute http(s) URL. A CR or LF, a
backslash, another scheme, a bare relative path, or a missing host returns an
error before any response starts. `sse.Navigate` and `sse.ReplaceURL` use the
same rules. Call `redirect.Normalize` directly when a target must be checked
before a helper uses it.

Errors carrying a status are sent with that status:

```go
return stargo.NewHTTPError(http.StatusNotFound, "no such room")
```

Any other error becomes `500` with a generic body, while the real message is
kept in the request span. If the response already started, the connection is
aborted instead of appending an error body.

## Middleware

`app.Use` registers global middleware. `app.UseAt` scopes middleware to a path
prefix, and a route can take its own middleware after the handler:

```go
app.Use(stargo.Compress())
app.UseAt("/api", requireToken, rateLimit)
app.Handle(admin, adminPage, requireAdmin)
```

Global middleware is outermost. Scoped middleware follows the request path,
from the shortest matching prefix to the longest, so `/api` runs before
`/api/admin`. Route middleware runs last, before the handler. Prefixes match on
a path boundary: `/api` covers `/api` and `/api/rooms` but not `/apix`.
Register middleware before serving requests.

## Custom error pages

`app.NotFound` and `app.MethodNotAllowed` replace the built-in answers for
unknown paths and method mismatches. Patterns use the same path syntax as
routes, including placeholders and catch-alls; the most specific pattern wins.
A `405` handler also receives the allowed methods:

```go
app.NotFound("/", func(c *stargo.Ctx) error {
	return c.HTMLStatus(http.StatusNotFound, errorPage("Not found"))
})

app.MethodNotAllowed("/", func(c *stargo.Ctx, allowed []string) error {
	return c.HTMLStatus(http.StatusMethodNotAllowed, errorPage(
		"Method not allowed: " + strings.Join(allowed, ", "),
	))
})
```

`HTMLStatus`, `JSONStatus`, and `TextStatus` send a body with an explicit
status. A custom error handler that writes nothing still answers `404` or
`405`, and the `Allow` header from the router stays on a `405` response unless
the handler replaces it. Without a matching custom handler the built-in answer
is sent unchanged.

## Streaming responses

`Ctx.StreamWriter` sends a response in chunks instead of buffering the whole
body:

```go
app.HandleFunc("GET /report", func(c *stargo.Ctx) error {
	writer := c.StreamWriter()
	writer.Header().Set("Content-Type", "text/html; charset=utf-8")
	if _, err := io.WriteString(writer, "<h1>Report</h1>"); err != nil {
		return err
	}
	if err := writer.Flush(); err != nil {
		return err
	}
	// Slow work continues while the client already has the heading.
	if _, err := io.WriteString(writer, renderBody()); err != nil {
		return err
	}
	return writer.Close()
})
```

`Write` and `Flush` start the response with `200` when it is idle; call
`WriteHeader` first for another status. An unknown length is sent chunked, and a
handler that knows the size sets `Content-Length` before the first write.
`Flush` reaches the compression middleware, so streamed chunks are compressed
per flush once compression starts; a stream that flushes below the compression
minimum stays identity.

`State` reports `ResponseIdle`, `ResponseStarted`, `ResponseComplete`,
`ResponseAborted`, or `ResponseClientGone`. A failed write or flush means the
client disconnected, sets `request.client_left` on the request span, and
returns the same error on later calls. `Close` completes the response and is
harmless to repeat.

`Abort` returns an error for the handler to return. Before the response starts
it follows the normal error mapping; after it starts the framework closes the
connection without a terminal chunk, so a truncated body is never accepted as
complete:

```go
if err := store.Save(ctx); err != nil {
	return writer.Abort(err)
}
```

A `HEAD` request keeps the status and headers and sends no body. `Ctx.Stream`
stays the Server-Sent Events helper and handles its own compression.

## Response compression

`stargo.Compress()` is middleware that compresses whole responses with brotli,
zstd, or gzip when the client accepts one:

```go
app := stargo.New()
app.Use(stargo.Compress())
app.Handle(home, homeHandler)
```

Negotiation follows `Accept-Encoding` with q-values and the server preference
brotli, then zstd, then gzip. A compressed response carries `Content-Encoding`
and `Vary: Accept-Encoding`, and drops `Content-Length`. Responses smaller than
1 KiB stay identity by default, as do `HEAD`, `1xx`, `204`, `206`, and `304`
responses, already encoded bodies, `Cache-Control: no-transform`, and content
types outside the default text, JSON, JavaScript, XML, SVG, and WebAssembly
allowlist. Event streams already compress themselves and pass through.

`CompressionMinSize`, `CompressionTypes`, `CompressionGzipLevel`,
`CompressionBrotliQuality`, `CompressionZstdLevel`, and `CompressionZstdWindow`
change the defaults. `STARGO_COMPRESSION=0` disables the middleware and
`STARGO_COMPRESSION_MIN_SIZE` sets the minimum size when no explicit option
overrides them. Register compression before middleware that buffers the final
body, such as the debug inspector.

## Request bodies

`WithRequestPolicy` bounds every served request body before handler code,
including handlers that read `r.Body` directly. `Ctx.Body` reads the whole body
and `Ctx.BodyJSON` decodes a JSON body:

```go
app.HandleFunc("POST /events", func(c *stargo.Ctx) error {
	var event Event
	if err := c.BodyJSON(&event, 1<<20); err != nil {
		return err
	}
	return c.NoContent()
})

app.HandleFunc("POST /raw", func(c *stargo.Ctx) error {
	raw, err := c.Body(64 << 10)
	if err != nil {
		return err
	}
	return c.Text(string(raw))
})
```

The effective limit is the smaller of the explicit limit and the policy body
cap; zero uses the policy cap alone. A body is readable once per request: a
second call returns `stargo.ErrBodyConsumed`. `BodyJSON` accepts
`application/json` and any `+json` media type.

Body failures are typed and map to HTTP statuses when a handler returns them:
`ErrBodyTooLarge` is `413`, `ErrBodyTimeout` is `408`,
`ErrUnsupportedMediaType` is `415`, and `ErrBodyMalformed` is `400`. The
underlying cause stays on the request span. `forms.Read` and `signals.Read` use
the same policy cap when it is smaller than their own limit.

## Forms

`forms.Read` parses an HTML form submission. `GET` and `HEAD` read the query
string; every other method reads the body, which must be
`application/x-www-form-urlencoded` or `multipart/form-data`.

```go
form, err := forms.Read(c.R)
if err != nil {
	switch {
	case errors.Is(err, forms.ErrTooLarge):
		return stargo.NewHTTPError(http.StatusRequestEntityTooLarge, "form too large")
	case errors.Is(err, forms.ErrUnsupportedMediaType):
		return stargo.NewHTTPError(http.StatusUnsupportedMediaType, "expected a form")
	default:
		return stargo.NewHTTPError(http.StatusBadRequest, "malformed form")
	}
}
defer form.Close()

name := form.Get("name")
tags := form.Values("tag")

if photo := form.File("photo"); photo != nil {
	content, err := photo.ReadAll()
	if err != nil {
		return err
	}
	_ = content
}
```

Parsing is bounded: 10 MiB per body, 1000 fields, 1 MiB per field, and 10 files
by default, and `WithMaxBytes`, `WithMaxFields`, `WithMaxFieldBytes`,
`WithMaxFiles`, `WithMaxFileBytes`, and `WithMemoryBytes` change the limits.
Uploads up to 1 MiB stay in memory; larger ones spool to a temporary file that
`Close` removes. Filenames are reduced to their base name, and both values and
filenames are untrusted.

## Cookies

`cookies` validates a cookie before writing it and returns `ErrInvalid` where a
browser would drop or rewrite it. It also enforces the `__Host-` and
`__Secure-` prefix rules.

```go
cookies.Set(c.W, &http.Cookie{Name: "theme", Value: "dark", Path: "/", HttpOnly: true})
theme := cookies.Read(c.R)["theme"]
cookies.Delete(c.W, &http.Cookie{Name: "theme", Path: "/"})
```

`Read` parses every `Cookie` header line, so the last value for a name wins, and
a malformed pair is skipped. `Delete` sends a clearing cookie with the same
path, domain, and flags, which is what browsers match on.

Signed cookies carry a JSON payload the client can read but not change:

```go
signer, err := cookies.NewSigner("__Host-session", []string{secret})
if err != nil {
	return err
}
if err := signer.Set(c.W, map[string]any{"user_id": userID}); err != nil {
	return err
}
value, ok := signer.Get(c.R)
```

The payload is signed, not encrypted: store an id, never a secret. The first
key signs and every key verifies, so a new key can go first and the old one stay
for one max age. The signing key is derived from the configured key and the
cookie name, so one secret can serve several cookies. Defaults are a 14-day max
age, path `/`, `Secure`, `HttpOnly`, and `SameSite=Lax`.

## Sessions

`session` keeps state on the server and only an opaque id in a cookie. Register
the middleware before serving:

```go
store := session.NewMemoryStore()
manager, err := session.New(store)
if err != nil {
	return err
}
app.Use(manager.Middleware())
```

Read and write the session in a handler:

```go
s := session.FromRequest(c.R)
s.Set("user_id", 42)
userID, ok := session.Value[int](s, "user_id")
```

The cookie is written on the first modification, so change the session before
writing the response. On later requests the middleware loads the record and
saves it again with a slid idle deadline. Defaults are `__Host-session`,
`Secure`, `HttpOnly`, `SameSite=Lax`, `Path=/`, a 30-minute idle timeout, and a
24-hour absolute lifetime. For local HTTP development, `session.Insecure()`
renames the default cookie to `session` and drops `Secure`.

Rotate on a privilege change and destroy on logout:

```go
if err := s.Rotate(); err != nil {
	return err
}
s.Destroy()
```

`Store` is three methods over a `Record` with `Values`, `Created`, and
`Expires`, so a database or Redis store can replace `MemoryStore`. Values should
be JSON-friendly for a durable store. `MemoryStore` expires records on access
and exposes `Sweep`; call it periodically when many short-lived sessions
accumulate.

`SQLStore` keeps records in a SQL table through an existing `*sql.DB`:

```go
store, err := session.NewSQLStore(db) // db is *sql.DB
if err != nil {
	return err
}
if err := store.EnsureSchema(ctx); err != nil {
	return err
}
manager, err := session.New(store)
```

The default table is `stargo_sessions`; `session.WithSQLTable` renames it.
`session.WithSQLDialect(session.DialectPostgres)` switches `?` placeholders to
`$1`, `$2`, and so on; SQLite is the default. `EnsureSchema` is idempotent, so
call it on every startup. `Load` removes an expired row and `Sweep` removes
them in bulk.

Values are stored as JSON, so a loaded record holds decoded JSON values rather
than the original Go types. A caller that needs a struct decodes it itself;
`auth` already stores its user as a JSON string. [`examples/auth`](examples/auth/)
runs on this store with SQLite, and `AUTH_DB` points it at a file so logins
survive a restart.

A store load failure answers 500 before the handler runs. Saves happen after
the response, so `session.WithErrorHandler` receives a save error instead of
changing the status.

## User accounts

`accounts` stores user accounts and provides registration, authentication, and
password reset. It uses the same argon2id hashing as `auth` and returns an
`auth.User` that goes straight into `auth.Login`:

```go
store, err := accounts.NewSQLStore(db) // db is *sql.DB
if err != nil {
	return err
}
if err := store.EnsureSchema(ctx); err != nil {
	return err
}
manager, err := accounts.New(store)

user, err := manager.Register(ctx, accounts.Registration{
	Email:    "alice@example.com",
	Name:     "Alice",
	Password: submitted,
})
ok, err := manager.Authenticate(ctx, "alice@example.com", submitted)
auth.Login(session.FromRequest(c.R), user)
```

Emails are trimmed and lowercased, and a store keeps them unique, so
`ALICE@example.com` and `alice@example.com` are the same account.
`accounts.ErrInvalidEmail`, `accounts.ErrWeakPassword`, and
`accounts.ErrEmailTaken` separate registration failures. The default password
minimum is eight bytes; `accounts.WithMinPasswordLength` changes it.

Authentication returns the shared `accounts.ErrInvalidCredentials` for an
unknown email and for a wrong password. A malformed stored hash is an error
instead of a failed login.

Password reset issues a single-use token and stores only its SHA-256 hash with
an expiry:

```go
reset, err := manager.RequestPasswordReset(ctx, "alice@example.com")
user, err = manager.ResetPassword(ctx, reset.Token, newPassword)
```

An unknown or invalid email returns an empty token and no error, so a caller
cannot enumerate accounts. The default lifetime is one hour;
`accounts.WithResetTokenTTL` changes it. The package does not send email, verify
addresses, lock accounts, or rate-limit login attempts; those stay in the
application or its deployment.

`MemoryStore` is for tests and small processes. `SQLStore` keeps accounts in a
`stargo_accounts` table through an existing `*sql.DB`, stores roles as JSON and
timestamps as Unix nanoseconds, and supports the same table and dialect options
as the session store. [`examples/auth`](examples/auth/) runs on it and shows
registration, login, and a demo reset link.

## Authentication

`auth` turns a verified login into an authenticated request. Passwords are
hashed with argon2id and verified in constant time:

```go
hash, err := auth.HashPassword(password)
if err != nil {
	return err
}
ok, err := auth.VerifyPassword(submitted, hash)
```

The PHC string carries the version and parameters, so every hash uses a fresh
salt while old hashes keep verifying. A malformed hash returns
`auth.ErrInvalidHash`; a wrong password returns false without an error.

`Login` rotates the session id and stores a JSON `auth.User`; `Logout`
destroys the session:

```go
if err := auth.Login(session.FromRequest(c.R), auth.User{ID: "u1", Name: "Alice"}); err != nil {
	return err
}
auth.Logout(session.FromRequest(c.R))
```

`RequireUser` guards handlers that need a user. It answers 401 by default, or
redirects with 303 when a path is configured:

```go
app.Use(manager.Middleware())
app.Use(auth.RequireUser(auth.RedirectTo("/login")))
```

The session middleware must run first so `RequireUser` sees the session.
`auth.Unauthorized` replaces the default response. A redirect wins over the
custom handler. A missing, malformed, or id-less stored user counts as
unauthenticated, so the gate fails closed.

Argon2id is deliberately expensive (64 MiB per verification). Rate-limit a
public login endpoint. Register, authenticate, and reset passwords with
`accounts`, then pass the returned user to `Login`. Security headers,
same-origin checks, and CSRF protection are covered next.
[`examples/auth`](examples/auth/) shows the full registration, login, reset,
protected page, and logout flow.

## Flash messages

`flash` carries a one-shot notice across a redirect. Add it before redirecting,
and read it on the page that renders it:

```go
s := session.FromRequest(c.R)
if err := flash.Add(s, flash.KindSuccess, "Room saved."); err != nil {
	return err
}
return c.Redirect(http.StatusSeeOther, "/rooms")

// On the next page:
for _, message := range flash.Read(session.FromRequest(c.R)) {
	// render message.Kind and message.Text
}
```

Reading drains the queue, so a reload does not repeat the notice. Messages keep
insertion order and are bounded by `flash.MaxMessages`; the oldest is dropped
when the limit is exceeded. Kinds are `KindInfo`, `KindSuccess`, `KindWarning`,
and `KindError`, and an empty kind becomes `KindInfo`. The text is trimmed, and
an empty text stores nothing. `Add` returns `flash.ErrNoSession` without a
session.

The queue is one JSON string in the session data map, so a durable store keeps
it. Add before `session.Destroy`: a destroyed session cannot accept a flash,
which is why a logout notice needs a fresh session or an inline message.

## Security headers and same-origin checks

`security.Headers` sets baseline response headers before the handler runs, so a
handler may still override one deliberately:

```go
app.Use(security.Headers())
```

The defaults are `X-Content-Type-Options: nosniff`,
`X-Frame-Options: DENY`, and
`Referrer-Policy: strict-origin-when-cross-origin`. HSTS is absent until it is
enabled:

```go
app.Use(security.Headers(
	security.WithFrameOptions("SAMEORIGIN"),
	security.WithReferrerPolicy("no-referrer"),
	security.WithHSTS(365*24*time.Hour),
))
```

An empty frame or referrer value omits that header. HSTS emits
`max-age=<seconds>; includeSubDomains`; use it only when the whole site is
served over HTTPS.

`security.SameOrigin` rejects a state-changing request that browser headers show
came from another origin. It needs no session or token:

```go
app.Use(manager.Middleware())
app.Use(security.SameOrigin(
	security.WithTrustedOrigins("https://pay.example.com"),
	security.WithExemptPaths("/hooks"),
))
app.Use(csrf.Middleware())
```

`GET`, `HEAD`, `OPTIONS`, and `TRACE` pass. For other methods,
`Sec-Fetch-Site: same-origin` and `none` pass; `same-site` passes only with
`security.WithAllowSameSite`. Without `Sec-Fetch-Site`, an `Origin` must match
the `Host` authority after lowercasing and stripping ports 80 and 443; `null`,
a malformed origin, or a mismatch is rejected. A request with neither header
passes, because a non-browser client such as curl or a server webhook has no
user cookie to misuse. A rejected request receives `403` and never reaches the
handler.

`WithTrustedOrigins` accepts an exact `http(s)://host[:port]` for a deliberate
cross-site post such as a payment return. `WithExemptPaths` skips the check under
a raw path prefix: `/hooks` covers `/hooks` and `/hooks/github`, not `/hooksx`
or `/hooks%2Fx`.

The gate complements token CSRF rather than replacing it. It covers a cookie
login without tokens on browsers that send `Sec-Fetch-Site` or `Origin`; `csrf`
stays the enforcement for older browsers and form submissions. Both may run
together.

## CSRF protection

`csrf` binds an unguessable token to the session and rejects unsafe requests
without it. Render the hidden field inside each form:

```go
field, err := csrf.Field(session.FromRequest(c.R))
if err != nil {
	return err
}
// add field to the form children
```

`csrf.Field` returns a gomponents node, so it goes in the form children like
any other node. `csrf.Token` returns the raw value when the form field is not
used.

Register the middleware after the session middleware:

```go
app.Use(manager.Middleware())
app.Use(csrf.Middleware())
```

`GET`, `HEAD`, `OPTIONS`, and `TRACE` pass through. `POST`, `PUT`, `PATCH`, and
`DELETE` need the token in the `csrf_token` field or the `X-CSRF-Token` header.
The header wins when both are present, which is how a Datastar request carries
it:

```go
token, err := csrf.Token(session.FromRequest(c.R))
ds.Post("/messages", ds.WithHeaders(map[string]string{"X-CSRF-Token": token}))
```

The comparison is constant time, and the middleware fails closed without a
session. The default response is 403; `csrf.WithFailureHandler` replaces it.
`csrf.WithMaxBytes` bounds the body the middleware reads. A validated form body
stays readable by `forms.Read`, so the handler sees every field and upload.

The token lives in the session and changes with a new session. `SameSite=Lax`
stays the cookie default, but the token is the enforcement for unsafe methods.
`security.SameOrigin` may run before this middleware to reject cross-origin
requests without reading the body; keep the token check for browsers that send
neither header.

## Testing

`testing` serves an app on a loopback test server and gives tests a real HTTP
client with a cookie jar, redirect handling, form and multipart encoding,
response assertions, and Datastar SSE parsing. The package name is
`stargotest`:

```go
import (
	"net/http"
	"testing"

	"github.com/matbur/stargo"
	stargotest "github.com/matbur/stargo/testing"
)

func TestLobby(t *testing.T) {
	app := stargo.New(stargo.WithTracer(nil))
	app.HandleFunc("/", func(c *stargo.Ctx) error {
		return c.HTML("<h1>Rooms</h1>")
	})

	client := stargotest.NewClient(t, app)
	client.Get("/").AssertStatus(http.StatusOK).AssertContains("Rooms")
}
```

Cookies are kept across requests by default. `WithoutCookies`,
`WithoutRedirects`, `WithMaxRedirects`, and `WithDefaultHeader` change the
client behavior. Request helpers cover form and multipart bodies:

```go
client.PostForm("/rooms", url.Values{"title": {"Design"}})

client.PostMultipart("/upload", stargotest.Multipart{
	Fields: url.Values{"title": {"Report"}},
	Files: []stargotest.File{
		{Field: "file", Name: "report.txt", ContentType: "text/plain", Content: data},
	},
})
```

Assertions fail through `t.Fatalf` and include the request, the expected value,
and the body. `AssertStatus`, `AssertHeader`, `AssertContains`,
`AssertNotContains`, and `AssertCount` chain.

`Open` reads an SSE response event by event, and `NextPatch` returns typed
Datastar element and signal patches while skipping other events:

```go
stream := client.Open(client.Request(http.MethodGet, "/live"))
defer stream.Close()

patch, ok := stream.NextPatch()
```

`Render` renders a page value with the same renderer that responses and patches
use. The package has no DOM or CSS selector engine; assertions match body
fragments.

`NewTracer` records the spans the application produces. Bind it with
`stargo.WithTracer`, send requests through the client, then query by name, id,
or the response `traceparent`:

```go
tracer := stargotest.NewTracer(t)
app := stargo.New(stargo.WithTracer(tracer.Tracer()))
app.HandleFunc("GET /rooms/{id}", func(c *stargo.Ctx) error {
	c.Span.Attr("handler", "room")
	c.Span.Event("rendered", nil)
	return c.HTML("<h1>Room</h1>")
})

client := stargotest.NewClient(t, app)
response := client.Get("/rooms/42")

span := tracer.SpanForResponse(response)
tracer.HasAttribute(span, "http.status", 200)
tracer.HasEvent(span, "rendered")
```

`Span`, `FindSpan`, and `SpanForResponse` wait up to one second for a span to
finish; `WithSpanWait` changes the wait. A missing span fails the test instead of
returning a zero value, so a typo cannot turn an assertion into a false pass.

The helper only sees finished spans that the configured tracer recorded. It does
not prove that tracing is enabled, that a sampler kept a span, or that a
production destination delivered it. Test those settings through the tracer
configuration or the destination itself.
A sampled-out request still gets a response `traceparent` with the sampled flag
clear, but it has no span the helper can return.

`NewPageChecker` crawls same-origin links and reports status problems, broken
local links, duplicate HTML ids, and redirect loops:

```go
checker := stargotest.NewPageChecker(t, client)
report := checker.Collect("/")
if !report.OK() {
	t.Log(report.Error())
}

// Or fail the test with every problem in one message.
checker.Check("/")
```

`CheckRoutes` and `CheckApp` start from every parameterless GET route, skipping
parameterized and non-GET routes instead of inventing values:

```go
checker.CheckApp(app)
```

A crawl never leaves the test server's scheme and host. External links are
skipped, fragments are ignored, query strings stay distinct, and redirects are
bounded by `WithPageRedirects`. Links resolve against the response URL; a
`<base>` element is ignored.
Backslashes count as path separators, as in a browser, before the origin check.
`WithMaxPages`, `AllowStatus`, and `WithPageTimeout` tune the limits; statuses
500 and above are always problems.

## Console output

When standard output is a terminal, starting the server prints a startup
block, one line per finished request, and a shutdown block:

```
18:20:15 ● server.startup                                                                       29µs
           app.name=hello listen_mode=tcp host=127.0.0.1 port=8080 tls=false listening=true
           graceful_shutdown_timeout=10s
           timeout  request_header=5s keep_alive=2m0s
18:20:40 ● GET /  200                                                                          965µs
18:20:46 ● server.shutdown                                                                     477µs
         │ shutdown  trigger=expected_stop open_connections=2 urgent=false idle_closed=2
         │           force_closed=0 aborted=0 stale_connections=0 cancelled_tasks=0
         └◦ server.shutdown.closed                                                            +328µs
```

| Variable | Meaning |
|---|---|
| `STARGO_CONSOLE` | `auto` (default): only when stdout is a terminal. `1`, `true`, `on`: always. `0`, `off`, `false`: never. |
| `NO_COLOR` | Set to any value to disable ANSI styling. |
| `COLUMNS` | Terminal width; lines use one cell less, capped at 100. |

Serve options override the environment:

```go
app.Serve(ctx, listener, stargo.Console(os.Stderr)) // explicit destination
app.Serve(ctx, listener, stargo.NoConsole())        // disable
```

`stargo.WithName("hello")` sets the startup name; the default is the executable
base name. Console output is independent of tracing: it works with `TRACE` off,
and enabling it does not change the NDJSON export.

## Tracing

Tracing is off by default: no file is created and span calls are no-ops. Set
`TRACE` for local NDJSON, an OTLP endpoint for a collector, or both at once.

| Variable | Meaning |
|---|---|
| `TRACE` | Empty: no local file. `0`, `off`, `false`: tracing off. `-`: stdout. `1`, `true`, `on`: use `TRACE_FILE`. Any other value: that file path. |
| `TRACE_FILE` | File used when `TRACE=1`; defaults to `trace.ndjson`. |
| `TRACE_MAX_MB` | Opt into rotation after this many mebibytes. |
| `TRACE_KEEP` | Total files kept by rotation, including the current one. Default 5. |
| `OTEL_EXPORTER_OTLP_ENDPOINT` | Collector base URL; `/v1/traces` is appended. Setting it enables tracing. |
| `OTEL_EXPORTER_OTLP_TRACES_ENDPOINT` | Exact traces URL, used unchanged. |
| `OTEL_EXPORTER_OTLP_HEADERS` | Comma-separated `key=value` request headers, percent-decoded. |
| `OTEL_SERVICE_NAME` | `service.name` resource attribute; `stargo.WithName` wins when set. |
| `OTEL_TRACES_SAMPLER` | `always_on`, `always_off`, `traceidratio`, or a `parentbased_*` variant. Default `parentbased_always_on`. |
| `OTEL_TRACES_SAMPLER_ARG` | Ratio for the `*traceidratio` samplers. |
| `STARGO_TRACE_TTY` | `1`, `true`, `on`, or `-`: enable the live terminal tree on stdout. `0`, `off`, `false`, or empty: off. Other values leave it off. |
| `STARGO_TRACE_TTY_COLOR` | `1`/`true` forces ANSI color and Unicode glyphs; `0`/`false` forces plain ASCII. Empty: detect from the writer. |
| `STARGO_TRACE_TTY_VERBOSE` | `1`/`true` prints every span and event attribute. |
| `STARGO_TRACE_TTY_ATTRS` | Comma-separated attribute allowlist. Empty keeps the default list. |
| `STARGO_TRACE_TTY_WIDTH` | Maximum rendered line width in cells. Default 120. |

```sh
TRACE=trace.ndjson go run ./examples/hello
TRACE=- go run ./examples/hello
TRACE=1 TRACE_FILE=/var/log/stargo.ndjson TRACE_MAX_MB=64 TRACE_KEEP=3 go run ./examples/hello
STARGO_TRACE_TTY=1 go run ./examples/hello
STARGO_TRACE_TTY=1 STARGO_TRACE_TTY_VERBOSE=1 go run ./examples/chat-room
OTEL_EXPORTER_OTLP_ENDPOINT=http://localhost:4318 go run ./examples/chat-room
TRACE=trace.ndjson STARGO_TRACE_TTY=1 OTEL_EXPORTER_OTLP_ENDPOINT=http://localhost:4318 go run ./examples/chat-room
```

Programmatic tracing uses the same options:

```go
tracer := trace.New(
	trace.OTLP("http://collector:4318"),
	trace.OTLPHeaders(map[string]string{"Authorization": "Bearer ..."}),
	trace.ServiceName("chat-room"),
	trace.WithSampler(trace.TraceIDRatio(0.1)),
)
app := stargo.New(stargo.WithTracer(tracer))
```

The OTLP exporter sends JSON over HTTP with no extra module dependency. Spans
are batched, retried on transient failures, and dropped spans are counted like
the local writer.

### Live terminal tree

`STARGO_TRACE_TTY=1` adds a live view without replacing NDJSON or OTLP.
The renderer buffers each trace until its root span finishes, then prints the
finished children under their parent with status, duration, selected attributes,
and events:

```text
ok  GET /rooms 1.42ms [http.method="GET" http.route="/rooms" http.status=200]
|-- ok  db.rooms 310us
|  `-- ok  sql.select 120us
`-- ok  render 840us
     * cache.miss 0s
```

The prefix `*` or `·` marks a span event, and its duration is relative to the
span start.
A failed span uses `ERR` or `✗`, prints `error="..."`, and turns red when color
is on.
A span whose parent is missing, or that ends after its parent was already
rendered, prints at the root with a `parent=...` note instead of being dropped.
The view is completion-ordered for such late spans; normal request trees render
in start order.

Color and Unicode are automatic only when the writer is a terminal, `TERM` is
not `dumb`, and `NO_COLOR` is not set.
Any other writer falls back to pure ASCII with no escape sequences.
The default attribute allowlist is `http.method`, `http.route`, `http.path`,
`http.status`, `request.client_left`, and `span.dropped_events`.
Span names, attribute keys and values, and event names are escaped, so span data
cannot inject terminal control sequences or extra lines.

Programmatic use exposes the same controls:

```go
tracer := trace.New(
	trace.TTY(os.Stdout,
		trace.TTYColor(true),
		trace.TTYVerbose(true),
		trace.TTYAttributes("http.method", "http.route", "http.status"),
		trace.TTYMaxWidth(160),
	),
)
```

The destination has a bounded queue and at most 256 pending traces and 1024
spans per trace.
Overflow renders pending spans immediately instead of growing without limit:
the oldest pending trace is evicted for the trace cap, and the trace that
exceeds the span cap is rendered.
A full queue drops and counts spans, so a slow terminal never delays a handler.

### SQLite trace store

`trace.SQLStore` writes spans to a SQL table through a `*sql.DB` that the caller
owns, so the framework module adds no database driver.
Create the schema before serving traffic, then add the store as a destination:

```go
store, err := trace.NewSQLStore(db, trace.WithSQLTable("stargo_spans"))
if err != nil {
	return err
}
if err := store.EnsureSchema(ctx); err != nil {
	return err
}
tracer := trace.New(trace.SQL(store))
defer tracer.Close()
```

The tracer closes the store and its insert goroutine.
Call `store.Close()` directly only when a store is built without being added to
a tracer.

The default table is `stargo_spans`; `trace.WithSQLTablePrefix("app_")` derives
`app_stargo_spans` instead.
`EnsureSchema` is idempotent and creates a `(trace_id, start_ns)` index.
The schema stores `span_id`, `trace_id`, `parent_id`, `name`, `kind`, `status`,
`error`, `start_ns`, `end_ns`, `duration_ns`, `attributes`, and `events`.
Attributes and events are JSON text.

Options control flow: `trace.WithSQLBatchSize(128)`,
`trace.WithSQLFlushInterval(time.Second)`, `trace.WithSQLQueueSize(4096)`, and
`trace.WithSQLErrorHook(func(err error) { ... })`.
`store.Errors()` and `store.LastError()` expose serialization and insert
failures, and failed records still appear in `Tracer.DroppedSpans()`.

A recent trace:

```sql
SELECT trace_id,
       MIN(start_ns) AS started,
       MAX(end_ns) AS ended,
       COUNT(*) AS spans,
       MAX(CASE WHEN status = 'error' THEN 1 ELSE 0 END) AS failed
FROM stargo_spans
GROUP BY trace_id
ORDER BY started DESC
LIMIT 20;
```

A span tree join:

```sql
SELECT child.name,
       child.duration_ns / 1e6 AS ms,
       parent.name AS parent
FROM stargo_spans AS child
LEFT JOIN stargo_spans AS parent ON parent.span_id = child.parent_id
WHERE child.trace_id = ?
ORDER BY child.start_ns;
```

Attribute queries use SQLite JSON functions:

```sql
SELECT name, status, duration_ns
FROM stargo_spans
WHERE json_extract(attributes, '$."http.status"') >= 500
ORDER BY start_ns DESC;
```

The Go helpers `store.RecentTraces(ctx, limit)` and
`store.SpansForTrace(ctx, traceID)` run equivalent queries and decode the JSON
columns into `trace.SpanRecord` values.

Request spans continue a valid W3C `traceparent` and keep `tracestate`.
When tracing is enabled, the framework writes the request span's `traceparent` on every response, including custom error pages and unmatched requests, so a client can correlate a response with its server span.
A sampled-out trace keeps the header with the sampled flag clear.
Handlers propagate the context to outgoing calls:

```go
request, err := http.NewRequestWithContext(c.R.Context(), http.MethodGet, url, nil)
if err != nil {
	return err
}
trace.Inject(c.R.Context(), request.Header)
```

An absent or invalid header starts a new trace. Sampling applies to export, not
span creation, so ids stay available for propagation even when a span is not
exported.

Every finished span is one JSON line:

```json
{"span_id":"...","trace_id":"...","name":"GET /live","kind":"stream","start_ns":1,"end_ns":2,"duration_ns":1,"status":"ok","attributes":{"http.status":200,"request.client_left":true}}
```

`kind` is `request`, `stream`, or `startup`. Nested `Step` spans share the
`trace_id` and name their parent in `parent_id`. Lines may appear in completion
order, so group by `trace_id` when reconstructing a tree. Long-lived streams have
huge durations by nature, so exclude `kind = stream` from latency statistics.

```sh
# Slow short requests.
jq -c 'select(.kind != "stream") | {name, ms: (.duration_ns / 1000000)}' trace.ndjson |
	sort -t: -k2 -nr | head

# Failures and their events.
jq -c 'select(.status == "error") | {name, error, events}' trace.ndjson
```

DuckDB reads the same file directly:

```sql
SELECT name,
       count(*) AS calls,
       round(avg(duration_ns) / 1e6, 2) AS avg_ms,
       round(max(duration_ns) / 1e6, 2) AS max_ms
FROM read_ndjson_auto('trace.ndjson')
WHERE kind <> 'stream'
GROUP BY name
ORDER BY avg_ms DESC;
```

```sql
SELECT status, count(*) AS calls
FROM (
  SELECT coalesce(attributes->>'http.status', '?') AS status
  FROM read_ndjson_auto('trace.ndjson')
  WHERE kind = 'request'
)
GROUP BY status
ORDER BY calls DESC;
```

```sql
SELECT path, count(*) AS left
FROM (
  SELECT attributes->>'http.path' AS path
  FROM read_ndjson_auto('trace.ndjson')
  WHERE kind = 'stream'
    AND attributes->>'request.client_left' = 'true'
)
GROUP BY path;
```

Each destination is batched and bounded: 512 spans or 125 ms per flush, a
bounded queue, and dropped spans counted across all destinations (visible
through `Tracer.DroppedSpans`). A full queue never blocks a request. `Close`
drains every queue before closing the file or the HTTP client.

## Debug inspector

`debug` appends a development overlay to every complete HTML response: the
matched route, method, path, status, duration, trace and span ids, the route
table, and the relay patterns with active subscriptions.

```go
inspector := debug.New(
	debug.WithRoutes(app.Routes),
	debug.WithRelay(hub.Subjects),
)
app.Use(inspector.Middleware)
```

The inspector is off by default. Set `STARGO_DEBUG=1` for a local run, or pass
`debug.Enabled(true)`; an explicit option wins over the environment. The
`examples/hello` counter wires it this way, so `STARGO_DEBUG=1 make run` shows
the overlay.

Only `200` responses with `Content-Type: text/html` are buffered and rewritten.
SSE streams, `HEAD`, redirects, JSON, partial content, and compressed responses
pass through untouched. The overlay is a single inline fragment with a
`data-ignore-morph` attribute, so Datastar patches keep it. Leave the middleware
out of production handlers: it exposes internals and holds each HTML page in
memory until the handler returns.

## Examples

Four runnable examples build up the framework:

| Example | Shows |
|---|---|
| [`examples/hello-world`](examples/hello-world/) | One route, one handler, one page, no JavaScript |
| [`examples/hello`](examples/hello/) | The live-page model with Datastar and a relay |
| [`examples/chat-room`](examples/chat-room/) | Lobby, per-room pages, SQLite, identity, live streams, and an HTTP relay hub for cluster mode |
| [`examples/auth`](examples/auth/) | Registration, password login and reset, security headers and a same-origin gate, CSRF-protected forms, a SQLite-backed account and session store, and a protected page |

```sh
make run-hello-world   # http://localhost:8080
make run              # the counter from examples/hello
make run-chat-room    # the chat room, with its own module
make run-auth         # the login example, with its own module
```

`examples/chat-room` and `examples/auth` are separate Go modules so SQLite
never becomes a dependency of the framework. Their READMEs cover routes,
persistence, and the pinned Datastar CDN requirement. `make test-examples` runs
the hello-world tests and the full auth and chat-room gates.

`examples/auth` keeps accounts and sessions in memory by default. Point
`AUTH_DB` at a file to keep both across restarts:

```sh
AUTH_DB=auth.db make run-auth
```

## Development

```sh
go vet ./...
go test -race ./...
go build ./...
```

`make test`, `make vet`, `make race`, `make build`, and `make run` wrap the same
commands. `make test-examples` runs the hello-world tests and the full auth and
chat-room gates inside their modules.

`make bench` runs the rendering microbenchmarks and the in-process HTTP/SSE
benchmarks. See [`benchmarks/README.md`](benchmarks/README.md) for the case list
and how to read the numbers.

## Not included

No email delivery, email verification, account lockout, or built-in rate
limiting; `accounts` stores users and issues reset tokens, while the
application sends the message and throttles attempts. `session`, `auth`,
`csrf`, and `security` cover server-side sessions, a login gate, token checks,
and baseline security headers with a same-origin gate.
The relay ships an HTTP transport and a SQL-backed durable history, so
publishes cross processes and replay survives a restart. Redis, NATS, and
Postgres event adapters remain optional; the SQL history table is not a
transport. The tracer exports NDJSON locally and OTLP/HTTP to a
collector; there is no OTLP/gRPC exporter. Whole responses and SSE streams
compress with brotli, zstd, and gzip when the client accepts one. Static assets
are served from a fixed index; there is no bundler, minifier, or dev watcher.
