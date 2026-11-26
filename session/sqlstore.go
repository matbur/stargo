package session

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"
)

// DefaultSQLTable is the table SQLStore uses when no table name is configured.
const DefaultSQLTable = "stargo_sessions"

// SQLDialect selects the placeholder style of a SQL driver.
//
// The store uses the same statements for every dialect; only the placeholder
// changes.
type SQLDialect int

const (
	// DialectSQLite uses `?` placeholders. It is the default.
	DialectSQLite SQLDialect = iota
	// DialectPostgres uses `$1`, `$2`, and so on.
	DialectPostgres
)

// SQLStore keeps session records in a SQL table.
//
// Values are stored as JSON, so they must be JSON-friendly. A loaded record
// therefore holds decoded JSON values rather than the original Go types; a
// caller that needs a struct decodes it itself, as the auth package does with
// its stored user string.
//
// The default table is DefaultSQLTable. Call EnsureSchema once before the
// first request. Expired records are removed on Load and by Sweep.
type SQLStore struct {
	db      *sql.DB
	table   string
	dialect SQLDialect
}

// SQLStoreOption configures a SQLStore.
type SQLStoreOption func(*SQLStore)

// WithSQLTable sets the table name. The name must be a plain SQL identifier:
// letters, digits, and underscores, not starting with a digit. The default is
// DefaultSQLTable.
func WithSQLTable(name string) SQLStoreOption {
	return func(s *SQLStore) { s.table = name }
}

// WithSQLDialect sets the placeholder style. The default is DialectSQLite.
func WithSQLDialect(dialect SQLDialect) SQLStoreOption {
	return func(s *SQLStore) { s.dialect = dialect }
}

// NewSQLStore returns a store backed by db.
//
// The database is not opened or migrated here. Call EnsureSchema before the
// first request.
func NewSQLStore(db *sql.DB, opts ...SQLStoreOption) (*SQLStore, error) {
	if db == nil {
		return nil, errors.New("session: SQL store database is nil")
	}
	store := &SQLStore{
		db:      db,
		table:   DefaultSQLTable,
		dialect: DialectSQLite,
	}
	for _, opt := range opts {
		if opt != nil {
			opt(store)
		}
	}
	if !validSQLIdentifier(store.table) {
		return nil, fmt.Errorf("session: invalid SQL table name %q", store.table)
	}
	return store, nil
}

// EnsureSchema creates the session table when it does not exist.
//
// The statement is idempotent, so calling it on every startup is safe.
func (s *SQLStore) EnsureSchema(ctx context.Context) error {
	_, err := s.db.ExecContext(ctx, fmt.Sprintf(
		`CREATE TABLE IF NOT EXISTS %s (
			id VARCHAR(255) PRIMARY KEY,
			data TEXT NOT NULL,
			created BIGINT NOT NULL,
			expires BIGINT NOT NULL
		)`, s.table,
	))
	if err != nil {
		return fmt.Errorf("session: create SQL schema: %w", err)
	}
	return nil
}

// Load returns the record for id, or false when it is unknown or expired.
func (s *SQLStore) Load(ctx context.Context, id string) (Record, bool, error) {
	row := s.db.QueryRowContext(ctx, s.query(fmt.Sprintf(
		`SELECT data, created, expires FROM %s WHERE id = ?`, s.table,
	)), id)

	var (
		data             string
		created, expires int64
	)
	if err := row.Scan(&data, &created, &expires); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return Record{}, false, nil
		}
		return Record{}, false, fmt.Errorf("session: load SQL record: %w", err)
	}

	expiry := decodeSQLTime(expires)
	if !expiry.After(time.Now()) {
		// The row is already invalid. A failed cleanup must not turn a missing
		// session into a server error.
		_ = s.Delete(ctx, id)
		return Record{}, false, nil
	}

	var values map[string]any
	if data != "" {
		if err := json.Unmarshal([]byte(data), &values); err != nil {
			return Record{}, false, fmt.Errorf("session: decode SQL record: %w", err)
		}
	}
	return Record{
		Values:  values,
		Created: decodeSQLTime(created),
		Expires: expiry,
	}, true, nil
}

// Save writes a record, replacing any previous record for the id.
func (s *SQLStore) Save(ctx context.Context, id string, record Record) error {
	data, err := json.Marshal(record.Values)
	if err != nil {
		return fmt.Errorf("session: encode SQL record: %w", err)
	}
	created := encodeSQLTime(record.Created)
	expires := encodeSQLTime(record.Expires)

	update := s.query(fmt.Sprintf(
		`UPDATE %s SET data = ?, created = ?, expires = ? WHERE id = ?`,
		s.table,
	))
	result, err := s.db.ExecContext(ctx, update, string(data), created, expires, id)
	if err != nil {
		return fmt.Errorf("session: update SQL record: %w", err)
	}
	changed, err := result.RowsAffected()
	if err != nil {
		return fmt.Errorf("session: update SQL record: %w", err)
	}
	if changed > 0 {
		return nil
	}

	insert := s.query(fmt.Sprintf(
		`INSERT INTO %s (id, data, created, expires) VALUES (?, ?, ?, ?)`,
		s.table,
	))
	if _, err := s.db.ExecContext(ctx, insert, id, string(data), created, expires); err != nil {
		// A concurrent writer may have inserted the row between the update
		// and the insert. Retry the update once before reporting the failure.
		result, retryErr := s.db.ExecContext(ctx, update, string(data), created, expires, id)
		if retryErr == nil {
			changed, retryErr = result.RowsAffected()
		}
		if retryErr != nil || changed == 0 {
			return fmt.Errorf("session: save SQL record: %w", err)
		}
		return nil
	}
	return nil
}

// Delete removes the record for id. Deleting an unknown id is not an error.
func (s *SQLStore) Delete(ctx context.Context, id string) error {
	if _, err := s.db.ExecContext(ctx, s.query(fmt.Sprintf(
		`DELETE FROM %s WHERE id = ?`, s.table,
	)), id); err != nil {
		return fmt.Errorf("session: delete SQL record: %w", err)
	}
	return nil
}

// Sweep removes expired records and returns how many it removed.
func (s *SQLStore) Sweep(ctx context.Context) (int64, error) {
	result, err := s.db.ExecContext(ctx, s.query(fmt.Sprintf(
		`DELETE FROM %s WHERE expires <= ?`, s.table,
	)), time.Now().UnixNano())
	if err != nil {
		return 0, fmt.Errorf("session: sweep SQL records: %w", err)
	}
	removed, err := result.RowsAffected()
	if err != nil {
		return 0, fmt.Errorf("session: sweep SQL records: %w", err)
	}
	return removed, nil
}

func (s *SQLStore) query(text string) string {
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

func validSQLIdentifier(name string) bool {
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

func encodeSQLTime(value time.Time) int64 {
	if value.IsZero() {
		return 0
	}
	return value.UnixNano()
}

func decodeSQLTime(value int64) time.Time {
	if value == 0 {
		return time.Time{}
	}
	return time.Unix(0, value)
}
