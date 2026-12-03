// Command chat-room is the multi-feature Stargo example: a lobby, per-room
// chat pages, SQLite persistence, and Datastar live updates.
package main

import (
	"context"
	"log"

	"github.com/matbur/stargo"
	"github.com/matbur/stargo/examples/chat-room/app/config"
	chatdb "github.com/matbur/stargo/examples/chat-room/app/db"
	"github.com/matbur/stargo/examples/chat-room/app/features/lobby"
	"github.com/matbur/stargo/examples/chat-room/app/features/room"
	"github.com/matbur/stargo/relay"
	"github.com/matbur/stargo/relay/httptransport"
	"github.com/matbur/stargo/trace"
)

func newApp(database *chatdb.DB, hub *relay.Relay[struct{}], opts ...stargo.Option) *stargo.App {
	app := stargo.New(opts...)
	lobby.Page{Database: database, Relay: hub}.Register(app)
	room.Page{Database: database, Relay: hub}.Register(app)
	return app
}

// relayHistorySize keeps enough events for a reconnecting browser to catch up
// when it was away only briefly. It is also the retention bound of the SQLite
// history table.
const relayHistorySize = 256

// newRelay keeps the replay window in the shared SQLite database, so a restart
// does not force every browser to render from scratch. With a hub URL, the
// relay also carries events to and from the hub process.
func newRelay(ctx context.Context, cfg config.Config, database *chatdb.DB) (*relay.Relay[struct{}], error) {
	store, err := relay.NewSQLHistoryStore(
		database.DB,
		relay.WithSQLHistoryScope(cfg.RelayScope),
	)
	if err != nil {
		return nil, err
	}
	if err := store.EnsureSchema(ctx); err != nil {
		return nil, err
	}
	opts := []relay.RelayOption{
		relay.WithHistory(relayHistorySize),
		relay.WithPersistentHistory(store),
	}
	if cfg.HubURL == "" {
		return relay.Open[struct{}](ctx, opts...)
	}
	return relay.OpenWithTransport[struct{}](
		ctx,
		httptransport.NewClient[struct{}](cfg.HubURL),
		opts...,
	)
}

func main() {
	cfg := config.FromEnv()
	if cfg.Hub && cfg.HubURL != "" {
		log.Fatal("CHAT_HUB and CHAT_HUB_URL are mutually exclusive")
	}

	database, err := chatdb.Open(cfg.DBPath)
	if err != nil {
		log.Fatal(err)
	}
	defer func() { _ = database.Close() }()

	if err := database.ApplySchema(room.Schema); err != nil {
		log.Fatal(err)
	}

	hub, err := newRelay(context.Background(), cfg, database)
	if err != nil {
		log.Fatal(err)
	}
	defer func() { _ = hub.Close() }()

	// The environment still drives the file, TTY, and OTLP destinations.
	// CHAT_TRACE_SQL adds the example's SQLite database as a local span store.
	traceOptions := []trace.Option{trace.ServiceName("chat-room")}
	var traceStore *trace.SQLStore
	if cfg.TraceSQL {
		store, err := trace.NewSQLStore(database.DB)
		if err != nil {
			log.Fatal(err)
		}
		if err := store.EnsureSchema(context.Background()); err != nil {
			log.Fatal(err)
		}
		traceStore = store
		traceOptions = append(traceOptions, trace.SQL(store))
	}
	tracer := trace.FromEnv(traceOptions...)
	if tracer == nil && traceStore != nil {
		// TRACE=0 disables tracing even when CHAT_TRACE_SQL is set.
		_ = traceStore.Close()
	}

	app := newApp(database, hub, stargo.WithTracer(tracer))
	defer func() { _ = app.Close() }()

	if cfg.Hub {
		app.HandleHTTP("POST /relay/publish", httptransport.PublishHandler(hub))
		app.HandleHTTP("GET /relay/events", httptransport.EventsHandler(hub))
	}

	if err := app.ListenAndServe(cfg.Addr); err != nil {
		log.Fatal(err)
	}
}
