package accounts

import (
	"context"
	"errors"
	"testing"
	"time"
)

func sampleRecord() Record {
	now := time.Date(2026, 12, 3, 12, 0, 0, 0, time.UTC)
	return Record{
		ID:           "u1",
		Email:        "alice@example.com",
		Name:         "Alice",
		Roles:        []string{"admin"},
		PasswordHash: "hash-1",
		Created:      now,
		Updated:      now,
	}
}

func TestMemoryStoreCreateAndLoad(t *testing.T) {
	ctx := context.Background()
	store := NewMemoryStore()
	record := sampleRecord()

	created, err := store.Create(ctx, record)
	if err != nil {
		t.Fatalf("Create() error = %v", err)
	}
	if created.Email != record.Email {
		t.Errorf("created email = %q", created.Email)
	}
	duplicate := sampleRecord()
	duplicate.ID = "u2"
	if _, err := store.Create(ctx, duplicate); !errors.Is(err, ErrEmailTaken) {
		t.Fatalf("duplicate Create() error = %v, want %v", err, ErrEmailTaken)
	}

	byID, ok, err := store.ByID(ctx, record.ID)
	if err != nil || !ok {
		t.Fatalf("ByID() = %v, %v", ok, err)
	}
	if byID.Name != record.Name || byID.PasswordHash != record.PasswordHash {
		t.Errorf("ByID() = %#v", byID)
	}
	byEmail, ok, err := store.ByEmail(ctx, " ALICE@example.com ")
	if err != nil || !ok {
		t.Fatalf("ByEmail() = %v, %v", ok, err)
	}
	if byEmail.ID != record.ID {
		t.Errorf("ByEmail() id = %q", byEmail.ID)
	}
	if _, ok, err := store.ByID(ctx, "missing"); err != nil || ok {
		t.Fatalf("ByID(missing) = %v, %v", ok, err)
	}
}

func TestMemoryStoreCopiesRoles(t *testing.T) {
	ctx := context.Background()
	store := NewMemoryStore()
	record := sampleRecord()
	record.Roles = []string{"admin"}
	if _, err := store.Create(ctx, record); err != nil {
		t.Fatalf("Create() error = %v", err)
	}
	record.Roles[0] = "changed"

	loaded, ok, err := store.ByID(ctx, record.ID)
	if err != nil || !ok {
		t.Fatalf("ByID() = %v, %v", ok, err)
	}
	if loaded.Roles[0] != "admin" {
		t.Errorf("stored role = %q, want admin", loaded.Roles[0])
	}
	loaded.Roles[0] = "changed"
	again, _, err := store.ByID(ctx, record.ID)
	if err != nil {
		t.Fatalf("ByID() error = %v", err)
	}
	if again.Roles[0] != "admin" {
		t.Errorf("stored role after load mutation = %q", again.Roles[0])
	}
}

func TestMemoryStoreResetToken(t *testing.T) {
	ctx := context.Background()
	store := NewMemoryStore()
	record := sampleRecord()
	if _, err := store.Create(ctx, record); err != nil {
		t.Fatalf("Create() error = %v", err)
	}
	if err := store.SetResetToken(ctx, "missing", "hash", time.Now().Add(time.Hour)); !errors.Is(err, ErrAccountNotFound) {
		t.Fatalf("SetResetToken(missing) error = %v", err)
	}

	now := time.Now().UTC()
	if err := store.SetResetToken(ctx, record.ID, "token-hash", now.Add(time.Hour)); err != nil {
		t.Fatalf("SetResetToken() error = %v", err)
	}
	if _, ok, err := store.ConsumeResetToken(ctx, "token-hash", "new-hash", now); err != nil || !ok {
		t.Fatalf("ConsumeResetToken() = %v, %v", ok, err)
	}
	loaded, ok, err := store.ByID(ctx, record.ID)
	if err != nil || !ok {
		t.Fatalf("ByID() = %v, %v", ok, err)
	}
	if loaded.PasswordHash != "new-hash" || loaded.ResetTokenHash != "" {
		t.Errorf("loaded = %#v", loaded)
	}
	if _, ok, err := store.ConsumeResetToken(ctx, "token-hash", "other-hash", now); err != nil || ok {
		t.Fatalf("reused ConsumeResetToken() = %v, %v", ok, err)
	}
}

func TestMemoryStoreExpiredResetToken(t *testing.T) {
	ctx := context.Background()
	store := NewMemoryStore()
	record := sampleRecord()
	if _, err := store.Create(ctx, record); err != nil {
		t.Fatalf("Create() error = %v", err)
	}
	now := time.Now().UTC()
	if err := store.SetResetToken(ctx, record.ID, "token-hash", now.Add(-time.Minute)); err != nil {
		t.Fatalf("SetResetToken() error = %v", err)
	}
	if _, ok, err := store.ConsumeResetToken(ctx, "token-hash", "new-hash", now); err != nil || ok {
		t.Fatalf("expired ConsumeResetToken() = %v, %v", ok, err)
	}
	loaded, _, err := store.ByID(ctx, record.ID)
	if err != nil {
		t.Fatalf("ByID() error = %v", err)
	}
	if loaded.PasswordHash != record.PasswordHash {
		t.Errorf("password changed after expired token")
	}
}

func TestMemoryStoreDelete(t *testing.T) {
	ctx := context.Background()
	store := NewMemoryStore()
	record := sampleRecord()
	if _, err := store.Create(ctx, record); err != nil {
		t.Fatalf("Create() error = %v", err)
	}
	if err := store.Delete(ctx, record.ID); err != nil {
		t.Fatalf("Delete() error = %v", err)
	}
	if _, ok, err := store.ByID(ctx, record.ID); err != nil || ok {
		t.Fatalf("ByID() after delete = %v, %v", ok, err)
	}
	if _, ok, err := store.ByEmail(ctx, record.Email); err != nil || ok {
		t.Fatalf("ByEmail() after delete = %v, %v", ok, err)
	}
	if err := store.Delete(ctx, "missing"); err != nil {
		t.Errorf("Delete(missing) error = %v", err)
	}

	if _, err := store.Create(ctx, record); err != nil {
		t.Fatalf("Create() after delete error = %v", err)
	}
}
