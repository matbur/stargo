package main

import (
	"context"
	"testing"

	chatdb "github.com/matbur/stargo/examples/chat-room/app/db"
	"github.com/matbur/stargo/trace"
)

// TestTraceSQLStoreWithSQLite exercises the documented schema, inserts, query
// helpers, and SQL examples against a real SQLite driver instead of the fake
// database/sql driver used by the trace package tests.
func TestTraceSQLStoreWithSQLite(t *testing.T) {
	t.Parallel()

	database, err := chatdb.Open(":memory:")
	if err != nil {
		t.Fatalf("Open() error = %v", err)
	}
	t.Cleanup(func() { _ = database.Close() })

	ctx := context.Background()
	store, err := trace.NewSQLStore(database.DB, trace.WithSQLBatchSize(2))
	if err != nil {
		t.Fatalf("NewSQLStore() error = %v", err)
	}
	t.Cleanup(func() { _ = store.Close() })

	if err := store.EnsureSchema(ctx); err != nil {
		t.Fatalf("EnsureSchema() error = %v", err)
	}
	if err := store.EnsureSchema(ctx); err != nil {
		t.Fatalf("second EnsureSchema() error = %v", err)
	}

	tracer := trace.New(trace.SQL(store))
	root := tracer.Start("GET /rooms", "request")
	root.Attr("http.status", 200)
	child, err := root.Step("db.rooms")
	if err != nil {
		t.Fatalf("Step() error = %v", err)
	}
	child.Attr("db.rows", 3)
	child.Event("cache.miss", map[string]any{"key": "lobby"})
	child.End()
	root.End()
	if err := tracer.Close(); err != nil {
		t.Fatalf("Close() error = %v", err)
	}

	traces, err := store.RecentTraces(ctx, 10)
	if err != nil {
		t.Fatalf("RecentTraces() error = %v", err)
	}
	if len(traces) != 1 {
		t.Fatalf("traces = %d, want 1", len(traces))
	}
	if traces[0].TraceID != root.TraceID().String() || traces[0].SpanCount != 2 || traces[0].Status != "ok" {
		t.Fatalf("trace = %+v", traces[0])
	}

	spans, err := store.SpansForTrace(ctx, root.TraceID().String())
	if err != nil {
		t.Fatalf("SpansForTrace() error = %v", err)
	}
	if len(spans) != 2 {
		t.Fatalf("spans = %d, want 2", len(spans))
	}
	for index := 1; index < len(spans); index++ {
		if spans[index].StartNS < spans[index-1].StartNS {
			t.Fatalf("spans are not ordered by start time: %+v", spans)
		}
	}
	var rootRecord, childRecord *trace.SpanRecord
	for index := range spans {
		switch spans[index].Name {
		case "GET /rooms":
			rootRecord = &spans[index]
		case "db.rooms":
			childRecord = &spans[index]
		}
	}
	if rootRecord == nil || childRecord == nil {
		t.Fatalf("spans = %+v", spans)
	}
	if rootRecord.Attributes["http.status"] != float64(200) {
		t.Fatalf("root attributes = %v", rootRecord.Attributes)
	}
	if childRecord.ParentID != rootRecord.SpanID {
		t.Fatalf("child parent = %q, want %q", childRecord.ParentID, rootRecord.SpanID)
	}
	if len(childRecord.Events) != 1 || childRecord.Events[0].Name != "cache.miss" {
		t.Fatalf("child events = %+v", childRecord.Events)
	}
	if childRecord.Events[0].Attributes["key"] != "lobby" {
		t.Fatalf("child event attributes = %v", childRecord.Events[0].Attributes)
	}

	var status int64
	if err := database.QueryRowContext(ctx,
		`SELECT json_extract(attributes, '$."http.status"') FROM stargo_spans WHERE name = ?`,
		"GET /rooms",
	).Scan(&status); err != nil {
		t.Fatalf("json_extract query error = %v", err)
	}
	if status != 200 {
		t.Fatalf("json_extract status = %d, want 200", status)
	}

	var childName, parentName string
	if err := database.QueryRowContext(ctx,
		`SELECT child.name, parent.name
		 FROM stargo_spans AS child
		 LEFT JOIN stargo_spans AS parent ON parent.span_id = child.parent_id
		 WHERE child.name = ?`,
		"db.rooms",
	).Scan(&childName, &parentName); err != nil {
		t.Fatalf("tree join query error = %v", err)
	}
	if childName != "db.rooms" || parentName != "GET /rooms" {
		t.Fatalf("tree join = %q under %q", childName, parentName)
	}
}
