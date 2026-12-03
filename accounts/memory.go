package accounts

import (
	"context"
	"fmt"
	"sync"
	"time"
)

// MemoryStore keeps account records in memory.
//
// Emails are unique after normalization. The store starts no background
// goroutine; an expired reset token is ignored when it is consumed and stays
// on the record until it is replaced or the account is deleted.
type MemoryStore struct {
	mu      sync.RWMutex
	records map[string]Record
	emails  map[string]string
}

// NewMemoryStore returns an empty in-memory store.
func NewMemoryStore() *MemoryStore {
	return &MemoryStore{
		records: make(map[string]Record),
		emails:  make(map[string]string),
	}
}

// Create stores a new record.
func (s *MemoryStore) Create(ctx context.Context, record Record) (Record, error) {
	if err := ctx.Err(); err != nil {
		return Record{}, err
	}
	record = cloneRecord(record)
	record.Email = normalizeEmail(record.Email)

	s.mu.Lock()
	defer s.mu.Unlock()
	if _, exists := s.records[record.ID]; exists {
		return Record{}, fmt.Errorf("accounts: account id %q already exists", record.ID)
	}
	if _, exists := s.emails[record.Email]; exists {
		return Record{}, ErrEmailTaken
	}
	s.records[record.ID] = record
	s.emails[record.Email] = record.ID
	return cloneRecord(record), nil
}

// ByID returns the record for id.
func (s *MemoryStore) ByID(ctx context.Context, id string) (Record, bool, error) {
	if err := ctx.Err(); err != nil {
		return Record{}, false, err
	}
	s.mu.RLock()
	defer s.mu.RUnlock()
	record, ok := s.records[id]
	if !ok {
		return Record{}, false, nil
	}
	return cloneRecord(record), true, nil
}

// ByEmail returns the record for email.
func (s *MemoryStore) ByEmail(ctx context.Context, email string) (Record, bool, error) {
	if err := ctx.Err(); err != nil {
		return Record{}, false, err
	}
	s.mu.RLock()
	defer s.mu.RUnlock()
	id, ok := s.emails[normalizeEmail(email)]
	if !ok {
		return Record{}, false, nil
	}
	return cloneRecord(s.records[id]), true, nil
}

// SetResetToken stores a reset token hash and its expiry.
func (s *MemoryStore) SetResetToken(ctx context.Context, id, tokenHash string, expires time.Time) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	record, ok := s.records[id]
	if !ok {
		return ErrAccountNotFound
	}
	record.ResetTokenHash = tokenHash
	record.ResetTokenExpires = expires
	s.records[id] = record
	return nil
}

// ConsumeResetToken replaces the password hash when the token is live.
func (s *MemoryStore) ConsumeResetToken(ctx context.Context, tokenHash, passwordHash string, now time.Time) (Record, bool, error) {
	if err := ctx.Err(); err != nil {
		return Record{}, false, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	for id, record := range s.records {
		if record.ResetTokenHash == "" || record.ResetTokenHash != tokenHash {
			continue
		}
		if !record.ResetTokenExpires.After(now) {
			return Record{}, false, nil
		}
		record.PasswordHash = passwordHash
		record.ResetTokenHash = ""
		record.ResetTokenExpires = time.Time{}
		record.Updated = now
		s.records[id] = record
		return cloneRecord(record), true, nil
	}
	return Record{}, false, nil
}

// Delete removes the record for id.
func (s *MemoryStore) Delete(ctx context.Context, id string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	record, ok := s.records[id]
	if !ok {
		return nil
	}
	delete(s.records, id)
	if s.emails[record.Email] == id {
		delete(s.emails, record.Email)
	}
	return nil
}
