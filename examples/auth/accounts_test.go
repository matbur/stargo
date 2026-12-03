package main

import (
	"context"
	"database/sql"
	"errors"
	"path/filepath"
	"reflect"
	"testing"
	"time"

	"github.com/matbur/stargo/accounts"
)

func newTestAccountSQLStore(t *testing.T, database *sql.DB, opts ...accounts.SQLStoreOption) *accounts.SQLStore {
	t.Helper()

	store, err := accounts.NewSQLStore(database, opts...)
	if err != nil {
		t.Fatalf("NewSQLStore() error = %v", err)
	}
	if err := store.EnsureSchema(context.Background()); err != nil {
		t.Fatalf("EnsureSchema() error = %v", err)
	}
	return store
}

func sampleAccountRecord() accounts.Record {
	created := time.Unix(0, time.Now().Add(-time.Minute).UnixNano()).UTC()
	return accounts.Record{
		ID:           "user-1",
		Email:        "alice@example.com",
		Name:         "Alice",
		Roles:        []string{"admin", "editor"},
		PasswordHash: "$argon2id$v=19$m=65536,t=3,p=2$c2FsdA$a2V5",
		Created:      created,
		Updated:      created,
	}
}

func TestAccountSQLStoreRoundTripAndRestart(t *testing.T) {
	t.Parallel()

	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "accounts.db")
	record := sampleAccountRecord()

	first := openTestDatabase(t, path)
	store := newTestAccountSQLStore(t, first)
	if _, err := store.Create(ctx, record); err != nil {
		t.Fatalf("Create() error = %v", err)
	}
	if err := first.Close(); err != nil {
		t.Fatalf("Close() error = %v", err)
	}

	second := openTestDatabase(t, path)
	reopened := newTestAccountSQLStore(t, second)
	loaded, ok, err := reopened.ByEmail(ctx, " ALICE@example.com ")
	if err != nil {
		t.Fatalf("ByEmail() error = %v", err)
	}
	if !ok {
		t.Fatal("ByEmail() after reopen = false")
	}
	if loaded.ID != record.ID || loaded.Email != record.Email || loaded.Name != record.Name {
		t.Errorf("loaded = %#v, want %#v", loaded, record)
	}
	if !reflect.DeepEqual(loaded.Roles, record.Roles) {
		t.Errorf("roles = %#v, want %#v", loaded.Roles, record.Roles)
	}
	if loaded.PasswordHash != record.PasswordHash {
		t.Errorf("password hash = %q", loaded.PasswordHash)
	}
	if !loaded.Created.Equal(record.Created) || !loaded.Updated.Equal(record.Updated) {
		t.Errorf("timestamps = %v, %v, want %v, %v", loaded.Created, loaded.Updated, record.Created, record.Updated)
	}
	byID, ok, err := reopened.ByID(ctx, record.ID)
	if err != nil || !ok {
		t.Fatalf("ByID() = %v, %v", ok, err)
	}
	if byID.Email != record.Email {
		t.Errorf("ByID() email = %q", byID.Email)
	}

	if err := reopened.Delete(ctx, record.ID); err != nil {
		t.Fatalf("Delete() error = %v", err)
	}
	if _, ok, err := reopened.ByID(ctx, record.ID); err != nil || ok {
		t.Fatalf("ByID() after delete = %v, %v", ok, err)
	}
}

func TestAccountSQLStoreDuplicateEmail(t *testing.T) {
	t.Parallel()

	ctx := context.Background()
	store := newTestAccountSQLStore(t, openTestDatabase(t, ":memory:"))
	if _, err := store.Create(ctx, sampleAccountRecord()); err != nil {
		t.Fatalf("Create() error = %v", err)
	}
	duplicate := sampleAccountRecord()
	duplicate.ID = "user-2"
	duplicate.Email = "ALICE@example.com"
	if _, err := store.Create(ctx, duplicate); !errors.Is(err, accounts.ErrEmailTaken) {
		t.Fatalf("duplicate Create() error = %v, want %v", err, accounts.ErrEmailTaken)
	}
}

func TestAccountSQLStoreResetSurvivesReopen(t *testing.T) {
	t.Parallel()

	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "accounts.db")

	first := openTestDatabase(t, path)
	firstStore := newTestAccountSQLStore(t, first)
	firstManager, err := accounts.New(firstStore)
	if err != nil {
		t.Fatalf("accounts.New() error = %v", err)
	}
	if _, err := firstManager.Register(ctx, accounts.Registration{
		Email:    "alice@example.com",
		Name:     "Alice",
		Password: "old-password",
	}); err != nil {
		t.Fatalf("Register() error = %v", err)
	}
	reset, err := firstManager.RequestPasswordReset(ctx, "alice@example.com")
	if err != nil {
		t.Fatalf("RequestPasswordReset() error = %v", err)
	}
	if reset.Token == "" {
		t.Fatal("RequestPasswordReset() token is empty")
	}
	if err := first.Close(); err != nil {
		t.Fatalf("Close() error = %v", err)
	}

	second := openTestDatabase(t, path)
	secondStore := newTestAccountSQLStore(t, second)
	secondManager, err := accounts.New(secondStore)
	if err != nil {
		t.Fatalf("accounts.New() error = %v", err)
	}
	if _, err := secondManager.ResetPassword(ctx, reset.Token, "new-password"); err != nil {
		t.Fatalf("ResetPassword() error = %v", err)
	}
	if _, err := secondManager.Authenticate(ctx, "alice@example.com", "old-password"); !errors.Is(err, accounts.ErrInvalidCredentials) {
		t.Fatalf("old password Authenticate() error = %v", err)
	}
	if _, err := secondManager.Authenticate(ctx, "alice@example.com", "new-password"); err != nil {
		t.Fatalf("new password Authenticate() error = %v", err)
	}
	record, ok, err := secondStore.ByEmail(ctx, "alice@example.com")
	if err != nil || !ok {
		t.Fatalf("ByEmail() = %v, %v", ok, err)
	}
	if record.ResetTokenHash != "" || !record.ResetTokenExpires.IsZero() {
		t.Errorf("reset token not cleared: %#v", record)
	}
}

func TestAccountSQLStoreCustomTable(t *testing.T) {
	t.Parallel()

	ctx := context.Background()
	database := openTestDatabase(t, ":memory:")
	store := newTestAccountSQLStore(t, database, accounts.WithSQLTable("app_accounts"))

	if _, err := store.Create(ctx, sampleAccountRecord()); err != nil {
		t.Fatalf("Create() error = %v", err)
	}
	if _, ok, err := store.ByID(ctx, "user-1"); err != nil || !ok {
		t.Fatalf("ByID() = %v, %v", ok, err)
	}

	var count int
	if err := database.QueryRow(
		"SELECT COUNT(*) FROM sqlite_master WHERE type = 'table' AND name = 'stargo_accounts'",
	).Scan(&count); err != nil {
		t.Fatalf("table query error = %v", err)
	}
	if count != 0 {
		t.Errorf("default table exists with custom table configured")
	}
}
