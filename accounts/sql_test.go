package accounts

import (
	"database/sql"
	"strings"
	"testing"
)

func TestNewSQLStoreRejectsNilDatabase(t *testing.T) {
	if _, err := NewSQLStore(nil); err == nil {
		t.Fatal("NewSQLStore(nil) error = nil")
	}
}

func TestNewSQLStoreRejectsInvalidTable(t *testing.T) {
	names := []string{"", " accounts", "accounts ", "schema.accounts", "1accounts", "accounts;drop", "account-table"}
	for _, name := range names {
		if _, err := NewSQLStore(&sql.DB{}, WithSQLTable(name)); err == nil {
			t.Errorf("NewSQLStore(table %q) error = nil", name)
		}
	}
}

func TestNewSQLStoreDefaults(t *testing.T) {
	store, err := NewSQLStore(&sql.DB{})
	if err != nil {
		t.Fatalf("NewSQLStore() error = %v", err)
	}
	if store.table != DefaultSQLTable {
		t.Errorf("table = %q, want %q", store.table, DefaultSQLTable)
	}
	if store.dialect != DialectSQLite {
		t.Errorf("dialect = %v, want %v", store.dialect, DialectSQLite)
	}
}

func TestSQLStorePlaceholders(t *testing.T) {
	sqlite, err := NewSQLStore(&sql.DB{})
	if err != nil {
		t.Fatalf("NewSQLStore() error = %v", err)
	}
	if got := sqlite.query("SELECT ? , ?"); got != "SELECT ? , ?" {
		t.Errorf("sqlite query = %q", got)
	}

	postgres, err := NewSQLStore(&sql.DB{}, WithSQLDialect(DialectPostgres))
	if err != nil {
		t.Fatalf("NewSQLStore() error = %v", err)
	}
	if got := postgres.query("SELECT ? , ?"); !strings.Contains(got, "$1") || !strings.Contains(got, "$2") {
		t.Errorf("postgres query = %q", got)
	}
}
