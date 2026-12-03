# Design

## Context

See `proposal.md` - Why, and `specs/relay/spec.md` for the behavior contract.

`relay.Relay[T]` owns a bounded ring of retained `Event[T]` values and a
monotonic cursor. `SubscribeFrom` decides replay eligibility from the ring: a
cursor older than the oldest retained event fails with `ErrHistoryEvicted`.
Transports inject remote events through the same `publish` path, so a durable
window must cover both local and injected events.

`RelayOption` is non-generic, and making it generic would break inference for
every existing option. The connection already documents this constraint for
`WithTransport`, which is why transport construction has its own constructor.

## Goals / Non-Goals

**Goals:**

- A store contract small enough for a Redis Streams or Postgres adapter later.
- Reload the ring and cursor before the relay accepts publications.
- Persist both local and injected events through one path.
- Keep delivery independent of store health, while making failures visible.
- Ship one real adapter without new dependencies.

**Non-Goals:**

- Exactly-once or transactional delivery between store and subscribers.
- Replicating a stored window between processes; the transport stays live-only.
- Expiring records by wall-clock time; retention is by event count.
- Migrating an existing in-memory relay's history to a store.

## Decisions

### Non-generic store with encoded payloads

The store interface carries `StoredEvent` values whose `Payload` is already
JSON:

```go
type HistoryStore interface {
    Load(ctx context.Context, after uint64) ([]StoredEvent, error)
    Append(ctx context.Context, event StoredEvent, retain int) error
}
```

The relay encodes `Event[T].Value` and decodes loaded payloads, so the store
stays non-generic and can be a normal option. Alternative: a generic
`HistoryStore[T]` plus `Open[T](store)` constructors. Rejected because a
non-generic option keeps `WithPersistentHistory` composable with `WithHistory`
and `WithOrigin`, and because the adapter's SQL code would otherwise be generic
for no gain.

### Option plus error-returning constructors

`WithPersistentHistory(store)` adds the store to the normal option set.
`relay.Open` and `relay.OpenWithTransport` return `(*Relay[T], error)` because
loading a store can fail. `New` and `NewWithTransport` keep their signatures and
panic on a load error, matching their existing contract for programmer errors.
This mirrors the option/constructor split already used for transports.

Persistent history requires `WithHistory(n)` with `n > 0`; the size is both the
in-memory ring and the store's retention bound. A store without a size is a
configuration error, not an unlimited window.

### Reload fills the ring before use

Construction loads records after cursor `0`, keeps the newest `n`, validates
each subject and cursor, decodes each payload, and copies them into the ring.
`seq` becomes the newest loaded cursor. The relay therefore starts with the same
replay state it would have had if the process never stopped, and the browser's
`Last-Event-ID` keeps working.

A load failure aborts construction. A truncated or partially decoded window
would be worse than refusing to start, because clients would silently fall back
to full renders.

### Append after the cursor is assigned, without the relay lock

`publish` assigns the cursor, updates the ring, and collects matching
subscriptions under the lock. It then encodes and appends the record outside
the lock, before delivering to subscribers. Appending outside the lock keeps a
slow database from serializing the whole relay; ordering stays correct because
loading sorts by cursor.

An append error cannot fail `Publish`, which has no error return and must not
block delivery. The relay counts failures and keeps the last error, exposed as
`HistoryFailures` and `HistoryError`. A failed append degrades the stored
window for the next restart but does not break live traffic.

### SQL adapter with a scope, not a table per relay

`SQLHistoryStore` keeps `(scope, cursor)` as the primary key. The scope lets a
hub and several nodes share one SQLite file, which is exactly the chat-room
cluster layout, while each relay loads only its own cursor sequence. A table per
relay would require dynamic DDL and a table-name per process.

The adapter uses `database/sql` only. `EnsureSchema` is idempotent. SQLite uses
`BLOB` and `?` placeholders; Postgres uses `BYTEA` and `$n` placeholders, with
the same statements otherwise. Append and prune run in one transaction so the
retention bound holds even after a crash.

## Risks / Trade-offs

- A synchronous store append adds database latency to `Publish`. Mitigation:
  the append is outside the relay lock, and applications that cannot pay it keep
  the default in-memory history.
- SQLite writers serialize; a hub and nodes writing history to one file can see
  `database is locked`. Mitigation: document a busy timeout, and scope rows so
  contention is limited to the shared file, not the same rows.
- A failed append can leave a gap that makes the stored window older than the
  cursor sequence. Mitigation: the failure counters surface it, and replay
  eviction still falls back to a full render.
- The store holds encoded values, so a schema-breaking type change is not
  migrated. Mitigation: keep stored values small and version them in the
  application if their shape must evolve.

## Migration Plan

1. Create the history table with `EnsureSchema` at startup.
2. Construct the store with a stable scope, then pass it through
   `WithPersistentHistory` to `Open` or `OpenWithTransport`.
3. Deploy the relay; the first start begins at cursor `1` because the store is
   empty.
4. Roll back by removing the option. The table may stay; it is inert without the
   option.
