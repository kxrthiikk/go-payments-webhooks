// Package store persists payments and idempotency keys.
//
// The Store interface is the seam: today an in-memory map, tomorrow
// Postgres. Handlers depend on the interface, not the implementation —
// the Go equivalent of coding against a Yii2 component interface so you
// can swap the underlying class in config.
package store

import (
	"errors"
	"sync"

	"github.com/kxrthiikk/go-payments-webhooks/internal/payment"
)

// ErrNotFound is returned when a payment ID does not exist.
var ErrNotFound = errors.New("payment not found")

// Store is the persistence contract.
type Store interface {
	// Save inserts or replaces a payment.
	Save(p *payment.Payment) error
	// Get returns a copy of the payment, or ErrNotFound.
	Get(id string) (*payment.Payment, error)
	// ClaimIdempotencyKey records key -> paymentID. It returns
	// (existingPaymentID, true) if the key was already claimed, so a
	// duplicate webhook can return the original result instead of
	// processing twice. In Postgres this becomes:
	//   INSERT ... ON CONFLICT (key) DO NOTHING RETURNING ...
	ClaimIdempotencyKey(key, paymentID string) (existing string, duplicate bool)
}

// MemoryStore is a goroutine-safe in-memory Store.
type MemoryStore struct {
	mu       sync.RWMutex
	payments map[string]*payment.Payment
	keys     map[string]string // idempotency key -> payment ID
}

// NewMemoryStore returns an empty in-memory store.
func NewMemoryStore() *MemoryStore {
	return &MemoryStore{
		payments: make(map[string]*payment.Payment),
		keys:     make(map[string]string),
	}
}

func (s *MemoryStore) Save(p *payment.Payment) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	cp := *p // store a copy so callers can't mutate our state
	s.payments[p.ID] = &cp
	return nil
}

func (s *MemoryStore) Get(id string) (*payment.Payment, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	p, ok := s.payments[id]
	if !ok {
		return nil, ErrNotFound
	}
	cp := *p
	return &cp, nil
}

func (s *MemoryStore) ClaimIdempotencyKey(key, paymentID string) (string, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if existing, ok := s.keys[key]; ok {
		return existing, true
	}
	s.keys[key] = paymentID
	return paymentID, false
}
