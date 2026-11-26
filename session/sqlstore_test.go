package session

import (
	"database/sql"
	"testing"
)

func TestNewSQLStoreRejectsNilDatabase(t *testing.T) {
	t.Parallel()

	if _, err := NewSQLStore(nil); err == nil {
		t.Fatal("NewSQLStore(nil) error = nil")
	}
}

func TestNewSQLStoreRejectsInvalidTable(t *testing.T) {
	t.Parallel()

	names := []string{"", " sessions", "sessions ", "schema.sessions", "1sessions", "sessions;drop", "session-table"}
	for _, name := range names {
		if _, err := NewSQLStore(&sql.DB{}, WithSQLTable(name)); err == nil {
			t.Errorf("NewSQLStore(table %q) error = nil", name)
		}
	}
}

func TestNewSQLStoreDefaults(t *testing.T) {
	t.Parallel()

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

func TestNewSQLStoreAcceptsCustomTable(t *testing.T) {
	t.Parallel()

	store, err := NewSQLStore(&sql.DB{}, WithSQLTable("app_sessions_2"))
	if err != nil {
		t.Fatalf("NewSQLStore() error = %v", err)
	}
	if store.table != "app_sessions_2" {
		t.Errorf("table = %q", store.table)
	}
}

func TestSQLStorePlaceholders(t *testing.T) {
	t.Parallel()

	sqlite, err := NewSQLStore(&sql.DB{})
	if err != nil {
		t.Fatalf("NewSQLStore() error = %v", err)
	}
	query := "SELECT * FROM t WHERE a = ? AND b = ?"
	if got := sqlite.query(query); got != query {
		t.Errorf("sqlite query = %q, want %q", got, query)
	}

	postgres, err := NewSQLStore(&sql.DB{}, WithSQLDialect(DialectPostgres))
	if err != nil {
		t.Fatalf("NewSQLStore() error = %v", err)
	}
	want := "SELECT * FROM t WHERE a = $1 AND b = $2"
	if got := postgres.query(query); got != want {
		t.Errorf("postgres query = %q, want %q", got, want)
	}
}

func TestValidSQLIdentifier(t *testing.T) {
	t.Parallel()

	valid := []string{"sessions", "_sessions", "Sessions2", "a_b_c"}
	for _, name := range valid {
		if !validSQLIdentifier(name) {
			t.Errorf("validSQLIdentifier(%q) = false", name)
		}
	}
	invalid := []string{"", "2sessions", "a-b", "a.b", "a b", "a;b"}
	for _, name := range invalid {
		if validSQLIdentifier(name) {
			t.Errorf("validSQLIdentifier(%q) = true", name)
		}
	}
}
