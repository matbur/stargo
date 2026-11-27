# Stargo roadmap

Status: sections 1–4, 5.1–5.6, relay replay and cross-process transports (5.5),
and the durable session store (5.4) are implemented. Three optional changes
remain, each waiting for its trigger:

- `add-user-store` — registration, password reset, and a user store (5.4).
- `add-relay-durable-history` — relay history that survives a restart (5.5).
- `add-redis-relay-transport` — at-least-once external adapter (also NATS or
  Postgres variants) behind the existing transport interface (5.5).

The rest of section 5 lists optional work that stays out until a concrete
example needs it.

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
`add-flash-messages`, and the durable SQL store in `add-sql-session-store`. A
user store remains.

Current state: `cookies` provides `Set`, `Delete`, `Read`, and `SignedCookie`
with key rotation, prefix validation, and the standard attributes. `session`
adds a cookie-backed id, a store contract, `MemoryStore`, `SQLStore`, sliding
and absolute expiration, rotation, destruction, and loading middleware. `auth`
adds argon2id password hashing, constant-time verification, session-backed
`Login`/`Logout`, and the `RequireUser` gate with a redirect or a custom
unauthorized response. `flash` adds a bounded, JSON-backed queue of typed
notices that survives one redirect; the auth example shows a login confirmation
once. The chat-room example mints a display identity from query parameters and
Datastar signals; that is not authentication.

Gap: an application still has no registration or user store. `RequireUser`,
argon2id login, CSRF tokens, and a durable session store already cover the
request gate and session persistence.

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
  if the first example needs it. Not started; see `add-user-store`.

Depends on: `cookies`, which is already implemented. Sessions are the
foundation; authentication is a separate, thinner change on top.

Trigger: a real account model, an admin area, or any multi-user example where
the chat-room's minted identity is no longer acceptable. The user store adds a
second trigger: accounts that must survive a restart or be created by users.

Suggested change: `add-sessions`, `add-auth-middleware`,
`add-csrf-protection`, and `add-flash-messages` (all done), then
`add-sql-session-store` (done) when sessions must survive a restart, then
`add-user-store` when accounts must outlive a restart or support registration.

### 5.5 Replay and cross-process relay

Status: replay implemented in `add-relay-replay`, transports in
`add-relay-transports`. Durable history (`add-relay-durable-history`) and the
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
hub handler and client over JSON and SSE. The chat-room example runs as a hub
plus nodes against one SQLite file.

Gap: there is no durable relay history, so a node that is disconnected misses
live events until it reconnects, and a restart loses the replay window. Only the
HTTP adapter ships; Redis Streams, NATS, and Postgres `LISTEN`/`NOTIFY` remain
optional adapters behind the same interface.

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
  cursor older than the stored window. Not started; see
  `add-relay-durable-history`.
- One change per external adapter behind the transport interface: Redis
  Streams (`add-redis-relay-transport`), NATS (`add-nats-relay-transport`), or
  Postgres `LISTEN`/`NOTIFY` (`add-postgres-relay-transport`). Only the interface
  and the HTTP adapter exist today.

Depends on: `sse.WithEventID` and the cursor model from `add-relay-replay`.
Durable replay needs a store choice, which is why the adapters are separate.

Trigger: more than one app instance, or a client that must not miss patches
after a long reconnect. A single-process example does not need either. The
chat-room cluster mode covers the first trigger; the second still waits for a
durable adapter or `add-relay-durable-history`.

Suggested change: `add-relay-replay` (done), `add-relay-transports` (done),
then `add-relay-durable-history` when replay must survive a restart, then one
change per external adapter such as `add-redis-relay-transport` when a
deployment needs at-least-once delivery.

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

## Recommended order

1. `add-form-parsing` — done
2. `add-cookie-helpers` — done
3. `add-datastar-extra-attributes` — done
4. `add-testing-client` — done
5. Optional items as needed (5.1–5.6 done)
6. `add-user-store` — registration, password reset, and an account store (5.4)
7. `add-relay-durable-history` — replay that survives a restart (5.5)
8. `add-redis-relay-transport`, `add-nats-relay-transport`,
   `add-postgres-relay-transport` — external adapters behind the transport
   interface, one per need (5.5)
