package accounts

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"net/mail"
	"strings"
	"time"

	"github.com/matbur/stargo/auth"
)

const (
	defaultMinPasswordLength = 8
	defaultResetTokenTTL     = time.Hour
	dummyPasswordHash        = "$argon2id$v=19$m=65536,t=3,p=2$/+FLN3zOpdt00hMEtazlCQ$ywWdaIbthZXEMTPD2Dx4ynE/FzreuAxOskbrVSGBOqQ"
)

// Registration is the input for Manager.Register.
type Registration struct {
	Email    string
	Name     string
	Password string
	Roles    []string
}

// ResetToken is a plaintext password-reset token and its expiry.
//
// The token is returned only when a reset is requested for an existing account.
// An empty Token means no token was issued.
type ResetToken struct {
	Token   string
	Expires time.Time
}

// Manager provides registration, authentication, and password reset over a
// Store.
type Manager struct {
	store             Store
	minPasswordLength int
	resetTokenTTL     time.Duration
	now               func() time.Time
}

// Option configures a Manager.
type Option func(*Manager)

// WithMinPasswordLength sets the minimum password length in bytes. The default
// is eight. A non-positive value is rejected by New.
func WithMinPasswordLength(length int) Option {
	return func(m *Manager) { m.minPasswordLength = length }
}

// WithResetTokenTTL sets how long a password-reset token stays valid. The
// default is one hour. A non-positive value is rejected by New.
func WithResetTokenTTL(ttl time.Duration) Option {
	return func(m *Manager) { m.resetTokenTTL = ttl }
}

// New returns a manager backed by store.
func New(store Store, opts ...Option) (*Manager, error) {
	if store == nil {
		return nil, errors.New("accounts: store is nil")
	}
	manager := &Manager{
		store:             store,
		minPasswordLength: defaultMinPasswordLength,
		resetTokenTTL:     defaultResetTokenTTL,
		now:               time.Now,
	}
	for _, opt := range opts {
		if opt != nil {
			opt(manager)
		}
	}
	if manager.minPasswordLength <= 0 {
		return nil, errors.New("accounts: minimum password length must be positive")
	}
	if manager.resetTokenTTL <= 0 {
		return nil, errors.New("accounts: reset token lifetime must be positive")
	}
	return manager, nil
}

// Register creates an account and returns its session identity.
//
// The email is trimmed and lowercased. An empty name defaults to the email.
// Invalid email, weak password, and duplicate email return the matching
// sentinel error.
func (m *Manager) Register(ctx context.Context, registration Registration) (auth.User, error) {
	email, err := normalizeAndValidateEmail(registration.Email)
	if err != nil {
		return auth.User{}, err
	}
	if len(registration.Password) < m.minPasswordLength {
		return auth.User{}, ErrWeakPassword
	}
	if _, exists, err := m.store.ByEmail(ctx, email); err != nil {
		return auth.User{}, err
	} else if exists {
		return auth.User{}, ErrEmailTaken
	}

	name := strings.TrimSpace(registration.Name)
	if name == "" {
		name = email
	}
	id, err := randomString(16)
	if err != nil {
		return auth.User{}, err
	}
	passwordHash, err := auth.HashPassword(registration.Password)
	if err != nil {
		return auth.User{}, err
	}
	now := m.now().UTC()
	record, err := m.store.Create(ctx, Record{
		ID:           id,
		Email:        email,
		Name:         name,
		Roles:        append([]string(nil), registration.Roles...),
		PasswordHash: passwordHash,
		Created:      now,
		Updated:      now,
	})
	if err != nil {
		return auth.User{}, err
	}
	return record.User(), nil
}

// Authenticate verifies an email and password and returns the session identity.
//
// An unknown email and a wrong password both return ErrInvalidCredentials. A
// malformed stored hash returns the hashing error.
func (m *Manager) Authenticate(ctx context.Context, email, password string) (auth.User, error) {
	email, err := normalizeAndValidateEmail(email)
	if err != nil {
		return auth.User{}, ErrInvalidCredentials
	}
	record, ok, err := m.store.ByEmail(ctx, email)
	if err != nil {
		return auth.User{}, err
	}
	if !ok {
		// Verify a fixed hash so an unknown email takes the same expensive path
		// as a wrong password.
		_, _ = auth.VerifyPassword(password, dummyPasswordHash)
		return auth.User{}, ErrInvalidCredentials
	}
	matches, err := auth.VerifyPassword(password, record.PasswordHash)
	if err != nil {
		return auth.User{}, err
	}
	if !matches {
		return auth.User{}, ErrInvalidCredentials
	}
	return record.User(), nil
}

// RequestPasswordReset issues a reset token for a registered email.
//
// An unknown or invalid email returns an empty token and no error, so the
// result does not reveal whether an account exists. Only a hash of the token is
// stored.
func (m *Manager) RequestPasswordReset(ctx context.Context, email string) (ResetToken, error) {
	email, err := normalizeAndValidateEmail(email)
	if err != nil {
		return ResetToken{}, nil
	}
	record, ok, err := m.store.ByEmail(ctx, email)
	if err != nil {
		return ResetToken{}, err
	}
	if !ok {
		return ResetToken{}, nil
	}
	token, err := randomString(32)
	if err != nil {
		return ResetToken{}, err
	}
	expires := m.now().UTC().Add(m.resetTokenTTL)
	if err := m.store.SetResetToken(ctx, record.ID, hashToken(token), expires); err != nil {
		return ResetToken{}, err
	}
	return ResetToken{Token: token, Expires: expires}, nil
}

// ResetPassword replaces the password for a live reset token and returns the
// account identity.
//
// A missing, used, or expired token returns ErrInvalidResetToken. A password
// shorter than the minimum returns ErrWeakPassword and changes nothing.
func (m *Manager) ResetPassword(ctx context.Context, token, password string) (auth.User, error) {
	if strings.TrimSpace(token) == "" {
		return auth.User{}, ErrInvalidResetToken
	}
	if len(password) < m.minPasswordLength {
		return auth.User{}, ErrWeakPassword
	}
	passwordHash, err := auth.HashPassword(password)
	if err != nil {
		return auth.User{}, err
	}
	record, ok, err := m.store.ConsumeResetToken(ctx, hashToken(token), passwordHash, m.now().UTC())
	if err != nil {
		return auth.User{}, err
	}
	if !ok {
		return auth.User{}, ErrInvalidResetToken
	}
	return record.User(), nil
}

func normalizeAndValidateEmail(value string) (string, error) {
	email := normalizeEmail(value)
	if email == "" {
		return "", ErrInvalidEmail
	}
	address, err := mail.ParseAddress(email)
	if err != nil || address.Name != "" || address.Address != email {
		return "", ErrInvalidEmail
	}
	return email, nil
}

func randomString(size int) (string, error) {
	value := make([]byte, size)
	if _, err := rand.Read(value); err != nil {
		return "", fmt.Errorf("accounts: generate random value: %w", err)
	}
	return base64.RawURLEncoding.EncodeToString(value), nil
}

func hashToken(token string) string {
	sum := sha256.Sum256([]byte(token))
	return hex.EncodeToString(sum[:])
}
