// Package relay is a process-local publish/subscribe for dotted subjects.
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
// should apply full-fragment patches idempotently. History is in memory only:
// the relay still provides neither durability nor cross-process delivery.
package relay
