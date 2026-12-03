# Stargo roadmap

Status: sections 1–4, 5.1–5.6, relay replay, cross-process transports, and
durable relay history (5.5), the durable session store and user store (5.4),
whole-response compression (6.1), streaming responses (6.2), the request policy
(6.3), scoped middleware and custom error handlers (6.4), host routing and named
route values (6.5), security middleware and safe redirects (6.6), Datastar SDK
parity (6.7), the SVG catalog and markup helpers (6.8), the test tracer and page
checker (6.9), and the TTY and SQLite trace destinations (6.10) are implemented.
Span links and sink statistics (6.10) remain.
Baked markup stays a separate future change.
One optional change remains, waiting for its trigger:

- `add-redis-relay-transport` — at-least-once external adapter (also NATS or
  Postgres variants) behind the existing transport interface (5.5).

The rest of section 5 lists optional work that stays out until a concrete
example needs it.

Section 6 is a separate parity backlog against the local `stario/` clone. It
records features that exist in stario, their status in stargo, and the work
left, ordered by value to stargo rather than by stario's layout. Nothing here is
required for the current API to stay coherent; each entry waits for its own
trigger.

Reference: `stario/` (Python, local clone, not part of this repository).
Compare against the current Go packages.

## 1. Form parsing (highest value)

Gap: Stargo has no request body parsing; README lists forms as not included.

Scope:

- `application/x-www-form-urlencoded` parsing.
- `multipart/form-data` parsing with streaming parts.
- Limits: field count, part size, total body size, memory threshold.
- `UploadFile` value: field name, filename, content type, reader or bytes.
- `Form` value: ordered fields plus files, with a lookup API.
- Errors for malformed, truncated, or oversized bodies.
- Request helpers that work with `net/http` without a new framework dependency.

Depends on: nothing.

Suggested change: `add-form-parsing`.

## 2. Cookies

Gap: Stargo has no cookie helpers; README lists cookies and sessions as not included.

Scope:

- Set and delete cookies with path, domain, max-age, expires, secure, http-only,
  same-site.
- Signed values and signed cookies with key rotation.
- Prefix validation for `__Host-` and `__Secure-`.
- Header encoding for multiple cookies and parsing of request cookies.
- Session support stays separate; cookies are the foundation.

Depends on: nothing. Useful after forms for login-style flows.

Suggested change: `add-cookie-helpers`.

## 3. Remaining Datastar attributes

Gap: latest change covered single-key state, binding, and reactive attributes only.

Scope:

- Map forms: `Attrs`, `Classes`, `Styles`, `Computeds`.
- Event variants: `OnIntersect`, `OnInterval`, `OnSignalPatch`, including filters.
- `Ignore`, `IgnoreMorph`, `Indicator`, `Ref`, `Persist`, `PreserveAttr`,
  `JSONSignals`.
- Pro attributes (`Animate`, `CustomValidity`, `MatchMedia`) only if needed.

Depends on: nothing. Pattern already established, so this is a small batch.

Suggested change: `add-datastar-extra-attributes`.

## 4. Testing helpers

Gap: tests use `httptest` directly; stario has a testing package.

Scope:

- Test client with cookie jar and redirect control.
- Request encoding for form and multipart bodies.
- Helpers to parse SSE events and element/signal patches.
- Assertion helpers for rendered HTML fragments.

Depends on: forms and cookies, ideally implemented after both.

Suggested change: `add-testing-client`.

## 5. Optional or intentionally excluded

Nothing here blocks the framework. Each item is a feature that only becomes
worth designing once an example or a deployment needs it, so the failure mode
to avoid is building a half-generic subsystem against imagined requirements.
The entries below record what exists today, what is missing, the scope a change
would cover, and the concrete trigger that would justify starting it.

### 5.1 OpenTelemetry export

Status: implemented in `add-opentelemetry-export`.

State before this change: `trace` writes NDJSON to a file, stdout, or any `io.Writer`
through `trace.File`, `trace.Stdout`, and `trace.Destination`. Spans carry UUID
trace, span, and parent IDs, a kind, attributes, and events. The writer is
batched and bounded: 512 spans or 125 ms per flush, a bounded queue, dropped
spans counted, optional rotation and `SyncWrites`. Nothing leaves the process
except through that writer.

Gap: there is no OTLP transport, no collector integration, no remote export, no
W3C `traceparent` propagation, and no sampling. Traces cannot be correlated
across services because a request never reads an incoming trace context, and a
collector such as Tempo, Jaeger, or Grafana cannot receive stargo spans.

Scope a change would cover:

- An exporter seam next to the writer, so a tracer can target a file or OTLP
  without forking `trace`.
- OTLP/HTTP export with endpoint, headers, TLS, timeout, retry, and shutdown
  drain; OTLP/gRPC only if it can be added without a heavy dependency.
- Mapping: `trace` kind to OTel span kind, attributes to typed attribute
  values, span events to OTel events, `Fail` to error status, `Step`/`Do` to
  child spans.
- Propagation middleware that reads `traceparent` and `tracestate`, starts a
  server span, and writes the sampled trace onto outgoing calls.
- Sampling: parent-based plus ratio, with the drop count surfaced like
  `Tracer.DroppedSpans`.
- Env-based configuration (`OTEL_EXPORTER_OTLP_ENDPOINT`,
  `OTEL_SERVICE_NAME`, `OTEL_TRACES_SAMPLER`) matching the existing
  `trace` env conventions, with explicit options taking precedence.
- Resource attributes: service name from `stargo.WithName`, service version,
  host, runtime.

Depends on: the span model staying stable, since the mapping table is the whole
change. No new runtime package needed for file tracing to keep working.

Trigger: traces must reach a collector, or a request has to be followed across
more than one process. Local debugging already works with `trace.File` plus
DuckDB queries in the README.

Suggested change: `add-opentelemetry-export`.

### 5.2 SSE compression and HTTP/2 tuning

Status: implemented in `add-sse-compression` for gzip and the HTTP/2 preset,
`add-brotli-compression` for brotli, and `add-zstd-compression` for zstd.

Current state: `sse.Stream` writes each event to the `http.ResponseWriter` and
flushes it. There is no compression layer, so every repeated HTML fragment goes
over the wire uncompressed. The server runs on `net/http` defaults; `Serve`
accepts `stargo.Server(func(*http.Server))`, which is the only escape hatch for
HTTP/2 settings. The README documents the stream as plain HTTP/1.1 or HTTP/2
depending on the listener and TLS.

Gap: long-lived Datastar streams send the same element patches repeatedly, and
uncompressed fragments dominate bandwidth on a busy page. Nothing negotiates
`Accept-Encoding` for `text/event-stream`, nothing decides when compression is
safe for a stream, and nothing tunes HTTP/2 for many concurrent long streams.
Compression of an SSE stream is also easy to get wrong: a buffered encoder must
flush after every event or the client sees nothing.

Scope a change would cover:

- Opt-in stream compression with gzip, zstd, and brotli, negotiated from
  `Accept-Encoding` with q-values and a documented server preference.
- Per-event flush with a bounded rolling window; a dictionary reset strategy
  when the window or the patch pattern changes.
- Safety rules: skip compression below a size threshold, skip when the payload
  is already compressed, keep the `Content-Type` and cache headers intact.
- Interaction with proxies: document `X-Accel-Buffering`, `no-transform`, and
  what happens when an intermediary buffers.
- HTTP/2 tuning presets on `Serve`: keepalive, idle timeout, ping, max
  concurrent streams, initial window sizes sized for long streams, and a way
  to verify settings through `http2.Server`.
- Tests that assert time to first byte, event ordering, no interleaving, and
  that a slow reader does not block the publisher.

Depends on: nothing hard beyond `sse.Stream`. Assets (5.3) would reuse the
negotiation logic for precompressed files.

Trigger: production streaming traffic, a mobile-heavy audience, or a reverse
proxy that buffers streams. Examples on localhost do not need it.

Suggested change: `add-sse-compression`, `add-brotli-compression`, and
`add-zstd-compression` (all done), then `tune-http2-streaming` if the HTTP/2
part grows beyond a preset helper (the preset shipped with
`add-sse-compression`).

### 5.3 Static asset pipeline

Status: implemented in `add-static-assets`. Dev reload stays out; restart to
rehash.

Current state: handlers return HTML and SSE. There is no static file serving, no
`embed.FS` helper, no hashing, no cache headers, and no precompression. The
examples inline CSS inside gomponents views, which is fine for a demo and wrong
for anything larger.

Gap: an application cannot serve `/_assets/app.css` from disk or from an
embedded bundle, cannot emit immutable cache headers for hashed files, cannot
pick a `.br`, `.zst`, or `.gz` sibling, and has no path-traversal guard or
content-type allowlist.

Scope a change would cover:

- `assets.FS(embed.FS, prefix)` and `assets.Dir(path)` returning a handler.
- Content hashing at startup with a `URL("app.css")` helper that returns the
  versioned path, plus a plain name for stable URLs.
- Cache policy: immutable for hashed names, revalidate with ETag for stable
  names, `no-cache` in dev mode.
- Precompressed variants: serve `.br`, `.zst`, or `.gz` when the client accepts
  them and the file exists; fall back to the original.
- Conditional requests (`If-None-Match`, `If-Modified-Since`) and range
  requests via `http.ServeContent` where possible.
- Path safety: clean joins, containment checks, reject `..`, hidden files, and
  symlinks escaping the root.
- A content-type table with an explicit allowlist instead of sniffing.
- Dev reload: optional re-hash on change so a saved file gets a new URL.

Depends on: nothing, but the encoding negotiation overlaps 5.2 and the path
safety overlaps 5.6.

Trigger: the first example that ships real CSS or JavaScript files, or any
deployment that needs cache busting and immutable caching.

Suggested change: `add-static-assets` (done).

### 5.4 Authentication and sessions

Status: `session` is implemented in `add-sessions`, `auth` in
`add-auth-middleware`, `csrf` in `add-csrf-protection`, `flash` in
`add-flash-messages`, the durable SQL store in `add-sql-session-store`, and the
user store in `add-user-store`.

Current state: `cookies` provides `Set`, `Delete`, `Read`, and `SignedCookie`
with key rotation, prefix validation, and the standard attributes. `session`
adds a cookie-backed id, a store contract, `MemoryStore`, `SQLStore`, sliding
and absolute expiration, rotation, destruction, and loading middleware. `auth`
adds argon2id password hashing, constant-time verification, session-backed
`Login`/`Logout`, and the `RequireUser` gate with a redirect or a custom
unauthorized response. `accounts` adds account registration, credential
storage, authentication, and single-use password reset over a memory or SQL
store, and returns `auth.User` for `Login`. `flash` adds a bounded, JSON-backed
queue of typed notices that survives one redirect; the auth example shows a
login confirmation once. The chat-room example mints a display identity from
query parameters and Datastar signals; that is not authentication.

Gap: none for the listed scope. Email delivery, email verification, account
lockout, and rate limiting stay application concerns.

Scope a change would cover:

- A `session` package: cookie-backed session ID, `__Host-` prefix, pluggable
  store, memory store plus one durable example (SQLite), sliding expiration,
  absolute expiration, rotation on login, `Destroy`, and a per-session data map.
  (Done in `add-sessions`.)
- Store contract that is small enough for Redis or a database later. (Done.)
- Session loading middleware that attaches the session to the request context
  and saves it after the handler, with `SameSite=Lax` and `Secure` defaults.
  (Done.)
- Auth helpers: password hashing with argon2id, constant-time verification, a
  login handler, a logout handler, and `RequireUser` middleware with a
  configurable unauthorized response. (Done in `add-auth-middleware`.)
- CSRF: session-bound token, hidden input helper, and validation middleware for
  unsafe methods, including the Datastar header path. (Done in
  `add-csrf-protection`.)
- Flash messages on top of the session data map. (Done in
  `add-flash-messages`.)
- A durable SQLite session store example. (Done in `add-sql-session-store`.)
- A user store: registration, credential storage, and password reset, built on
  `auth` hashing and `session` persistence, with an email-verification seam only
  if the first example needs it. (Done in `add-user-store`.)

Depends on: `cookies`, which is already implemented. Sessions are the
foundation; authentication is a separate, thinner change on top, and the user
store sits behind both.

Trigger: a real account model, an admin area, or any multi-user example where
the chat-room's minted identity is no longer acceptable. Accounts that must
survive a restart or be created by users justified the user store.

Suggested change: `add-sessions`, `add-auth-middleware`,
`add-csrf-protection`, and `add-flash-messages` (all done), then
`add-sql-session-store` and `add-user-store` (both done) when accounts must
outlive a restart or support registration.

### 5.5 Replay and cross-process relay

Status: replay implemented in `add-relay-replay`, transports in
`add-relay-transports`, and durable history in `add-relay-durable-history`. The
optional Redis, NATS, and Postgres adapters (for example
`add-redis-relay-transport`) remain.

Current state: `relay.Relay[T]` is a publish/subscribe hub. It supports exact
subjects, trailing prefix wildcards, and `*`. Each subscription keeps one
pending value per subject and a bounded number of subjects, `Publish` never
waits, and `Close`/`Next` follow the context. Every publish gets a monotonic
cursor, and `relay.WithHistory(n)` retains the newest events in memory.
`SubscribeFrom` replays the retained events matching a pattern after a cursor
before live delivery, and `sse.LastEventID` parses `Last-Event-ID` into that
cursor. A cursor older than the retained window, or history disabled, returns
`relay.ErrHistoryEvicted` so the handler can render the full state.

`relay.Transport[T]` now carries events between processes. A relay built with
`NewWithTransport` forwards local publications through the transport and injects
matching remote events into its own cursors, history, and subscriptions. Every
event carries an origin, a relay drops its own echoed events, and
`PublishFrom` relays another process's event without claiming it. `Close` stops
both directions and closes the transport. `relay.MemoryTransport` fans out
inside one process for tests, and `relay/httptransport` provides a dependency-free
hub handler and client over JSON and SSE.

Durable history is implemented in `add-relay-durable-history`. The relay accepts
a `HistoryStore`, reloads the retained window at construction, continues cursors
after the newest stored event, and appends every local or injected event. Append
failures are counted without stopping delivery. `relay.SQLHistoryStore` provides
the `database/sql` adapter with SQLite and Postgres dialects, an idempotent
schema, and per-relay scopes, so a hub and its nodes share one table. The
chat-room example keeps its replay window in the same SQLite file.

Gap: a node that is disconnected still misses live events until it reconnects,
because transports remain live-only. Only the HTTP adapter ships; Redis Streams,
NATS, and Postgres `LISTEN`/`NOTIFY` remain optional adapters behind the same
interface.

Scope a change would cover:

- A transport interface for `Publish`/`Subscribe` with the in-memory
  implementation as the default, plus Redis Streams, NATS, or Postgres
  `LISTEN`/`NOTIFY` as optional adapters. (Interface and HTTP adapter done.)
- Delivery semantics per transport: at-most-once for in-memory and HTTP,
  at-least-once for the durable adapters, and a note that patches must stay
  idempotent because replay can repeat a patch. (Done.)
- Ordering guarantees within a subject, and what is not guaranteed across
  subjects. (Done.)
- A durable history so replay survives a restart, with a documented rule for a
  cursor older than the stored window. (Done in `add-relay-durable-history`.)
- One change per external adapter behind the transport interface: Redis
  Streams (`add-redis-relay-transport`), NATS (`add-nats-relay-transport`), or
  Postgres `LISTEN`/`NOTIFY` (`add-postgres-relay-transport`). Only the interface
  and the HTTP adapter exist today.

Depends on: `sse.WithEventID` and the cursor model from `add-relay-replay`.
Durable replay needs a store choice, which is why the adapters are separate.

Trigger: more than one app instance, or a client that must not miss patches
after a long reconnect. A single-process example does not need either. The
chat-room cluster mode covers the first trigger; durable history covers restarts,
while a gap during a long disconnect still waits for a durable adapter.

Suggested change: `add-relay-replay` (done), `add-relay-transports` (done),
`add-relay-durable-history` (done), then one change per external adapter such as
`add-redis-relay-transport` when a deployment needs at-least-once delivery.

### 5.6 Debug and filesystem helpers

Status: the debug inspector is implemented in `add-debug-inspector` and the
filesystem helpers in `add-filesystem-helpers`.

Current state: `debug` injects an opt-in overlay into complete HTML responses
with the matched route, method, path, status, duration, trace and span ids, the
route table from `App.Routes`, and the active relay patterns from
`Relay.Subjects`. It is off by default, enabled by `STARGO_DEBUG` or an explicit
option, and never touches streams or non-HTML responses. `filesystem` loads
files from a root with a clean join, a symlink-resolved containment check, and
sentinel errors for outside-root, not-found, and not-readable failures. It also
provides `ReloadOnChange`, a concurrency-safe cached loader that reparses when a
file's modification time or size changes, and the precompressed variant naming
that `assets` now shares.

Gap: none for the listed scope. A file watcher, template engine integration, and
reload of files compiled into the binary stay out; `ReloadOnChange` reloads on
the next call and works for files read at runtime.

Scope a change would cover:

- A `debug` package with an HTML overlay component that works with the
  gomponents views the examples already use: route table, matched route,
  request method and path, trace ID, span timings, and relay subjects. (Done in
  `add-debug-inspector`.)
- Enablement through an explicit option or environment variable, off by
  default, with a build-time story so it cannot ship enabled. (Done.)
- No new production dependency: the overlay is plain HTML, CSS, and a small
  script. (Done.)
- A `filesystem` package with `Load(root, name)` doing a clean join plus a
  containment check, `ReloadOnChange` for development, and the shared
  precompressed-file lookup used by 5.3. (Done in `add-filesystem-helpers`.)
- Errors that distinguish "outside the root", "not found", and "not readable".
  (Done.)

Depends on: the debug inspector reads the route table and the current span; the
filesystem helpers overlap the path-safety and precompression rules from 5.3.
Developer experience only, so it should not block any production feature.

Trigger: development ergonomics once the framework has enough moving parts
that the trace file is no longer enough, or the first example that loads files
from disk. Both have appeared, which is why the debug inspector and the
filesystem helpers shipped.

Suggested change: `add-debug-inspector` and `add-filesystem-helpers` (both
done).

### Why these stay out

Sessions, assets, and external relay adapters each pull in a store or a
third-party dependency. Compression and HTTP/2 tuning only matter under real
traffic. OTel export only matters when traces must leave the process. Building
them earlier would freeze decisions the examples cannot yet validate. Revisit
an entry when its trigger appears, and open one change per entry rather than one
large "production readiness" change.

## 6. Stario parity backlog

This section records features present in the local `stario/` clone and absent
in stargo. Priorities are about value to stargo, not stario's own ordering:

- **P0** — a production HTTP gap that affects every response, every request, or
  a security boundary.
- **P1** — SDK and developer-experience parity that shapes application code.
- **P2** — tooling, observability, and deployment parity.
- **P3** — small API parity that can wait until a caller needs it.

Each entry names the stario reference, the current stargo state, the scope a
change would cover, and a suggested OpenSpec change. One change per entry.

### 6.1 Whole-response compression (P0)

Status: implemented in `add-response-compression`. `stargo.Compress` is opt-in
middleware that buffers a response until it can choose between identity and
brotli, zstd, or gzip. `sse.Stream` keeps compressing its own events and passes
through the middleware.

Before this change: `Ctx.HTML`, `Ctx.JSON`, and `Ctx.Text` always wrote identity
bytes, while `sse` compressed stream events and `assets` served precompressed
siblings.

Current state: negotiation follows `Accept-Encoding` with q-values and the
preference brotli, then zstd, then gzip. The middleware skips `HEAD`, `1xx`,
`204`, `206`, `304`, already encoded, `no-transform`, non-allowlisted types,
event streams, and bodies below a minimum size. It sets `Content-Encoding` and
`Vary: Accept-Encoding`, drops `Content-Length`, and keeps the response identity
when a handler flushes before the minimum size. `CompressionMinSize`,
`CompressionTypes`, and per-encoder level and window options tune it;
`STARGO_COMPRESSION` and `STARGO_COMPRESSION_MIN_SIZE` set defaults.

Scope covered:

- One response-compression seam shared by `Ctx` responses and streamed bodies,
  with zstd, brotli, and gzip.
- Negotiation from `Accept-Encoding` with q-values, explicit refusal at `q=0`,
  and a documented preference order consistent with the SSE path.
- A minimum size threshold, a content-type allowlist, and skips for `HEAD`,
  already encoded responses, `no-transform`, and `206`/range responses.
- `Vary: Accept-Encoding`, correct `Content-Encoding`, and preservation of
  `Content-Type`, cache headers, and `Content-Length` semantics.
- Configuration for encoder levels and window sizes, with defaults that do not
  dominate handler cost. Follow the existing option-plus-environment pattern;
  explicit options win.
- Tests for q-value selection, refusal, min size, `HEAD`, and a response that
  starts uncompressed and must not switch mid-body.

Depends on: a response-writing seam that can see the final header set before
the first body byte. Overlaps 5.2; reuse its negotiation rules rather than
adding a second implementation.

Trigger: the first deployment with real HTML or JSON traffic, a mobile-heavy
audience, or a proxy that bills egress. Local examples do not need it.

Suggested change: `add-response-compression` (done).

### 6.2 Streaming response writer (P0)

Status: implemented in `add-streaming-responses`. `Ctx.StreamWriter` returns a
writer with `Header`, `WriteHeader`, `Write`, `Flush`, `Close`, `Abort`, and
`State`, so a handler controls the response progressively. States are idle,
started, complete, aborted, and client gone. `Flush` goes through
`http.ResponseController`, so whole-response compression compresses and flushes
each chunk; an early flush below the minimum size stays identity. `Abort` after
headers closes the connection without a terminal chunk, and `Ctx.finish` aborts
a started response whose handler ignored the abort. `HEAD`, a known
`Content-Length`, and chunked framing follow `net/http` behavior.

Before this change: `Ctx.HTML` rendered a gomponents tree into a buffer and
wrote one body. Slow or large pages could not start earlier, and handlers could
not stream partial HTML outside SSE.

Reference: `stario/http/writer.py`. Stario exposes `write_headers`, `write`,
`drain`, `end`, `abort`, and `started`/`completed`/`closing` state, so a handler
controls the response progressively.

Scope covered:

- A writer value on `Ctx` with header, status, write, flush, close, and abort
  methods that keep the framework response-state checks.
- Observable states: idle, started, complete, aborted, and client gone.
- Rules for a second write after completion, an error after headers, a failed
  flush, and a client-gone sticky error.
- `HEAD` behavior, `Content-Length` when known, and chunked framing when unknown.
- Interface with 6.1 so a streamed response compresses and flushes per chunk.
- Tests for time to first byte, ordering, no interleaving, a client-gone write,
  and an abort after a partial body.

Depends on: 6.1 for compressed streaming. Done.

Trigger: progressive SSR, a page that renders above-the-fold before a slow
query, or large file-like responses generated in the handler.

Suggested change: `add-streaming-responses` (done).

### 6.3 Request body helpers and request policy (P0)

Status: implemented in `add-request-policy`. `stargo.WithRequestPolicy` bounds
bodies and headers and sets body, header, idle, and shutdown timeouts. The
server wraps every request body before handlers, and `Ctx.Body`/`Ctx.BodyJSON`
provide typed body reads whose errors map to `413`, `408`, `415`, and `400`.
`forms.Read` and `signals.Read` take the same policy cap.

Before this change: `forms.Read` parsed form bodies with its own limits, and
`signals.Read` bounded a Datastar payload. `Ctx` had no generic body helper, and
the server had no application-wide body or timeout policy.

Scope covered:

- `Ctx.Body` and `Ctx.BodyJSON` with an explicit maximum, a single-read
  contract, and typed errors for too large, malformed, unsupported media type,
  and stalled upload.
- A request-policy option set for maximum body bytes, maximum header bytes,
  header timeout, body timeout, idle/keep-alive timeout, and shutdown drain.
- Status mapping compatible with `HTTPError`: `413`, `408`, `415`, and `400`,
  with the real cause kept in the request span.
- Adoption by `forms.Read` and `signals.Read` so one configured policy governs
  every body reader.
- Tests for an oversized body, a slow body, a second read, an empty body, and a
  handler that reads `r.Body` directly past the limit.

Depends on: nothing. Forms and signals migrate in the same change.

Trigger: the first JSON API, webhook, or upload route outside `forms`, or the
first deployment that needs a global body cap.

Suggested change: `add-request-policy` (done).

### 6.4 Scoped middleware and custom router answers (P0)

Status: implemented in `add-scoped-middleware` and
`add-custom-error-handlers`. `App.UseAt(pattern, middleware...)` applies
middleware to a path prefix in longest-prefix order, inside global middleware
and outside route middleware. `App.Handle`, `App.HandleFunc`, and
`App.HandleHTTP` accept per-route middleware after the handler. `App.NotFound`
and `App.MethodNotAllowed` render custom `404` and `405` answers from the most
specific registered path pattern, a `405` handler receives the allowed methods,
and the `Allow` header is preserved by default. `HTMLStatus`, `JSONStatus`, and
`TextStatus` send a body with an explicit status, and a custom error handler
that writes no body still answers with the matched error status.

Before this change: `App.Use` was global, `App.Handle` took no middleware, and
`net/http` supplied the default `404` and `405` answers.

Reference: `Router.use(pattern, *middleware)`, `Router.not_found`,
`Router.method_not_allowed`, and per-endpoint `middleware=` in
`stario/http/dispatch.py`.

Gap: middleware cannot be scoped to `/api` or `/admin`, a route cannot carry
its own guard, and an application cannot render its own `404` page or a `405`
that lists allowed methods. Wrapping the whole app is the only workaround, and
it forces path checks into every middleware.

Scope a change would cover:

- `App.Use(pattern, middleware...)` with longest-prefix scope and documented
  order relative to global middleware.
- Per-route middleware at registration, applied inside the scoped chain.
- `App.NotFound(pattern, handler)` and `App.MethodNotAllowed(pattern, handler)`
  with allowed-method input and a default that preserves `Allow`.
- Matching rules for patterns with placeholders and catch-alls, plus behavior
  when registrations overlap.
- Tests for ordering, nested scopes, a scoped 404, a scoped 405, and a route
  middleware that rejects before the handler.

Depends on: the current mux and route handles. Host routing (6.5) must not be
forced into this change.

Trigger: the first API area that needs auth or rate limiting without touching
public pages, or the first product that needs a branded 404.

Suggested change: `add-scoped-middleware` and `add-custom-error-handlers`.

### 6.5 Host routing and named route values (P1)

Status: implemented in `add-host-routing` and `add-named-route-values`.
`route.New` accepts `//host/path` targets with exact, `{name}`, and terminal
`{name...}` host labels; exact labels are lowercased at construction.
`Route.Host` and `Route.Target` expose the parsed pieces, `Pattern` includes the
host, and host placeholder values arrive through `Request.PathValue`.
`App.Handle` groups host-qualified handles by host template and dispatches an
exact host before parameterized hosts and the hostless mux; a host miss falls
back to hostless routes. `HrefNamed` and `URLNamed` take alternating name/value
pairs, cover host and path placeholders, and panic on odd, unknown, duplicate,
or missing names.

Before this change: `route.New` rejected host-qualified paths, and `Href`
substituted placeholders positionally only. A raw `HandleFunc("host/path", ...)`
could register something, but no route handle or URL builder followed it.

Reference: host segments in `stario/http/segment.py`, host routing in
`stario/http/dispatch.py`, and keyword values in `Route.href` in
`stario/http/route.py`. Stario supports exact hosts, parameterized host labels,
and terminal host catch-alls, with hostless routes as fallback.

Gap: multi-tenant or subdomain apps could not declare a host route through the
public API, could not build a link for one, and could not name route values. A
positional `Href` becomes fragile as soon as a route has two placeholders.

Scope covered:

- Host patterns in `route.New`: exact, `{name}`, and terminal `{name...}`, with
  lowercasing for exact labels and validation rules.
- Host-aware registration and dispatch with a documented fallback to hostless
  routes and precedence between exact, parameterized, and catch-all hosts.
- `Href` values by placeholder name through `HrefNamed` and `URLNamed`,
  retaining the positional form, plus duplicate and missing-value errors.
- Query and fragment behavior through the existing `URL` builder.
- Tests for host precedence, parameter extraction, catch-all hosts, named
  values, and links that round-trip into dispatch.

Depends on: 6.4 if scoped middleware must apply to host trees; otherwise only
`route`.

Trigger: a real tenant or subdomain feature, or a route with enough placeholders
that positional links cause mistakes.

Suggested change: `add-host-routing` and `add-named-route-values` (done).

### 6.6 Security middleware and safe redirects (P0)

Status: implemented in `add-security-middleware`. The `security` package adds
`Headers` and `SameOrigin`; the `redirect` package adds shared target
normalization for `Ctx.Redirect` and `sse.Stream.Navigate`.

Before this change: `csrf` covered token-based protection for unsafe methods, but
an application that did not add headers by hand shipped none, a cookie login had
no header-only fallback, and redirect or navigation targets received only an
emptiness check.

Current state: `security.Headers` always sets
`X-Content-Type-Options: nosniff`, defaults `X-Frame-Options` to `DENY` and
`Referrer-Policy` to `strict-origin-when-cross-origin`, and adds HSTS with
`includeSubDomains` only through `WithHSTS`. Empty frame or referrer options omit
the header, and a handler may override any of them. `security.SameOrigin` checks
`Sec-Fetch-Site` and `Origin` on unsafe methods, supports `WithAllowSameSite`,
`WithTrustedOrigins`, and `WithExemptPaths` against the raw path, and answers
`403` without calling the handler. `redirect.Normalize` accepts app-relative
paths, network-path references, and absolute http(s) URLs, rejects control
characters, backslashes, other schemes, bare relative paths, and missing hosts,
and percent-encodes the result. Both response paths use it, so a `javascript:`
target cannot reach `Location` or `window.location`.

Scope covered:

- Baseline headers with `nosniff`, configurable frame and referrer policy, and
  opt-in HSTS with `includeSubDomains`.
- A same-origin gate with `Sec-Fetch-Site` and `Origin` rules,
  `WithAllowSameSite`, trusted origins, and exempt raw path prefixes.
- A documented relationship to `csrf`: the header gate is not a replacement for
  tokens on older browsers; both may run.
- Redirect and navigation validation with one shared implementation, including
  percent-encoding and rejection of CR/LF, backslash, non-http(s) schemes, and
  relative paths.
- Tests for each header, cross-origin blocking, trusted origins, exempt
  prefixes, raw-path comparison, and every rejected redirect and navigation
  shape.

Depends on: nothing. `csrf` stays as the token path.

Trigger: the first cookie-authenticated deployment, or any handler that accepts
a redirect target from a form or query. `examples/auth` is that deployment.

Suggested change: `add-security-middleware` (done), covering the safe-redirect
work.

### 6.7 Datastar SDK parity (P1)

Status: partial, with the helper surface implemented in `add-datastar-parity`.
The core attributes, fetch actions, map forms, event variants, and SSE patches exist.

Reference: `stario/datastar/{sse,signals,actions,attributes,tags,debug}.py`.

Remaining gap, in concrete pieces:

- Development: no `debug_inspector` overlay showing live signals.
- Pro attributes: no `Animate`, `CustomValidity`, or `MatchMedia`.

Implemented by `add-datastar-parity`:

- SSE: `ReplaceURL` (`history.replaceState`) next to `Navigate`.
- Request: `IsDatastar` for the `Datastar-Request` header, so one handler can
  branch cleanly between an SSE answer and a page or redirect.
- Bootstrap: `ModuleScript` for the pinned Datastar CDN script tag.
- Actions: `Query`, `Clipboard`, `Intl`, and `Fit`; `Peek`, `SetAll`, and
  `ToggleAll`; an action option for URL query parameters.
- Attributes: `OnRaf`, `OnResize`, `QueryString`, `ReplaceURL`,
  `ScrollIntoView`, `ViewTransition`, and `Signal`.
- Composition: `Effect`, `On`, and `Init` accept several statements;
  `Debounce` and `Throttle` carry typed timing with leading and trailing
  control; `Literal` renders data inside JavaScript expressions.

`Clipboard`, `Intl`, `Fit`, and the URL, scroll, resize, animation, and
view-transition attributes are Pro in the upstream Datastar SDK.
The free browser bundle ignores them, so a page that uses those helpers must load the Pro bundle.

Scope the remaining changes would cover:

- `debug_inspector` as an opt-in component, not injected by default.
- Pro attributes behind one separate change, only when a page actually uses the
  Pro bundle.
- Validation and escaping rules consistent with the existing package: trusted
  JavaScript stays explicit, JSON payloads stay data.

Depends on: `add-datastar-extra-attributes` (done), `add-datastar-parity`
(done), and the existing SSE surface.

Trigger: a live page that needs the debug overlay, or a page that actually uses
the Datastar Pro bundle.

Suggested change: `add-datastar-debug-inspector`, then
`add-datastar-pro-attributes` only if needed.

### 6.8 Markup helper parity (P1)

Status: partial.
The SVG catalog is implemented in `add-svg-catalog`, and the class, style, ARIA, data, comment, and attribute-name helpers are implemented in `add-markup-helpers`.
Baked markup remains.

Reference: `stario/markup/{svg,attributes,baked,slots,types}.py`. Stario ships an
SVG catalog, `classes`, `styles`, `aria`, `data`, `Comment`, attribute-key and
CSS validation, and `baked` static templates with slots.

Current state: `svg` provides typed constructors for the structure, shape,
text, gradient, clip, mask, and pattern elements the examples use, with
SVG-correct attribute casing, gomponents escaping, and a validated `svg.Attr`
escape hatch.
`markup` provides `Classes`, `Styles`, `Aria`, `Data`, `Comment`, and
`ValidateAttributeName`, with deterministic ordering, CSS and name validation,
and a safe comment default.
The chat-room send icon, message classes, inline colors, message data
attribute, and icon ARIA state now render through these packages instead of raw
markup.

Remaining gap: gomponents covers standard HTML and basic attributes, and the
helpers cover the common attribute shapes. Stargo has no precompiled static
template path, which matters for pages whose markup is mostly constant.

Scope the remaining change would cover:

- `baked`-style compilation and slots with and without parameters.
- Tests for a baked template with and without slots.
- Documentation of the compiled template path and its trust boundary.

Depends on: nothing. Keep gomponents as the renderer; do not fork it.

Trigger: a static page that repeats enough markup to justify a compiled template.
The inline SVG and helper triggers shipped; the static-page trigger still waits.

Suggested change: `add-svg-catalog` (done), `add-markup-helpers` (done), then
`add-baked-markup`.

### 6.9 Testing parity (P1)

Status: partial.
`testing` has a buffered client, cookie jar, redirect control,
form and multipart encoding, HTML assertions, an SSE parser, a test tracer, and
a same-origin page checker.
It runs against `httptest.NewServer`.

Reference: `stario/testing/{client,tracer,pages,vtime,wire,load}.py`. Stario runs
tests through the production protocol, exposes `TestTracer` span queries, checks
every reachable page for 5xx, broken links, and duplicate ids, and provides a
virtual-time event loop.

Gap: stargo tests can now assert spans and crawl a page graph, but they cannot
advance timers without sleeping, and they do not exercise framing or compression
because the client uses a real test server.
The `httptest` choice is fine for
handler tests; the missing pieces are virtual time and the wire-level option.

Scope a change would cover:

- A test tracer that records finished spans and answers `Span`, `FindSpan`,
  `Events`, `HasEvent`, and `HasAttribute` queries, with a response-to-span link.
  Done in `add-test-tracer`.
- A page checker that follows local links, reports status problems, broken local
  links, and duplicate ids, and can also check parameterless GET routes.
  Done in `add-page-checker`.
- A virtual clock for tests of debounce, timeout, and sliding expiration, if it
  can be added without making the production clock injectable everywhere.
- A wire-level client that feeds HTTP/1.1 bytes to the handler stack, only if
  framing, compression, or response-start behavior needs coverage.
- Tests for each helper, including a deliberately broken page and a failed span.

Depends on: a stable trace API (6.10 if links and lifecycle land first).

Trigger: the first test that needs to prove a span attribute, the first UI with
enough links that manual page checks miss a break, or a timer-heavy feature that
makes real sleeps slow.
The tracer and page checker wait no longer; virtual time
and the wire client wait for their own triggers.

Suggested change: `add-virtual-time` and `add-wire-test-client` remain.

### 6.10 Telemetry parity (P2)

Status: partial and different. `trace` writes NDJSON, exports OTLP/HTTP, samples,
and propagates W3C context.
It now has a live TTY tracer and a queryable SQLite tracer.
It does not provide stario's span graph features beyond those destinations.

Reference: `stario/telemetry/{tty,sqlite,json,spans,core}.py`. Stario has a live
TTY tracer, a SQLite tracer, span links, `new_trace`, `rename`, batch `attrs`,
an exception helper, and sink statistics.

Gap: there are no span links for cross-trace relationships, no way to rename a
span after creation, no batch attribute setter, no exception helper, and no
sink counters beyond `DroppedSpans` and the SQL store's error counter.

Implemented:

- A TTY tracer with a compact span tree, status, duration, selected attributes,
  events, and an ASCII fallback (`add-tty-tracer`).
- A SQLite tracer with a documented schema, batched writes, error accounting,
  query helpers, and query examples (`add-sqlite-tracer`).

Remaining scope:

- Span links, `NewTrace`, `Rename`, batch `Attrs`, and an `Exception` helper that
  maps to an OTel exception event.
- Sink statistics: dropped spans, serialization errors, writer errors, and last
  error, surfaced on the tracer.
- Tests for link mapping in OTLP, rename after start, and stats after a forced
  drop.

Depends on: the span record and OTLP mapping staying stable. Keep NDJSON and OTLP
working; these are additions, not replacements.

Trigger: cross-trace relationships in a local trace view, or a sink whose
failures need to be visible on the tracer.

Suggested change: `add-span-links`, then `add-telemetry-stats`.

### 6.11 Live directory files and load-time compression (P2)

Status: partial. `assets` indexes and hashes a fixed tree at startup and serves
precompressed siblings. `filesystem` loads individual files with containment
checks and `ReloadOnChange`.

Reference: `Files` in `stario/filesystem.py`. Stario serves a live directory at
a URL prefix with ETag/304, ranges, HEAD, and in-memory compression of
compressible files at load.

Gap: stargo cannot serve a directory whose files change after startup, and it
cannot compress a file at runtime; every compressed variant must exist on disk.
A `Files`-style handler for uploads or generated content is missing.

Scope a change would cover:

- A `files` handler over a directory that resolves per request, with the same
  containment, hidden-file, and symlink rules as `assets`.
- Strong ETags, `304`, ranges, `HEAD`, and cache policy for stable paths.
- Optional in-memory compression at load or first use, reusing 6.1's negotiation
  and bounds; precompressed siblings stay the preferred path.
- A documented story for files added or replaced while serving.
- Tests for a file created after startup, a replaced file, a traversal attempt,
  a range, and a compressed response.

Depends on: 5.3 (done) and 6.1 for runtime compression.

Trigger: an uploads directory, generated reports, or a development mode that
must not restart to serve a new file.

Suggested change: `add-live-files`.

### 6.12 Server configuration, TLS, and Unix sockets (P2)

Status: minimal. `ListenAndServe(addr)` and `Serve(ctx, listener)` cover TCP and
custom listeners. Environment configuration exists only for tracing, console,
and debug.

Reference: `ServerConfig`, `RequestPolicy`, and `server_config_from_env` in
`stario/http/config.py`; TLS loading in `stario/http/tls.py`. Stario reads
`STARIO_*` for host, port, Unix socket, TLS certificate paths, backlog,
compression, request limits, and shutdown.

Gap: stargo has no environment mapping for listen address or server policy, no
TLS certificate/key helper with documented defaults, no Unix-socket helper, and
no connection cap. Applications repeat the same `net.Listen` and `tls.Listen`
code and invent their own env names.

Scope a change would cover:

- A server-config option set and `STARGO_*` environment mapping for host, port,
  Unix socket, TLS certificate/key, read/header/idle timeouts, shutdown timeout,
  maximum header bytes, and maximum connections. Explicit options win.
- `ServeTLS` and `ListenUnix` helpers that keep the existing `Serve` lifecycle.
- A connection cap that rejects or closes excess connections without breaking
  shutdown accounting.
- Documentation of what does not map from stario: worker threads and
  `SO_REUSEPORT` are Go runtime concerns, not stargo options.
- Tests for env precedence, TLS startup, Unix-socket startup, and a capped
  listener.

Depends on: nothing. 6.1 and 6.3 add fields to the same config when they land.

Trigger: the first container or platform deployment, or the first service that
needs TLS termination inside the process or a Unix socket.

Suggested change: `add-server-config`.

### 6.13 Pluggable JSON codec (P2)

Status: not implemented. `encoding/json` is called directly in `Ctx.JSON`,
SSE signal patches, `signals.Read`, telemetry, and testing.

Reference: `stario/json.py` and its process-wide `set_codec(encode, decode)`.
Stario uses one codec for responses, Datastar signals, telemetry, and tests.

Gap: an application that uses a faster or stricter codec cannot swap it without
forking framework packages, and different packages can disagree about number,
time, or custom-type encoding.

Scope a change would cover:

- A `json` package with `SetCodec(encode, decode)`, text and byte encode paths,
  and a documented error contract.
- A default codec with the same behavior as today, so existing applications do
  not change on upgrade.
- Adoption in `Ctx.JSON`, SSE signal patches, `signals.Read`, telemetry, and
  testing helpers.
- A documented concurrency rule: configure at startup, not during live traffic,
  unless replacement is explicitly synchronized.
- Tests for a swapped codec on every adopted path and for a codec that returns
  bytes versus text.

Depends on: nothing. Do not add validation or application models to this seam.

Trigger: an application that already standardizes on another JSON library, or a
profile that shows stdlib encoding as a hot spot.

Suggested change: `add-json-codec`.

### 6.14 Ordered form fields and part limits (P3)

Status: partial. `forms.Form` stores values in maps, so the order of field names
across the submission is lost. The multipart reader relies on stdlib limits and
does not expose a part-header byte cap.

Reference: `Form.items`, `Form.as_dict`, `Form.file_items`, and
`max_part_header_bytes` in `stario/forms/`.

Gap: a handler cannot reproduce submission order for audit, signature, or
rendering purposes, and an oversized part header is rejected only by the stdlib
default.

Scope a change would cover:

- Ordered field and file slices alongside the existing maps, preserving the
  current lookup API.
- `Items`, `AsDict(last bool)`, and `FileItems` methods.
- `WithMaxPartHeaderBytes` with a safe default and a clear error.
- Tests for order, repeated names, empty fields, and an oversized part header.

Depends on: `add-form-parsing` (done).

Trigger: the first form whose order matters, or a security review that wants an
explicit part-header bound.

Suggested change: `add-ordered-form-fields`.

### 6.15 Request state and match information (P3)

Status: not implemented. `Ctx` exposes `W`, `R`, and `Span`; route values come
only from `r.PathValue`, and there is no per-request state bag.

Reference: `Context.state`, `Context.match`, and `Match.pattern`/`Match.params`
in `stario/http/context.py`.

Gap: middleware must invent its own context keys, and a handler cannot read the
matched route pattern or a parameter map from the framework value.

Scope a change would cover:

- A lazily allocated `Ctx.State` map with a documented lifetime of one request.
- A `Ctx.Match` value carrying the pattern and decoded parameters.
- Helpers for middleware that wants to pass a value to the handler without a
  package-level context key.
- Tests for state isolation between requests, nested middleware, and a
  parameterized match.

Depends on: nothing. Keep `r.Context()` and `PathValue` working.

Trigger: the first middleware that needs to hand a value to a handler, or the
first handler that wants the matched pattern for logging or rendering.

Suggested change: `add-request-state`.

### 6.16 Do not port from stario

Stargo is ahead in several areas. Do not replace these with stario behavior:

- Relay: stargo has history, replay, cursors, cross-process transports, and an
  HTTP adapter; stario is process-local only.
- Sessions, auth, CSRF tokens, flash, and the SQL store: stargo has them; stario
  does not.
- OTLP export, sampling, and W3C context propagation: stargo has them.
- Bounded forms, signed cookies, hashed assets, and the request/route debug
  overlay: stargo has them.
- Server worker threads and `SO_REUSEPORT`: Go-specific analogues, not stargo
  features to add.

The parity work above adds missing surface. It must not regress these.

### Order within this backlog

1. `add-response-compression` — done; shared by 6.2 and 6.11.
2. `add-request-policy` — done; one bound for every body reader, closes 6.3.
3. `add-streaming-responses` — done; enables progressive HTML and compressed
   chunks.
4. `add-scoped-middleware`, `add-custom-error-handlers` — done; route-level
   control.
5. `add-host-routing`, `add-named-route-values` — when tenants or subdomains
   appear.
6. `add-security-middleware`, `add-safe-redirects` — done; security boundary
   and shared target validation.
7. `add-datastar-parity` — done for the helper surface; live-page ergonomics,
   with debug and Pro split out.
8. `add-svg-catalog`, `add-markup-helpers` — done; inline SVG and common attribute helpers.
   Next `add-baked-markup` when a static page justifies a compiled template.
9. `add-test-tracer`, `add-page-checker` — done; assertions and crawl coverage.
   `add-virtual-time` and `add-wire-test-client` when a timer or framing test
   needs them.
10. `add-tty-tracer`, `add-sqlite-tracer` — done; local debugging.
    `add-span-links` and `add-telemetry-stats` remain.
11. `add-server-config`, `add-json-codec` — deployment and transport plumbing.
12. `add-live-files` — when uploads or generated files appear.
13. P3 entries when a caller touches the relevant API.

## Recommended order

1. `add-form-parsing` — done
2. `add-cookie-helpers` — done
3. `add-datastar-extra-attributes` — done
4. `add-testing-client` — done
5. Optional items as needed (5.1–5.6 done)
6. `add-user-store` — done; registration, password reset, and an account store
   (5.4)
7. `add-relay-durable-history` — done; replay that survives a restart (5.5)
8. `add-redis-relay-transport`, `add-nats-relay-transport`,
   `add-postgres-relay-transport` — external adapters behind the transport
   interface, one per need (5.5)
9. Section 6 parity backlog, in its own order, only when an entry's trigger
   appears. It is not a prerequisite for the current API.
