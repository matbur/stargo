package main

import (
	"context"
	"database/sql"
	"path/filepath"
	"reflect"
	"testing"
	"time"

	"github.com/matbur/stargo/session"

	_ "modernc.org/sqlite"
)

func openTestDatabase(t *testing.T, path string) *sql.DB {
	t.Helper()

	database, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatalf("sql.Open() error = %v", err)
	}
	if path == ":memory:" {
		database.SetMaxOpenConns(1)
		database.SetMaxIdleConns(1)
	}
	t.Cleanup(func() { _ = database.Close() })
	return database
}

func newTestSQLStore(t *testing.T, database *sql.DB, opts ...session.SQLStoreOption) *session.SQLStore {
	t.Helper()

	store, err := session.NewSQLStore(database, opts...)
	if err != nil {
		t.Fatalf("NewSQLStore() error = %v", err)
	}
	if err := store.EnsureSchema(context.Background()); err != nil {
		t.Fatalf("EnsureSchema() error = %v", err)
	}
	return store
}

func sampleRecord() session.Record {
	created := time.Unix(0, time.Now().Add(-time.Minute).UnixNano())
	return session.Record{
		Values: map[string]any{
			"user":  "demo",
			"count": float64(3),
			"roles": []any{"admin", "editor"},
		},
		Created: created,
		Expires: created.Add(time.Hour),
	}
}

func TestSQLStoreRoundTrip(t *testing.T) {
	t.Parallel()

	ctx := context.Background()
	store := newTestSQLStore(t, openTestDatabase(t, ":memory:"))
	record := sampleRecord()

	if err := store.Save(ctx, "session-1", record); err != nil {
		t.Fatalf("Save() error = %v", err)
	}
	loaded, ok, err := store.Load(ctx, "session-1")
	if err != nil {
		t.Fatalf("Load() error = %v", err)
	}
	if !ok {
		t.Fatal("Load() ok = false")
	}
	if !reflect.DeepEqual(loaded.Values, record.Values) {
		t.Errorf("values = %#v, want %#v", loaded.Values, record.Values)
	}
	if !loaded.Created.Equal(record.Created) {
		t.Errorf("created = %v, want %v", loaded.Created, record.Created)
	}
	if !loaded.Expires.Equal(record.Expires) {
		t.Errorf("expires = %v, want %v", loaded.Expires, record.Expires)
	}

	record.Values["user"] = "other"
	if err := store.Save(ctx, "session-1", record); err != nil {
		t.Fatalf("Save() update error = %v", err)
	}
	loaded, ok, err = store.Load(ctx, "session-1")
	if err != nil || !ok {
		t.Fatalf("Load() after update = %v, %v", ok, err)
	}
	if loaded.Values["user"] != "other" {
		t.Errorf("user = %v, want other", loaded.Values["user"])
	}
}

func TestSQLStoreSurvivesReopen(t *testing.T) {
	t.Parallel()

	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "sessions.db")
	record := sampleRecord()

	first := openTestDatabase(t, path)
	store := newTestSQLStore(t, first)
	if err := store.Save(ctx, "session-1", record); err != nil {
		t.Fatalf("Save() error = %v", err)
	}
	if err := first.Close(); err != nil {
		t.Fatalf("Close() error = %v", err)
	}

	second := openTestDatabase(t, path)
	reopened := newTestSQLStore(t, second)
	loaded, ok, err := reopened.Load(ctx, "session-1")
	if err != nil {
		t.Fatalf("Load() error = %v", err)
	}
	if !ok {
		t.Fatal("Load() after reopen = false")
	}
	if !reflect.DeepEqual(loaded.Values, record.Values) {
		t.Errorf("values = %#v, want %#v", loaded.Values, record.Values)
	}
}

func TestSQLStoreExpiredLoadRemovesRow(t *testing.T) {
	t.Parallel()

	ctx := context.Background()
	database := openTestDatabase(t, ":memory:")
	store := newTestSQLStore(t, database)
	record := sampleRecord()
	record.Expires = time.Now().Add(-time.Minute)

	if err := store.Save(ctx, "session-1", record); err != nil {
		t.Fatalf("Save() error = %v", err)
	}
	if _, ok, err := store.Load(ctx, "session-1"); err != nil || ok {
		t.Fatalf("Load() = %v, %v, want false, nil", ok, err)
	}

	var count int
	if err := database.QueryRow("SELECT COUNT(*) FROM stargo_sessions").Scan(&count); err != nil {
		t.Fatalf("count query error = %v", err)
	}
	if count != 0 {
		t.Errorf("rows = %d, want 0", count)
	}
}

func TestSQLStoreDelete(t *testing.T) {
	t.Parallel()

	ctx := context.Background()
	store := newTestSQLStore(t, openTestDatabase(t, ":memory:"))
	if err := store.Save(ctx, "session-1", sampleRecord()); err != nil {
		t.Fatalf("Save() error = %v", err)
	}
	if err := store.Delete(ctx, "session-1"); err != nil {
		t.Fatalf("Delete() error = %v", err)
	}
	if _, ok, err := store.Load(ctx, "session-1"); err != nil || ok {
		t.Fatalf("Load() = %v, %v, want false, nil", ok, err)
	}
	if err := store.Delete(ctx, "missing"); err != nil {
		t.Errorf("Delete(missing) error = %v", err)
	}
}

func TestSQLStoreSweep(t *testing.T) {
	t.Parallel()

	ctx := context.Background()
	store := newTestSQLStore(t, openTestDatabase(t, ":memory:"))

	expired := sampleRecord()
	expired.Expires = time.Now().Add(-time.Minute)
	if err := store.Save(ctx, "expired", expired); err != nil {
		t.Fatalf("Save(expired) error = %v", err)
	}
	if err := store.Save(ctx, "live", sampleRecord()); err != nil {
		t.Fatalf("Save(live) error = %v", err)
	}

	removed, err := store.Sweep(ctx)
	if err != nil {
		t.Fatalf("Sweep() error = %v", err)
	}
	if removed != 1 {
		t.Errorf("Sweep() = %d, want 1", removed)
	}
	if _, ok, err := store.Load(ctx, "expired"); err != nil || ok {
		t.Fatalf("Load(expired) = %v, %v, want false, nil", ok, err)
	}
	if _, ok, err := store.Load(ctx, "live"); err != nil || !ok {
		t.Fatalf("Load(live) = %v, %v, want true, nil", ok, err)
	}
}

func TestSQLStoreCustomTable(t *testing.T) {
	t.Parallel()

	ctx := context.Background()
	database := openTestDatabase(t, ":memory:")
	store := newTestSQLStore(t, database, session.WithSQLTable("auth_sessions"))

	if err := store.Save(ctx, "session-1", sampleRecord()); err != nil {
		t.Fatalf("Save() error = %v", err)
	}
	if _, ok, err := store.Load(ctx, "session-1"); err != nil || !ok {
		t.Fatalf("Load() = %v, %v, want true, nil", ok, err)
	}

	var count int
	if err := database.QueryRow(
		"SELECT COUNT(*) FROM sqlite_master WHERE type = 'table' AND name = 'stargo_sessions'",
	).Scan(&count); err != nil {
		t.Fatalf("table query error = %v", err)
	}
	if count != 0 {
		t.Errorf("default table exists with custom table configured")
	}
}
