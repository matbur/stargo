package accounts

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
const DefaultSQLTable = "stargo_accounts"

// SQLDialect selects the placeholder style of a SQL driver.
type SQLDialect int

const (
	// DialectSQLite uses `?` placeholders. It is the default.
	DialectSQLite SQLDialect = iota
	// DialectPostgres uses `$1`, `$2`, and so on.
	DialectPostgres
)

// SQLStore keeps account records in a SQL table.
//
// Roles are stored as JSON and timestamps as Unix nanoseconds. The default table
// is DefaultSQLTable. Call EnsureSchema once before the first request.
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
		return nil, errors.New("accounts: SQL store database is nil")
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
		return nil, fmt.Errorf("accounts: invalid SQL table name %q", store.table)
	}
	return store, nil
}

// EnsureSchema creates the account table and its reset-token index when they do
// not exist.
func (s *SQLStore) EnsureSchema(ctx context.Context) error {
	_, err := s.db.ExecContext(ctx, fmt.Sprintf(
		`CREATE TABLE IF NOT EXISTS %s (
			id VARCHAR(255) PRIMARY KEY,
			email VARCHAR(320) NOT NULL UNIQUE,
			name VARCHAR(255) NOT NULL,
			roles TEXT NOT NULL,
			password_hash TEXT NOT NULL,
			created BIGINT NOT NULL,
			updated BIGINT NOT NULL,
			reset_token_hash VARCHAR(64) NOT NULL DEFAULT '',
			reset_token_expires BIGINT NOT NULL DEFAULT 0
		)`, s.table,
	))
	if err != nil {
		return fmt.Errorf("accounts: create SQL schema: %w", err)
	}
	_, err = s.db.ExecContext(ctx, fmt.Sprintf(
		`CREATE INDEX IF NOT EXISTS %s_reset_token ON %s (reset_token_hash)`,
		s.table, s.table,
	))
	if err != nil {
		return fmt.Errorf("accounts: create SQL reset index: %w", err)
	}
	return nil
}

// Create stores a new record.
func (s *SQLStore) Create(ctx context.Context, record Record) (Record, error) {
	record = cloneRecord(record)
	record.Email = normalizeEmail(record.Email)
	roles, err := json.Marshal(record.Roles)
	if err != nil {
		return Record{}, fmt.Errorf("accounts: encode roles: %w", err)
	}

	insert := s.query(fmt.Sprintf(
		`INSERT INTO %s (
			id, email, name, roles, password_hash, created, updated,
			reset_token_hash, reset_token_expires
		) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		s.table,
	))
	_, err = s.db.ExecContext(ctx, insert,
		record.ID,
		record.Email,
		record.Name,
		string(roles),
		record.PasswordHash,
		encodeSQLTime(record.Created),
		encodeSQLTime(record.Updated),
		record.ResetTokenHash,
		encodeSQLTime(record.ResetTokenExpires),
	)
	if err != nil {
		// Drivers report a duplicate key differently. A follow-up lookup is
		// portable and also distinguishes an email conflict from another
		// failure.
		if _, ok, lookupErr := s.ByEmail(ctx, record.Email); lookupErr == nil && ok {
			return Record{}, ErrEmailTaken
		}
		return Record{}, fmt.Errorf("accounts: insert SQL record: %w", err)
	}
	return record, nil
}

// ByID returns the record for id.
func (s *SQLStore) ByID(ctx context.Context, id string) (Record, bool, error) {
	row := s.db.QueryRowContext(ctx, s.query(fmt.Sprintf(
		`SELECT %s FROM %s WHERE id = ?`, sqlColumns, s.table,
	)), id)
	return scanRecord(row)
}

// ByEmail returns the record for email.
func (s *SQLStore) ByEmail(ctx context.Context, email string) (Record, bool, error) {
	row := s.db.QueryRowContext(ctx, s.query(fmt.Sprintf(
		`SELECT %s FROM %s WHERE email = ?`, sqlColumns, s.table,
	)), normalizeEmail(email))
	return scanRecord(row)
}

// SetResetToken stores a reset token hash and its expiry.
func (s *SQLStore) SetResetToken(ctx context.Context, id, tokenHash string, expires time.Time) error {
	result, err := s.db.ExecContext(ctx, s.query(fmt.Sprintf(
		`UPDATE %s SET reset_token_hash = ?, reset_token_expires = ? WHERE id = ?`,
		s.table,
	)), tokenHash, encodeSQLTime(expires), id)
	if err != nil {
		return fmt.Errorf("accounts: set SQL reset token: %w", err)
	}
	changed, err := result.RowsAffected()
	if err != nil {
		return fmt.Errorf("accounts: set SQL reset token: %w", err)
	}
	if changed == 0 {
		return ErrAccountNotFound
	}
	return nil
}

// ConsumeResetToken replaces the password hash when the token is live.
func (s *SQLStore) ConsumeResetToken(ctx context.Context, tokenHash, passwordHash string, now time.Time) (Record, bool, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return Record{}, false, fmt.Errorf("accounts: begin reset transaction: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	row := tx.QueryRowContext(ctx, s.query(fmt.Sprintf(
		`SELECT %s FROM %s
		 WHERE reset_token_hash = ? AND reset_token_expires > ?`,
		sqlColumns, s.table,
	)), tokenHash, encodeSQLTime(now))
	record, ok, err := scanRecord(row)
	if err != nil {
		return Record{}, false, err
	}
	if !ok {
		return Record{}, false, nil
	}

	result, err := tx.ExecContext(ctx, s.query(fmt.Sprintf(
		`UPDATE %s
		 SET password_hash = ?, updated = ?, reset_token_hash = '', reset_token_expires = 0
		 WHERE id = ? AND reset_token_hash = ? AND reset_token_expires > ?`,
		s.table,
	)), passwordHash, encodeSQLTime(now), record.ID, tokenHash, encodeSQLTime(now))
	if err != nil {
		return Record{}, false, fmt.Errorf("accounts: consume SQL reset token: %w", err)
	}
	changed, err := result.RowsAffected()
	if err != nil {
		return Record{}, false, fmt.Errorf("accounts: consume SQL reset token: %w", err)
	}
	if changed == 0 {
		return Record{}, false, nil
	}
	if err := tx.Commit(); err != nil {
		return Record{}, false, fmt.Errorf("accounts: commit reset transaction: %w", err)
	}

	record.PasswordHash = passwordHash
	record.Updated = now
	record.ResetTokenHash = ""
	record.ResetTokenExpires = time.Time{}
	return cloneRecord(record), true, nil
}

// Delete removes the record for id.
func (s *SQLStore) Delete(ctx context.Context, id string) error {
	if _, err := s.db.ExecContext(ctx, s.query(fmt.Sprintf(
		`DELETE FROM %s WHERE id = ?`, s.table,
	)), id); err != nil {
		return fmt.Errorf("accounts: delete SQL record: %w", err)
	}
	return nil
}

const sqlColumns = `id, email, name, roles, password_hash, created, updated,
	reset_token_hash, reset_token_expires`

type rowScanner interface {
	Scan(dest ...any) error
}

func scanRecord(row rowScanner) (Record, bool, error) {
	var (
		record                                  Record
		roles                                   string
		created, updated, resetTokenExpiresNano int64
	)
	err := row.Scan(
		&record.ID,
		&record.Email,
		&record.Name,
		&roles,
		&record.PasswordHash,
		&created,
		&updated,
		&record.ResetTokenHash,
		&resetTokenExpiresNano,
	)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return Record{}, false, nil
		}
		return Record{}, false, fmt.Errorf("accounts: scan SQL record: %w", err)
	}
	if roles != "" {
		if err := json.Unmarshal([]byte(roles), &record.Roles); err != nil {
			return Record{}, false, fmt.Errorf("accounts: decode roles: %w", err)
		}
	}
	record.Created = decodeSQLTime(created)
	record.Updated = decodeSQLTime(updated)
	record.ResetTokenExpires = decodeSQLTime(resetTokenExpiresNano)
	return record, true, nil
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
