package relay

import (
	"database/sql"
	"testing"
)

func TestNewSQLHistoryStoreValidation(t *testing.T) {
	t.Parallel()

	if _, err := NewSQLHistoryStore(nil); err == nil {
		t.Fatal("NewSQLHistoryStore(nil) did not fail")
	}

	database := &sql.DB{}
	store, err := NewSQLHistoryStore(database)
	if err != nil {
		t.Fatalf("NewSQLHistoryStore() error = %v", err)
	}
	if store.table != DefaultHistoryTable {
		t.Fatalf("table = %q, want %q", store.table, DefaultHistoryTable)
	}
	if store.scope != DefaultHistoryScope {
		t.Fatalf("scope = %q, want %q", store.scope, DefaultHistoryScope)
	}
	if store.dialect != DialectSQLite {
		t.Fatalf("dialect = %d, want DialectSQLite", store.dialect)
	}

	if _, err := NewSQLHistoryStore(database, WithSQLHistoryTable("bad table")); err == nil {
		t.Fatal("invalid table name did not fail")
	}
	if _, err := NewSQLHistoryStore(database, WithSQLHistoryScope(" ")); err == nil {
		t.Fatal("empty scope did not fail")
	}
	if _, err := NewSQLHistoryStore(database, WithSQLHistoryDialect(SQLDialect(9))); err == nil {
		t.Fatal("unknown dialect did not fail")
	}
}

func TestSQLHistoryStoreQuery(t *testing.T) {
	t.Parallel()

	database := &sql.DB{}
	sqlite, err := NewSQLHistoryStore(database)
	if err != nil {
		t.Fatalf("NewSQLHistoryStore() error = %v", err)
	}
	if got := sqlite.query("SELECT ? , ?"); got != "SELECT ? , ?" {
		t.Fatalf("sqlite query = %q", got)
	}

	postgres, err := NewSQLHistoryStore(database, WithSQLHistoryDialect(DialectPostgres))
	if err != nil {
		t.Fatalf("NewSQLHistoryStore() error = %v", err)
	}
	if got := postgres.query("SELECT ? , ?"); got != "SELECT $1 , $2" {
		t.Fatalf("postgres query = %q", got)
	}
}
