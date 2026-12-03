// Package relay is a publish/subscribe for dotted subjects.
//
// Publication never blocks: each subscription keeps at most one pending value
// per subject, so a slow subscriber sees the newest value instead of a backlog.
// Pending subjects are bounded and drops are counted.
//
// Every published value carries a cursor. With WithHistory a relay also retains
// the newest events, and SubscribeFrom replays the ones matching a pattern that
// were published after a cursor, so a reconnecting stream can catch up:
//
//	hub := relay.New[struct{}](relay.WithHistory(256))
//	cursor, ok := sse.LastEventID(r)
//	sub, err := hub.SubscribeFrom(ctx, "room.7.*", cursor)
//	if errors.Is(err, relay.ErrHistoryEvicted) {
//		sub, err = hub.Subscribe(ctx, "room.7.*")
//	}
//
// Replay is at most once per subscription and in publication order; a replayed
// value can be followed by a live value for the same subject, so consumers
// should apply full-fragment patches idempotently.
//
// # Durable history
//
// By default history is in memory. WithPersistentHistory adds a HistoryStore, so
// the retained window survives a restart and cursors continue after the newest
// stored event:
//
//	store, err := relay.NewSQLHistoryStore(database,
//		relay.WithSQLHistoryScope("hub"),
//	)
//	if err != nil {
//		return err
//	}
//	if err := store.EnsureSchema(ctx); err != nil {
//		return err
//	}
//	hub, err := relay.Open[struct{}](ctx,
//		relay.WithHistory(256),
//		relay.WithPersistentHistory(store),
//	)
//	if err != nil {
//		return err
//	}
//	defer hub.Close()
//
// The store contract carries JSON-encoded values, so it stays independent of the
// relay's value type. Every local and injected event is appended with its local
// cursor; a failed append is counted in HistoryFailures and returned by
// HistoryError without stopping delivery. Open and OpenWithTransport report a
// load failure; New and NewWithTransport panic on it.
//
// SQLHistoryStore implements the contract over database/sql with SQLite and
// Postgres dialects. Each row belongs to a scope, so a hub and its nodes can
// share one table without mixing cursor sequences.
//
// # Transports
//
// By default a relay is process-local. NewWithTransport adds a Transport that
// carries events to other processes: local publications are forwarded
// asynchronously, and matching remote events are injected with a fresh local
// cursor, recorded in history, and delivered to local subscriptions:
//
//	hub := relay.New[struct{}](relay.WithHistory(256))
//	node := relay.NewWithTransport[struct{}](
//		httptransport.NewClient[struct{}]("http://hub:8080/relay"),
//		relay.WithHistory(256),
//	)
//	defer node.Close()
//
// Every published event carries an origin, generated for a relay with a
// transport unless WithOrigin sets one. A relay drops a received event with its
// own origin, so a fan-out transport can echo an event back without a second
// local delivery. PublishFrom stamps an explicit origin for a process that
// relays another process's event.
//
// Cursors stay relay-local: a remote event gets the receiving relay's next
// cursor, so Last-Event-ID remains consistent for the relay a browser talks to.
// Ordering is preserved within a subject as delivered by the transport and is
// not promised across subjects or processes. The built-in transports deliver at
// most once; a missed wake-up is recovered by re-reading state on the next event
// or on reconnect.
//
// MemoryTransport fans out inside one process for tests and for connecting
// relays without a network. The httptransport subpackage carries events between
// processes over HTTP.
package relay
