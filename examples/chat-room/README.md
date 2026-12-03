# Chat room

A multi-feature Stargo application: a lobby, one chat page per room, SQLite
persistence, a per-tab visitor identity, and live Datastar updates over
Server-Sent Events.

The module is separate from the framework on purpose. The core keeps three
direct dependencies (`maragu.dev/gomponents` for HTML, plus
`github.com/andybalholm/brotli` and `github.com/klauspost/compress` for stream
compression); this example adds `modernc.org/sqlite` through a `replace`
directive. Read it as the step after
[`../hello`](../hello/) and [`../hello-world`](../hello-world/).

## Run

```sh
cd examples/chat-room
go run .
```

Open <http://localhost:8080>. The default database is in memory, so the example
starts with an empty lobby on every run.

The browser must be able to load the pinned Datastar bundle from
`cdn.jsdelivr.net`; the page embeds its CSS, so no other request is needed.
Datastar is loaded through `datastar.ModuleScript()`, which pins the `v1.0.5`
URL in the framework; a branch URL would make the example change under you.

## Test

```sh
cd examples/chat-room
go vet ./...
go test -race ./...
go build ./...
```

Live tests start the app on a real listener and read the event stream as lines.

## Layout

```
main.go                  config, database, relay, route registration, server
app/config               CHAT_DB_PATH, CHAT_ADDR, relay scope, and trace SQL handling
app/db                   SQLite open, pool limits, schema application
app/common               identity, page shell, embedded CSS, truncation
app/routes               every route handle, as a leaf package
app/features/lobby       room list page, live stream, create and delete
app/features/room        room page, live stream, send and typing commands
```

`app/routes` imports only `route`. Both features import it, so neither feature
needs to import the other to build a link. Subjects stay with their feature:
`lobby` owns `lobby.changed`, and `room` owns the `room.<id>.*` helpers.

## Routes

| Route | Purpose |
|---|---|
| `GET /` | Lobby page, minted or restored identity, room cards |
| `GET /live` | Lobby SSE stream, patches `#lobby-live` |
| `POST /rooms` | Create a room from dialog signals, navigate to it |
| `DELETE /rooms/{room_id}` | Delete the room, its messages, and presence |
| `GET /rooms/{room_id}` | Room page with history and online users |
| `GET /rooms/{room_id}/live` | Room SSE stream, patches `#room-live` |
| `POST /rooms/{room_id}/send` | Store one message |
| `POST /rooms/{room_id}/typing` | Store the sender's typing flag |

Commands answer `204` after the state change. A missing room, a missing
identity, or an absent user answers with an SSE navigation instead of storing
anything.

## Persistence

`CHAT_DB_PATH` selects the SQLite file. Unset or empty means `:memory:`.

```sh
CHAT_DB_PATH=./chat.db go run .
```

An in-memory database is private to one connection, so the pool is limited to
one connection for that path. File databases use the normal pool.

The schema is applied with idempotent `CREATE ... IF NOT EXISTS` statements at
startup. Rooms, messages, and presence share one database. Each room keeps the
newest 100 messages and renders them oldest first.

The relay replay window also lives in that database, in
`stargo_relay_history`. A restart reloads the newest 256 wake-up events and
continues the cursor sequence, so a browser that reconnects with
`Last-Event-ID` can still replay instead of rendering from scratch.
`CHAT_RELAY_SCOPE` names the relay's rows; the default is `local`, or `hub` and
`node` in cluster mode.

Presence is process-local and best effort: it is deleted when a stream ends,
but a crash can leave stale rows in a file database until the room is deleted or
the process restarts.

Identity is per browser tab. The page embeds a fresh eight-character id,
adjective-animal username, and color as Datastar signals, and a small init
script restores the values from `sessionStorage` on later loads in that tab.

## Tracing

The example uses the framework tracer, so the standard tracing variables work
unchanged.

```sh
# Live terminal tree.
STARGO_TRACE_TTY=1 CHAT_DB_PATH=./chat.db go run .

# Live tree plus spans in the example's SQLite database.
STARGO_TRACE_TTY=1 CHAT_TRACE_SQL=1 CHAT_DB_PATH=./chat.db go run .

# NDJSON plus the SQLite store.
TRACE=trace.ndjson CHAT_TRACE_SQL=1 CHAT_DB_PATH=./chat.db go run .
```

`CHAT_TRACE_SQL=1` creates `stargo_spans` in the same database and adds
`trace.SQL` to the tracer built from the environment.
The TTY destination is driven only by `STARGO_TRACE_TTY*`, so it can be enabled
or disabled without changing the SQL option.

A recent request:

```sql
SELECT trace_id, MIN(start_ns), MAX(end_ns), COUNT(*)
FROM stargo_spans
GROUP BY trace_id
ORDER BY MIN(start_ns) DESC
LIMIT 10;
```

A span tree:

```sql
SELECT child.name, child.duration_ns / 1e6 AS ms, parent.name AS parent
FROM stargo_spans AS child
LEFT JOIN stargo_spans AS parent ON parent.span_id = child.parent_id
WHERE child.trace_id = ?
ORDER BY child.start_ns;
```

## Cluster mode

One process can act as the relay hub and any number of processes can share its
event stream. Every process needs the same file-backed database, because a
publish is only a wake-up that tells a handler to re-read state.

```sh
# hub
CHAT_HUB=1 CHAT_ADDR=:8080 CHAT_DB_PATH=./chat.db go run .

# node, in another terminal
CHAT_HUB_URL=http://localhost:8080/relay CHAT_ADDR=:8081 CHAT_DB_PATH=./chat.db go run .
```

`CHAT_HUB=1` mounts `POST /relay/publish` and `GET /relay/events`.
`CHAT_HUB_URL` builds the relay with an HTTP transport client, so a publish on
one process wakes handlers on every process. The two variables are mutually
exclusive.

Delivery is live and at most once. A node that is disconnected misses events
until it reconnects. Each process keeps its own durable replay history in the
shared database, scoped by `CHAT_RELAY_SCOPE`, so a browser reconnect resumes
against the relay of the node it talks to even after that node restarts. Set a
distinct scope when several processes share one file.

## Notes

- The lobby live stream subscribes to `*` and filters for `lobby.*`, `.presence`,
  and `.deleted`; message and typing traffic is ignored there.
- The room live stream subscribes to `room.<id>.*`, registers presence after the
  subscription, and removes it from a deferred cleanup.
- Both live streams resume from `Last-Event-ID` through `SubscribeFrom` and
  stamp each patch with the relay cursor as its event id. A reconnect after a
  short drop replays the missed events; a cursor older than the relay's
  256-event history falls back to a live subscription plus a full render.
- Replayed and live patches re-render the whole `#room-live` or `#lobby-live`
  fragment, so applying the same patch twice is harmless.
- Subscriptions use the relay's default bounded size, not `Latest()`, so a room
  creation and a presence change arriving together are both delivered.
