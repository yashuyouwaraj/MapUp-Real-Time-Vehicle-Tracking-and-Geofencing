package auth

import (
	"context"
	"errors"
	"sync"
	"time"
)

type memorySessionStore struct {
	mu         sync.Mutex
	sessions   map[[32]byte]memorySessionRecord
	createErr  error
	findErr    error
	revokeErr  error
	cleanupErr error
}

type memorySessionRecord struct {
	session Session
	revoked bool
}

func newMemorySessionStore() *memorySessionStore {
	return &memorySessionStore{
		sessions: make(map[[32]byte]memorySessionRecord),
	}
}

func (store *memorySessionStore) Create(_ context.Context, session Session) error {
	store.mu.Lock()
	defer store.mu.Unlock()
	if store.createErr != nil {
		return store.createErr
	}
	if _, exists := store.sessions[session.Fingerprint]; exists {
		return errors.New("duplicate session")
	}
	store.sessions[session.Fingerprint] = memorySessionRecord{session: session}
	return nil
}

func (store *memorySessionStore) FindActive(
	_ context.Context,
	fingerprint [32]byte,
	now time.Time,
) (Session, bool, error) {
	store.mu.Lock()
	defer store.mu.Unlock()
	if store.findErr != nil {
		return Session{}, false, store.findErr
	}
	record, exists := store.sessions[fingerprint]
	if !exists || record.revoked || now.Before(record.session.CreatedAt) ||
		!now.Before(record.session.ExpiresAt) {
		return Session{}, false, nil
	}
	return record.session, true, nil
}

func (store *memorySessionStore) Revoke(_ context.Context, fingerprint [32]byte) error {
	store.mu.Lock()
	defer store.mu.Unlock()
	if store.revokeErr != nil {
		return store.revokeErr
	}
	if record, exists := store.sessions[fingerprint]; exists {
		record.revoked = true
		store.sessions[fingerprint] = record
	}
	return nil
}

func (store *memorySessionStore) CleanupExpired(context.Context) error {
	store.mu.Lock()
	defer store.mu.Unlock()
	if store.cleanupErr != nil {
		return store.cleanupErr
	}
	now := time.Now()
	for fingerprint, record := range store.sessions {
		if !now.Before(record.session.ExpiresAt) {
			delete(store.sessions, fingerprint)
		}
	}
	return nil
}
