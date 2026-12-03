package accounts

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/matbur/stargo/auth"
)

func newTestManager(t *testing.T, opts ...Option) *Manager {
	t.Helper()

	manager, err := New(NewMemoryStore(), opts...)
	if err != nil {
		t.Fatalf("New() error = %v", err)
	}
	return manager
}

func registerTestUser(t *testing.T, manager *Manager, email, password string) auth.User {
	t.Helper()

	user, err := manager.Register(context.Background(), Registration{
		Email:    email,
		Name:     "Alice",
		Password: password,
	})
	if err != nil {
		t.Fatalf("Register() error = %v", err)
	}
	return user
}

func TestRegisterAndAuthenticate(t *testing.T) {
	manager := newTestManager(t)
	user := registerTestUser(t, manager, "  Alice@Example.COM ", "correct horse")

	if user.ID == "" {
		t.Fatal("Register() user id is empty")
	}
	if user.Name != "Alice" {
		t.Errorf("Register() name = %q", user.Name)
	}

	authenticated, err := manager.Authenticate(context.Background(), "alice@example.com", "correct horse")
	if err != nil {
		t.Fatalf("Authenticate() error = %v", err)
	}
	if authenticated.ID != user.ID {
		t.Errorf("Authenticate() id = %q, want %q", authenticated.ID, user.ID)
	}

	record, ok, err := manager.store.ByEmail(context.Background(), "alice@example.com")
	if err != nil || !ok {
		t.Fatalf("ByEmail() = %v, %v", ok, err)
	}
	if record.PasswordHash == "correct horse" {
		t.Fatal("password stored in plain text")
	}
	matches, err := auth.VerifyPassword("correct horse", record.PasswordHash)
	if err != nil || !matches {
		t.Errorf("stored hash does not verify: %v, %v", matches, err)
	}
}

func TestRegisterValidation(t *testing.T) {
	manager := newTestManager(t)

	cases := []struct {
		name         string
		registration Registration
		want         error
	}{
		{
			name:         "invalid email",
			registration: Registration{Email: "Alice <alice@example.com>", Password: "long-enough"},
			want:         ErrInvalidEmail,
		},
		{
			name:         "empty email",
			registration: Registration{Email: " ", Password: "long-enough"},
			want:         ErrInvalidEmail,
		},
		{
			name:         "weak password",
			registration: Registration{Email: "alice@example.com", Password: "short"},
			want:         ErrWeakPassword,
		},
	}
	for _, test := range cases {
		t.Run(test.name, func(t *testing.T) {
			if _, err := manager.Register(context.Background(), test.registration); !errors.Is(err, test.want) {
				t.Fatalf("Register() error = %v, want %v", err, test.want)
			}
		})
	}

	registerTestUser(t, manager, "alice@example.com", "long-enough")
	if _, err := manager.Register(context.Background(), Registration{
		Email:    "ALICE@example.com",
		Password: "long-enough",
	}); !errors.Is(err, ErrEmailTaken) {
		t.Fatalf("duplicate Register() error = %v, want %v", err, ErrEmailTaken)
	}
}

func TestRegisterDefaultsNameAndUsesMinimum(t *testing.T) {
	manager := newTestManager(t, WithMinPasswordLength(12))

	user, err := manager.Register(context.Background(), Registration{
		Email:    "alice@example.com",
		Password: "twelve-bytes",
	})
	if err != nil {
		t.Fatalf("Register() error = %v", err)
	}
	if user.Name != "alice@example.com" {
		t.Errorf("name = %q, want email", user.Name)
	}
	if _, err := manager.Register(context.Background(), Registration{
		Email:    "bob@example.com",
		Password: "eleven-byte",
	}); !errors.Is(err, ErrWeakPassword) {
		t.Fatalf("short Register() error = %v, want %v", err, ErrWeakPassword)
	}
}

func TestNewRejectsInvalidOptions(t *testing.T) {
	if _, err := New(nil); err == nil {
		t.Fatal("New(nil) error = nil")
	}
	if _, err := New(NewMemoryStore(), WithMinPasswordLength(0)); err == nil {
		t.Fatal("New(min 0) error = nil")
	}
	if _, err := New(NewMemoryStore(), WithResetTokenTTL(0)); err == nil {
		t.Fatal("New(ttl 0) error = nil")
	}
}

func TestAuthenticateFailures(t *testing.T) {
	manager := newTestManager(t)
	registerTestUser(t, manager, "alice@example.com", "long-enough")

	for _, test := range []struct {
		name     string
		email    string
		password string
	}{
		{name: "wrong password", email: "alice@example.com", password: "wrong"},
		{name: "unknown email", email: "bob@example.com", password: "long-enough"},
		{name: "invalid email", email: "not-an-email", password: "long-enough"},
	} {
		t.Run(test.name, func(t *testing.T) {
			if _, err := manager.Authenticate(context.Background(), test.email, test.password); !errors.Is(err, ErrInvalidCredentials) {
				t.Fatalf("Authenticate() error = %v, want %v", err, ErrInvalidCredentials)
			}
		})
	}
}

func TestAuthenticateRejectsCorruptHash(t *testing.T) {
	ctx := context.Background()
	store := NewMemoryStore()
	manager, err := New(store)
	if err != nil {
		t.Fatalf("New() error = %v", err)
	}
	if _, err := store.Create(ctx, Record{
		ID:           "u1",
		Email:        "alice@example.com",
		Name:         "Alice",
		PasswordHash: "broken",
	}); err != nil {
		t.Fatalf("Create() error = %v", err)
	}
	if _, err := manager.Authenticate(ctx, "alice@example.com", "long-enough"); !errors.Is(err, auth.ErrInvalidHash) {
		t.Fatalf("Authenticate() error = %v, want %v", err, auth.ErrInvalidHash)
	}
}

func TestPasswordReset(t *testing.T) {
	ctx := context.Background()
	manager := newTestManager(t)
	registerTestUser(t, manager, "alice@example.com", "old-password")

	reset, err := manager.RequestPasswordReset(ctx, " ALICE@example.com ")
	if err != nil {
		t.Fatalf("RequestPasswordReset() error = %v", err)
	}
	if reset.Token == "" || reset.Expires.IsZero() {
		t.Fatalf("RequestPasswordReset() = %#v", reset)
	}

	record, ok, err := manager.store.ByEmail(ctx, "alice@example.com")
	if err != nil || !ok {
		t.Fatalf("ByEmail() = %v, %v", ok, err)
	}
	if record.ResetTokenHash == reset.Token {
		t.Fatal("reset token stored in plain text")
	}

	if _, err := manager.ResetPassword(ctx, reset.Token, "new-password"); err != nil {
		t.Fatalf("ResetPassword() error = %v", err)
	}
	if _, err := manager.Authenticate(ctx, "alice@example.com", "old-password"); !errors.Is(err, ErrInvalidCredentials) {
		t.Fatalf("old password Authenticate() error = %v", err)
	}
	if _, err := manager.Authenticate(ctx, "alice@example.com", "new-password"); err != nil {
		t.Fatalf("new password Authenticate() error = %v", err)
	}
	if _, err := manager.ResetPassword(ctx, reset.Token, "another-password"); !errors.Is(err, ErrInvalidResetToken) {
		t.Fatalf("reused ResetPassword() error = %v", err)
	}
}

func TestPasswordResetUnknownEmail(t *testing.T) {
	manager := newTestManager(t)

	for _, email := range []string{"missing@example.com", "not-an-email", ""} {
		reset, err := manager.RequestPasswordReset(context.Background(), email)
		if err != nil {
			t.Fatalf("RequestPasswordReset(%q) error = %v", email, err)
		}
		if reset.Token != "" {
			t.Errorf("RequestPasswordReset(%q) token = %q, want empty", email, reset.Token)
		}
	}
}

func TestPasswordResetExpiry(t *testing.T) {
	ctx := context.Background()
	now := time.Date(2026, 12, 3, 12, 0, 0, 0, time.UTC)
	manager := newTestManager(t)
	manager.now = func() time.Time { return now }
	registerTestUser(t, manager, "alice@example.com", "old-password")

	reset, err := manager.RequestPasswordReset(ctx, "alice@example.com")
	if err != nil {
		t.Fatalf("RequestPasswordReset() error = %v", err)
	}
	now = now.Add(defaultResetTokenTTL + time.Second)

	if _, err := manager.ResetPassword(ctx, reset.Token, "new-password"); !errors.Is(err, ErrInvalidResetToken) {
		t.Fatalf("expired ResetPassword() error = %v, want %v", err, ErrInvalidResetToken)
	}
	if _, err := manager.Authenticate(ctx, "alice@example.com", "old-password"); err != nil {
		t.Fatalf("old password Authenticate() error = %v", err)
	}
}

func TestPasswordResetRejectsWeakPassword(t *testing.T) {
	ctx := context.Background()
	manager := newTestManager(t)
	registerTestUser(t, manager, "alice@example.com", "old-password")

	reset, err := manager.RequestPasswordReset(ctx, "alice@example.com")
	if err != nil {
		t.Fatalf("RequestPasswordReset() error = %v", err)
	}
	if _, err := manager.ResetPassword(ctx, reset.Token, "short"); !errors.Is(err, ErrWeakPassword) {
		t.Fatalf("ResetPassword() error = %v, want %v", err, ErrWeakPassword)
	}
	if _, err := manager.Authenticate(ctx, "alice@example.com", "old-password"); err != nil {
		t.Fatalf("old password Authenticate() error = %v", err)
	}
	if _, err := manager.ResetPassword(ctx, "", "long-enough"); !errors.Is(err, ErrInvalidResetToken) {
		t.Fatalf("empty ResetPassword() error = %v, want %v", err, ErrInvalidResetToken)
	}
}
