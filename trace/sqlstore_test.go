package trace

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"encoding/json"
	"errors"
	"strings"
	"sync"
	"testing"
	"time"
)

func TestNewSQLStoreValidation(t *testing.T) {
	t.Parallel()

	if _, err := NewSQLStore(nil); err == nil {
		t.Fatal("NewSQLStore(nil) error = nil")
	}

	store, err := NewSQLStore(&sql.DB{})
	if err != nil {
		t.Fatalf("NewSQLStore() error = %v", err)
	}
	if store.table != DefaultSQLTable {
		t.Fatalf("table = %q, want %q", store.table, DefaultSQLTable)
	}
	if store.batchSize != defaultSQLBatchSize {
		t.Fatalf("batchSize = %d, want %d", store.batchSize, defaultSQLBatchSize)
	}
	if store.flushInterval != defaultSQLFlushInterval {
		t.Fatalf("flushInterval = %s", store.flushInterval)
	}
	if store.queueSize != defaultSQLQueueSize {
		t.Fatalf("queueSize = %d, want %d", store.queueSize, defaultSQLQueueSize)
	}
	_ = store.close()

	invalid := []string{"", " spans", "spans ", "schema.spans", "1spans", "spans;drop", "span-table"}
	for _, name := range invalid {
		if _, err := NewSQLStore(&sql.DB{}, WithSQLTable(name)); err == nil {
			t.Errorf("NewSQLStore(table %q) error = nil", name)
		}
	}

	prefixed, err := NewSQLStore(&sql.DB{}, WithSQLTablePrefix("app_"))
	if err != nil {
		t.Fatalf("NewSQLStore(prefix) error = %v", err)
	}
	if prefixed.table != "app_"+DefaultSQLTable {
		t.Fatalf("prefixed table = %q", prefixed.table)
	}
	_ = prefixed.close()

	if _, err := NewSQLStore(&sql.DB{}, WithSQLTablePrefix("bad-")); err == nil {
		t.Fatal("invalid prefix did not fail")
	}
}

func TestSQLStoreEnsureSchema(t *testing.T) {
	t.Parallel()

	database, sqlDB := newFakeSQLDB(t)
	store, err := NewSQLStore(sqlDB)
	if err != nil {
		t.Fatalf("NewSQLStore() error = %v", err)
	}
	t.Cleanup(func() { _ = store.close() })

	ctx := context.Background()
	if err := store.EnsureSchema(ctx); err != nil {
		t.Fatalf("EnsureSchema() error = %v", err)
	}
	if err := store.EnsureSchema(ctx); err != nil {
		t.Fatalf("second EnsureSchema() error = %v", err)
	}

	statements := database.statements()
	if len(statements) != 4 {
		t.Fatalf("statements = %d, want 4: %v", len(statements), statements)
	}
	if !strings.Contains(statements[0], "CREATE TABLE IF NOT EXISTS "+DefaultSQLTable) {
		t.Fatalf("table statement = %q", statements[0])
	}
	if !strings.Contains(statements[1], "CREATE INDEX IF NOT EXISTS "+DefaultSQLTable+"_trace_id_idx") {
		t.Fatalf("index statement = %q", statements[1])
	}
	if !strings.Contains(statements[0], "attributes TEXT") || !strings.Contains(statements[0], "events TEXT") {
		t.Fatalf("table statement has no JSON columns: %q", statements[0])
	}
}

func TestSQLStoreBatchFlush(t *testing.T) {
	t.Parallel()

	database, sqlDB := newFakeSQLDB(t)
	store := mustSQLStore(t, sqlDB, WithSQLBatchSize(2), WithSQLFlushInterval(time.Hour), WithSQLQueueSize(16))
	if err := store.EnsureSchema(context.Background()); err != nil {
		t.Fatalf("EnsureSchema() error = %v", err)
	}
	tracer := New(SQL(store))
	t.Cleanup(func() { _ = tracer.Close() })

	tracer.Start("first", "request").End()
	tracer.Start("second", "request").End()
	waitForSQL(t, func() bool { return database.insertedRows() == 2 })

	tracer.Start("third", "request").End()
	if err := tracer.Close(); err != nil {
		t.Fatalf("Close() error = %v", err)
	}

	if got := database.insertedRows(); got != 3 {
		t.Fatalf("inserted rows = %d, want 3", got)
	}
	inserts := 0
	for _, statement := range database.statements() {
		if strings.HasPrefix(strings.TrimSpace(statement), "INSERT") {
			inserts++
		}
	}
	if inserts != 2 {
		t.Fatalf("insert statements = %d, want 2", inserts)
	}
}

func TestSQLStoreIntervalFlush(t *testing.T) {
	t.Parallel()

	database, sqlDB := newFakeSQLDB(t)
	store := mustSQLStore(t, sqlDB, WithSQLBatchSize(8), WithSQLFlushInterval(10*time.Millisecond), WithSQLQueueSize(16))
	if err := store.EnsureSchema(context.Background()); err != nil {
		t.Fatalf("EnsureSchema() error = %v", err)
	}
	tracer := New(SQL(store))
	t.Cleanup(func() { _ = tracer.Close() })

	tracer.Start("interval", "request").End()
	waitForSQL(t, func() bool { return database.insertedRows() == 1 })
}

func TestSQLStoreMultiRowInsert(t *testing.T) {
	t.Parallel()

	database, sqlDB := newFakeSQLDB(t)
	store := mustSQLStore(t, sqlDB, WithSQLBatchSize(3), WithSQLFlushInterval(time.Hour), WithSQLQueueSize(16))
	if err := store.EnsureSchema(context.Background()); err != nil {
		t.Fatalf("EnsureSchema() error = %v", err)
	}
	tracer := New(SQL(store))
	t.Cleanup(func() { _ = tracer.Close() })

	for index := 0; index < 3; index++ {
		tracer.Start("batch", "request").End()
	}
	waitForSQL(t, func() bool { return database.insertedRows() == 3 })

	inserts := 0
	for _, statement := range database.statements() {
		if strings.HasPrefix(strings.TrimSpace(statement), "INSERT") {
			inserts++
			if got := strings.Count(statement, sqlSpanValues); got != 3 {
				t.Fatalf("placeholder groups = %d, want 3: %q", got, statement)
			}
		}
	}
	if inserts != 1 {
		t.Fatalf("insert statements = %d, want 1", inserts)
	}
	if args := database.lastInsertArgs(); len(args) != 36 {
		t.Fatalf("insert args = %d, want 36", len(args))
	}
}

func TestSQLStoreTablePrefixStatements(t *testing.T) {
	t.Parallel()

	database, sqlDB := newFakeSQLDB(t)
	store := mustSQLStore(t, sqlDB, WithSQLTablePrefix("app_"), WithSQLBatchSize(1))
	if err := store.EnsureSchema(context.Background()); err != nil {
		t.Fatalf("EnsureSchema() error = %v", err)
	}
	tracer := New(SQL(store))
	tracer.Start("prefixed", "request").End()
	if err := tracer.Close(); err != nil {
		t.Fatalf("Close() error = %v", err)
	}

	table := "app_" + DefaultSQLTable
	var schemaTable, schemaIndex, insert bool
	for _, statement := range database.statements() {
		switch {
		case strings.Contains(statement, "CREATE TABLE IF NOT EXISTS "+table+" "):
			schemaTable = true
		case strings.Contains(statement, "CREATE INDEX IF NOT EXISTS "+table+"_trace_id_idx ON "+table+" "):
			schemaIndex = true
		case strings.HasPrefix(strings.TrimSpace(statement), "INSERT INTO "+table+" "):
			insert = true
		}
	}
	if !schemaTable || !schemaIndex || !insert {
		t.Fatalf("prefix statements missing: table=%v index=%v insert=%v: %v",
			schemaTable, schemaIndex, insert, database.statements())
	}
	if _, err := NewSQLStore(&sql.DB{}, WithSQLTablePrefix("bad name")); err == nil {
		t.Fatal("NewSQLStore() accepted a prefix with a space")
	}
}

func TestSQLStoreEmptyAttributesAreNull(t *testing.T) {
	t.Parallel()

	database, sqlDB := newFakeSQLDB(t)
	store := mustSQLStore(t, sqlDB, WithSQLBatchSize(1))
	tracer := New(SQL(store))
	tracer.Start("plain", "request").End()
	if err := tracer.Close(); err != nil {
		t.Fatalf("Close() error = %v", err)
	}

	args := database.lastInsertArgs()
	if len(args) != 12 {
		t.Fatalf("insert args = %d, want 12", len(args))
	}
	if args[10].Value != nil || args[11].Value != nil {
		t.Fatalf("attributes and events = %v, %v, want NULL", args[10].Value, args[11].Value)
	}
}

func TestSQLStoreCloseWhileSpansArrive(t *testing.T) {
	t.Parallel()

	_, sqlDB := newFakeSQLDB(t)
	store := mustSQLStore(t, sqlDB, WithSQLBatchSize(4), WithSQLQueueSize(4))
	tracer := New(SQL(store))

	const count = 32
	var group sync.WaitGroup
	started := make(chan struct{})
	for index := 0; index < count; index++ {
		group.Add(1)
		go func() {
			defer group.Done()
			<-started
			span := tracer.Start("racing", "request")
			if span != nil {
				span.End()
			}
		}()
	}
	close(started)
	if err := tracer.Close(); err != nil {
		t.Fatalf("Close() error = %v", err)
	}
	group.Wait()
	if err := tracer.Close(); err != nil {
		t.Fatalf("second Close() error = %v", err)
	}
	if got := store.Errors(); got != 0 {
		t.Fatalf("Errors() = %d, want 0", got)
	}
}

func TestSQLStoreAttributesAndEventsRoundTrip(t *testing.T) {
	t.Parallel()

	database, sqlDB := newFakeSQLDB(t)
	store := mustSQLStore(t, sqlDB, WithSQLBatchSize(1))
	if err := store.EnsureSchema(context.Background()); err != nil {
		t.Fatalf("EnsureSchema() error = %v", err)
	}
	tracer := New(SQL(store))
	t.Cleanup(func() { _ = tracer.Close() })

	span := tracer.Start("round-trip", "request")
	span.Attr("user.id", 42)
	span.Attr("route", "/rooms")
	span.Event("cache.miss", map[string]any{"key": "lobby"})
	span.End()
	if err := tracer.Close(); err != nil {
		t.Fatalf("Close() error = %v", err)
	}

	args := database.lastInsertArgs()
	if len(args) != 12 {
		t.Fatalf("insert args = %d, want 12", len(args))
	}
	if args[0].Value != span.ID().String() {
		t.Fatalf("span_id = %v", args[0].Value)
	}
	if args[1].Value != span.TraceID().String() {
		t.Fatalf("trace_id = %v", args[1].Value)
	}
	if args[4].Value != "request" {
		t.Fatalf("kind = %v", args[4].Value)
	}

	attributes := decodeSQLJSON[map[string]any](t, args[10].Value)
	if attributes["route"] != "/rooms" {
		t.Fatalf("attributes = %v", attributes)
	}
	if attributes["user.id"] != float64(42) {
		t.Fatalf("user.id = %v", attributes["user.id"])
	}

	events := decodeSQLJSON[[]SpanEvent](t, args[11].Value)
	if len(events) != 1 || events[0].Name != "cache.miss" {
		t.Fatalf("events = %+v", events)
	}
	if events[0].Attributes["key"] != "lobby" {
		t.Fatalf("event attributes = %v", events[0].Attributes)
	}
	if events[0].TimeNS == 0 {
		t.Fatal("event timestamp = 0")
	}
}

func TestSQLStoreInsertErrorAccounting(t *testing.T) {
	t.Parallel()

	database, sqlDB := newFakeSQLDB(t)
	database.setExecError(errors.New("boom"))
	store := mustSQLStore(t, sqlDB, WithSQLBatchSize(2), WithSQLQueueSize(8))

	var hookErr error
	store.errorHook = func(err error) { hookErr = err }

	tracer := New(SQL(store))
	tracer.Start("first", "request").End()
	tracer.Start("second", "request").End()
	if err := tracer.Close(); err != nil {
		t.Fatalf("Close() error = %v", err)
	}

	if got := store.Errors(); got != 1 {
		t.Fatalf("Errors() = %d, want 1", got)
	}
	if store.LastError() == nil || !strings.Contains(store.LastError().Error(), "boom") {
		t.Fatalf("LastError() = %v", store.LastError())
	}
	if hookErr == nil || !strings.Contains(hookErr.Error(), "boom") {
		t.Fatalf("hook error = %v", hookErr)
	}
	if got := tracer.DroppedSpans(); got != 2 {
		t.Fatalf("DroppedSpans() = %d, want 2", got)
	}
}

func TestSQLStoreSerializationErrorAccounting(t *testing.T) {
	t.Parallel()

	database, sqlDB := newFakeSQLDB(t)
	store := mustSQLStore(t, sqlDB, WithSQLBatchSize(1))
	tracer := New(SQL(store))
	span := tracer.Start("bad-attribute", "request")
	span.Attr("bad", func() {})
	span.End()
	if err := tracer.Close(); err != nil {
		t.Fatalf("Close() error = %v", err)
	}

	if got := store.Errors(); got != 1 {
		t.Fatalf("Errors() = %d, want 1", got)
	}
	if got := database.insertedRows(); got != 0 {
		t.Fatalf("inserted rows = %d, want 0", got)
	}
	if got := tracer.DroppedSpans(); got != 1 {
		t.Fatalf("DroppedSpans() = %d, want 1", got)
	}
}

func TestSQLStoreFullQueue(t *testing.T) {
	t.Parallel()

	database, sqlDB := newFakeSQLDB(t)
	release := make(chan struct{})
	var once sync.Once
	database.execHook = func(string, []driver.NamedValue) (driver.Result, error) {
		once.Do(func() { <-release })
		return driver.RowsAffected(1), nil
	}

	store := mustSQLStore(t, sqlDB, WithSQLBatchSize(1), WithSQLQueueSize(1))
	tracer := New(SQL(store))

	started := time.Now()
	for index := 0; index < 50; index++ {
		tracer.Start("blocked", "request").End()
	}
	if elapsed := time.Since(started); elapsed > 500*time.Millisecond {
		t.Fatalf("span completion took %s with a blocked database", elapsed)
	}
	if got := tracer.DroppedSpans(); got == 0 {
		t.Fatal("DroppedSpans() = 0, want dropped spans")
	}

	close(release)
	if err := tracer.Close(); err != nil {
		t.Fatalf("Close() error = %v", err)
	}
}

func TestSQLStoreConcurrentWrites(t *testing.T) {
	t.Parallel()

	database, sqlDB := newFakeSQLDB(t)
	store := mustSQLStore(t, sqlDB, WithSQLBatchSize(8), WithSQLQueueSize(256))
	tracer := New(SQL(store))

	const count = 64
	var group sync.WaitGroup
	for index := 0; index < count; index++ {
		group.Add(1)
		go func() {
			defer group.Done()
			tracer.Start("concurrent", "request").End()
		}()
	}
	group.Wait()
	if err := tracer.Close(); err != nil {
		t.Fatalf("Close() error = %v", err)
	}

	if got := database.insertedRows(); got != count {
		t.Fatalf("inserted rows = %d, want %d", got, count)
	}
	if got := store.Errors(); got != 0 {
		t.Fatalf("Errors() = %d, want 0", got)
	}
}

func TestSQLStoreCloseDrains(t *testing.T) {
	t.Parallel()

	database, sqlDB := newFakeSQLDB(t)
	store := mustSQLStore(t, sqlDB, WithSQLBatchSize(8), WithSQLFlushInterval(time.Hour))
	tracer := New(SQL(store))
	for index := 0; index < 3; index++ {
		tracer.Start("drained", "request").End()
	}
	if err := tracer.Close(); err != nil {
		t.Fatalf("Close() error = %v", err)
	}
	if got := database.insertedRows(); got != 3 {
		t.Fatalf("inserted rows = %d, want 3", got)
	}
}

func TestSQLStoreRecentTraces(t *testing.T) {
	t.Parallel()

	database, sqlDB := newFakeSQLDB(t)
	store := mustSQLStore(t, sqlDB)
	database.queryHook = func(query string, args []driver.NamedValue) (driver.Rows, error) {
		if !strings.Contains(query, "GROUP BY trace_id") {
			t.Fatalf("query = %q", query)
		}
		if !strings.Contains(query, "ORDER BY MIN(start_ns) DESC") {
			t.Fatalf("query does not order by recent start: %q", query)
		}
		if len(args) != 1 || args[0].Value != int64(2) {
			t.Fatalf("limit args = %+v", args)
		}
		return &fakeRows{
			columns: []string{"trace_id", "start", "end", "count", "status"},
			values: [][]driver.Value{
				{"trace-b", int64(20), int64(30), int64(3), "ok"},
				{"trace-a", int64(10), int64(15), int64(1), "error"},
			},
		}, nil
	}

	traces, err := store.RecentTraces(context.Background(), 2)
	if err != nil {
		t.Fatalf("RecentTraces() error = %v", err)
	}
	if len(traces) != 2 {
		t.Fatalf("traces = %d, want 2", len(traces))
	}
	if traces[0].TraceID != "trace-b" || traces[0].SpanCount != 3 || traces[0].Status != "ok" {
		t.Fatalf("first trace = %+v", traces[0])
	}
	_ = store.close()
}

func TestSQLStoreSpansForTrace(t *testing.T) {
	t.Parallel()

	database, sqlDB := newFakeSQLDB(t)
	store := mustSQLStore(t, sqlDB)
	database.queryHook = func(query string, args []driver.NamedValue) (driver.Rows, error) {
		if !strings.Contains(query, "WHERE trace_id = ?") {
			t.Fatalf("query = %q", query)
		}
		if !strings.Contains(query, "ORDER BY start_ns, span_id") {
			t.Fatalf("query does not order by start time: %q", query)
		}
		if len(args) != 1 || args[0].Value != "trace-a" {
			t.Fatalf("args = %+v", args)
		}
		return &fakeRows{
			columns: []string{
				"span_id", "trace_id", "parent_id", "name", "kind", "status",
				"error", "start_ns", "end_ns", "duration_ns", "attributes", "events",
			},
			values: [][]driver.Value{
				{
					"span-1", "trace-a", "", "root", "request", "ok", "",
					int64(10), int64(30), int64(20),
					`{"http.status":200}`,
					`[{"time_ns":15,"name":"rendered","attributes":{"ok":true}}]`,
				},
			},
		}, nil
	}

	spans, err := store.SpansForTrace(context.Background(), "trace-a")
	if err != nil {
		t.Fatalf("SpansForTrace() error = %v", err)
	}
	if len(spans) != 1 {
		t.Fatalf("spans = %d, want 1", len(spans))
	}
	span := spans[0]
	if span.Name != "root" || span.DurationNS != 20 {
		t.Fatalf("span = %+v", span)
	}
	if span.Attributes["http.status"] != float64(200) {
		t.Fatalf("attributes = %v", span.Attributes)
	}
	if len(span.Events) != 1 || span.Events[0].Name != "rendered" || span.Events[0].TimeNS != 15 {
		t.Fatalf("events = %+v", span.Events)
	}
	_ = store.close()
}

func TestSQLStoreMalformedAttributes(t *testing.T) {
	t.Parallel()

	database, sqlDB := newFakeSQLDB(t)
	store := mustSQLStore(t, sqlDB)
	database.queryHook = func(string, []driver.NamedValue) (driver.Rows, error) {
		return &fakeRows{
			columns: []string{
				"span_id", "trace_id", "parent_id", "name", "kind", "status",
				"error", "start_ns", "end_ns", "duration_ns", "attributes", "events",
			},
			values: [][]driver.Value{
				{
					"span-1", "trace-a", "", "root", "request", "ok", "",
					int64(10), int64(30), int64(20), "not-json", nil,
				},
			},
		}, nil
	}

	if _, err := store.SpansForTrace(context.Background(), "trace-a"); err == nil {
		t.Fatal("SpansForTrace() accepted malformed attributes")
	}
	_ = store.close()
}

func TestSQLStoreMalformedEvents(t *testing.T) {
	t.Parallel()

	database, sqlDB := newFakeSQLDB(t)
	store := mustSQLStore(t, sqlDB)
	database.queryHook = func(string, []driver.NamedValue) (driver.Rows, error) {
		return &fakeRows{
			columns: []string{
				"span_id", "trace_id", "parent_id", "name", "kind", "status",
				"error", "start_ns", "end_ns", "duration_ns", "attributes", "events",
			},
			values: [][]driver.Value{
				{
					"span-1", "trace-a", "", "root", "request", "ok", "",
					int64(10), int64(30), int64(20), nil, "not-json",
				},
			},
		}, nil
	}

	if _, err := store.SpansForTrace(context.Background(), "trace-a"); err == nil {
		t.Fatal("SpansForTrace() accepted malformed events")
	}
	_ = store.close()
}

func TestFromEnvSQLOnly(t *testing.T) {
	clearTracingEnv(t)

	_, sqlDB := newFakeSQLDB(t)
	store := mustSQLStore(t, sqlDB)
	tracer := FromEnv(SQL(store))
	if tracer == nil {
		t.Fatal("FromEnv() returned nil with only a SQL destination")
	}
	defer func() { _ = tracer.Close() }()
	if len(tracer.sinks) != 1 {
		t.Fatalf("sinks = %d, want 1", len(tracer.sinks))
	}
}

func TestSQLOptionCombinesWithOtherSinks(t *testing.T) {
	t.Parallel()

	store := mustSQLStore(t, &sql.DB{})
	collector := NewCollector()
	tracer := New(SQL(store), Collect(collector))
	t.Cleanup(func() { _ = tracer.Close() })
	if len(tracer.sinks) != 2 {
		t.Fatalf("sinks = %d, want 2", len(tracer.sinks))
	}
}

func mustSQLStore(t *testing.T, database *sql.DB, opts ...SQLStoreOption) *SQLStore {
	t.Helper()
	store, err := NewSQLStore(database, opts...)
	if err != nil {
		t.Fatalf("NewSQLStore() error = %v", err)
	}
	return store
}

func waitForSQL(t *testing.T, condition func() bool) {
	t.Helper()
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		if condition() {
			return
		}
		time.Sleep(time.Millisecond)
	}
	t.Fatal("timed out waiting for SQL write")
}

func decodeSQLJSON[T any](t *testing.T, value any) T {
	t.Helper()
	text, ok := value.(string)
	if !ok {
		t.Fatalf("value type = %T, want string", value)
	}
	var decoded T
	if err := json.Unmarshal([]byte(text), &decoded); err != nil {
		t.Fatalf("json.Unmarshal(%q) error = %v", text, err)
	}
	return decoded
}
