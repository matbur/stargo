package accounts

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/matbur/stargo/auth"
)

var (
	// ErrEmailTaken is returned when an account already uses the email.
	ErrEmailTaken = errors.New("accounts: email already registered")
	// ErrInvalidEmail is returned when a value is not a bare mail address.
	ErrInvalidEmail = errors.New("accounts: invalid email")
	// ErrWeakPassword is returned when a password is shorter than the minimum.
	ErrWeakPassword = errors.New("accounts: password too short")
	// ErrInvalidCredentials is returned for an unknown email or a wrong
	// password.
	ErrInvalidCredentials = errors.New("accounts: invalid credentials")
	// ErrInvalidResetToken is returned when a reset token is unknown, used, or
	// expired.
	ErrInvalidResetToken = errors.New("accounts: invalid or expired reset token")
	// ErrAccountNotFound is returned by a store operation that needs an
	// existing account.
	ErrAccountNotFound = errors.New("accounts: account not found")
)

// Record is the stored state of one account.
//
// PasswordHash and the reset-token fields are credentials and must not travel
// to the client or into the session. User converts the identity part.
type Record struct {
	ID                string
	Email             string
	Name              string
	Roles             []string
	PasswordHash      string
	Created           time.Time
	Updated           time.Time
	ResetTokenHash    string
	ResetTokenExpires time.Time
}

// User returns the session identity for the record.
//
// Roles are copied, so changing the returned slice does not change the record.
func (r Record) User() auth.User {
	return auth.User{
		ID:    r.ID,
		Name:  r.Name,
		Roles: append([]string(nil), r.Roles...),
	}
}

// Store keeps account records by id and normalized email.
//
// Email values passed to a store are normalized by the manager, and every
// implementation normalizes again before writing or comparing. A store may
// serialize records. Implementations must be safe for concurrent use.
type Store interface {
	// Create stores a new record and returns it. A duplicate normalized email
	// returns ErrEmailTaken.
	Create(ctx context.Context, record Record) (Record, error)
	// ByID returns the record for id, or false when it does not exist.
	ByID(ctx context.Context, id string) (Record, bool, error)
	// ByEmail returns the record for the normalized email, or false when it
	// does not exist.
	ByEmail(ctx context.Context, email string) (Record, bool, error)
	// SetResetToken stores a reset token hash and its expiry. An unknown
	// account returns ErrAccountNotFound.
	SetResetToken(ctx context.Context, id, tokenHash string, expires time.Time) error
	// ConsumeResetToken replaces the password hash when tokenHash matches a
	// live token, clears the token, and returns the record. A missing, used, or
	// expired token reports false.
	ConsumeResetToken(ctx context.Context, tokenHash, passwordHash string, now time.Time) (Record, bool, error)
	// Delete removes the record for id. Deleting an unknown id is not an error.
	Delete(ctx context.Context, id string) error
}

// normalizeEmail returns the trimmed lowercase form used for storage and
// lookup.
func normalizeEmail(email string) string {
	return strings.ToLower(strings.TrimSpace(email))
}

func cloneRecord(record Record) Record {
	record.Roles = append([]string(nil), record.Roles...)
	return record
}
