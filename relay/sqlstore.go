package relay

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
)

// DefaultHistoryTable is the table SQLHistoryStore uses when no table name is
// configured.
const DefaultHistoryTable = "stargo_relay_history"

// DefaultHistoryScope is the scope SQLHistoryStore uses when no scope is
// configured.
const DefaultHistoryScope = "default"

// SQLDialect selects the SQL placeholder style and binary column type.
type SQLDialect int

const (
	// DialectSQLite uses `?` placeholders and a BLOB payload. It is the
	// default.
	DialectSQLite SQLDialect = iota
	// DialectPostgres uses `$1`, `$2`, and so on, and a BYTEA payload.
	DialectPostgres
)

// SQLHistoryStore keeps relay history in a SQL table.
//
// Every row belongs to a scope, so several relays can share one table without
// mixing cursor sequences. The primary key is (scope, event_cursor). Values are
// stored as JSON bytes, matching StoredEvent.Payload.
//
// Call EnsureSchema once before the first use. The statements are idempotent.
type SQLHistoryStore struct {
	db      *sql.DB
	table   string
	scope   string
	dialect SQLDialect
}

// SQLHistoryStoreOption configures a SQLHistoryStore.
type SQLHistoryStoreOption func(*SQLHistoryStore)

// WithSQLHistoryTable sets the table name. The name must be a plain SQL
// identifier: letters, digits, and underscores, not starting with a digit.
func WithSQLHistoryTable(name string) SQLHistoryStoreOption {
	return func(s *SQLHistoryStore) { s.table = name }
}

// WithSQLHistoryScope namespaces this store's rows. Use a distinct scope for
// each process that shares one table.
func WithSQLHistoryScope(scope string) SQLHistoryStoreOption {
	return func(s *SQLHistoryStore) { s.scope = scope }
}

// WithSQLHistoryDialect sets the placeholder style. The default is
// DialectSQLite.
func WithSQLHistoryDialect(dialect SQLDialect) SQLHistoryStoreOption {
	return func(s *SQLHistoryStore) { s.dialect = dialect }
}

// NewSQLHistoryStore returns a store backed by db.
//
// The database is not opened or migrated here. Call EnsureSchema before
// constructing a relay with the store.
func NewSQLHistoryStore(db *sql.DB, opts ...SQLHistoryStoreOption) (*SQLHistoryStore, error) {
	if db == nil {
		return nil, errors.New("relay: SQL history database is nil")
	}
	store := &SQLHistoryStore{
		db:      db,
		table:   DefaultHistoryTable,
		scope:   DefaultHistoryScope,
		dialect: DialectSQLite,
	}
	for _, opt := range opts {
		if opt != nil {
			opt(store)
		}
	}
	if !validHistoryIdentifier(store.table) {
		return nil, fmt.Errorf("relay: invalid SQL history table name %q", store.table)
	}
	if strings.TrimSpace(store.scope) == "" {
		return nil, errors.New("relay: SQL history scope is required")
	}
	if store.dialect != DialectSQLite && store.dialect != DialectPostgres {
		return nil, fmt.Errorf("relay: unknown SQL history dialect %d", store.dialect)
	}
	return store, nil
}

// EnsureSchema creates the history table when it does not exist.
func (s *SQLHistoryStore) EnsureSchema(ctx context.Context) error {
	payload := "BLOB"
	if s.dialect == DialectPostgres {
		payload = "BYTEA"
	}
	_, err := s.db.ExecContext(ctx, fmt.Sprintf(
		`CREATE TABLE IF NOT EXISTS %s (
			scope VARCHAR(255) NOT NULL,
			event_cursor BIGINT NOT NULL,
			subject TEXT NOT NULL,
			origin TEXT NOT NULL,
			payload %s NOT NULL,
			PRIMARY KEY (scope, event_cursor)
		)`, s.table, payload,
	))
	if err != nil {
		return fmt.Errorf("relay: create SQL history schema: %w", err)
	}
	return nil
}

// Append stores event and prunes records older than the retain window.
//
// Append and prune run in one transaction, so a crash cannot leave more than
// retain+1 rows behind. A retain of zero or less stores without pruning.
func (s *SQLHistoryStore) Append(ctx context.Context, event StoredEvent, retain int) error {
	if !ValidSubject(event.Subject) {
		return fmt.Errorf("relay: invalid SQL history subject %q", event.Subject)
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("relay: begin SQL history append: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	insert := s.query(fmt.Sprintf(
		`INSERT INTO %s (scope, event_cursor, subject, origin, payload) VALUES (?, ?, ?, ?, ?)`,
		s.table,
	))
	if _, err := tx.ExecContext(ctx, insert,
		s.scope, event.Cursor, event.Subject, event.Origin, event.Payload,
	); err != nil {
		return fmt.Errorf("relay: append SQL history: %w", err)
	}

	if retain > 0 && event.Cursor > uint64(retain) {
		cutoff := event.Cursor - uint64(retain)
		prune := s.query(fmt.Sprintf(
			`DELETE FROM %s WHERE scope = ? AND event_cursor <= ?`,
			s.table,
		))
		if _, err := tx.ExecContext(ctx, prune, s.scope, cutoff); err != nil {
			return fmt.Errorf("relay: prune SQL history: %w", err)
		}
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("relay: commit SQL history append: %w", err)
	}
	return nil
}

// Load returns retained events after cursor in ascending order.
func (s *SQLHistoryStore) Load(ctx context.Context, after uint64) ([]StoredEvent, error) {
	load := s.query(fmt.Sprintf(
		`SELECT event_cursor, subject, origin, payload FROM %s WHERE scope = ? AND event_cursor > ? ORDER BY event_cursor`,
		s.table,
	))
	rows, err := s.db.QueryContext(ctx, load, s.scope, after)
	if err != nil {
		return nil, fmt.Errorf("relay: load SQL history: %w", err)
	}
	defer func() { _ = rows.Close() }()

	events := make([]StoredEvent, 0, 64)
	for rows.Next() {
		var (
			cursor  int64
			record  StoredEvent
			payload []byte
		)
		if err := rows.Scan(&cursor, &record.Subject, &record.Origin, &payload); err != nil {
			return nil, fmt.Errorf("relay: scan SQL history: %w", err)
		}
		if cursor < 0 {
			return nil, fmt.Errorf("relay: SQL history has negative cursor %d", cursor)
		}
		record.Cursor = uint64(cursor)
		record.Payload = payload
		events = append(events, record)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("relay: read SQL history: %w", err)
	}
	return events, nil
}

func (s *SQLHistoryStore) query(text string) string {
	if s.dialect != DialectPostgres {
		return text
	}
	var built strings.Builder
	built.Grow(len(text) + 8)
	index := 0
	for _, char := range text {
		if char == '?' {
			index++
			fmt.Fprintf(&built, "$%d", index)
			continue
		}
		built.WriteRune(char)
	}
	return built.String()
}

func validHistoryIdentifier(name string) bool {
	if name == "" {
		return false
	}
	for index, char := range name {
		letter := char >= 'a' && char <= 'z' || char >= 'A' && char <= 'Z' || char == '_'
		digit := char >= '0' && char <= '9'
		if !letter && !(digit && index > 0) {
			return false
		}
	}
	return true
}
