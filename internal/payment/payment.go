// Package payment models a payment and its lifecycle state machine.
//
// PHP mapping: this is your Yii2 ActiveRecord model + status constants,
// but the state machine is explicit instead of scattered if-checks in
// controllers. Invalid transitions return an error, never silently apply.
package payment

import (
	"errors"
	"fmt"
	"time"
)

// Status is a payment lifecycle state.
type Status string

const (
	StatusPending   Status = "pending"
	StatusSucceeded Status = "succeeded"
	StatusFailed    Status = "failed"
)

// validTransitions defines the state machine:
//
//	pending -> succeeded
//	pending -> failed
//
// succeeded and failed are terminal. A late duplicate webhook that tries
// to flip succeeded -> failed is rejected, which is exactly the bug class
// that corrupts reconciliation in real payment systems.
var validTransitions = map[Status][]Status{
	StatusPending:   {StatusSucceeded, StatusFailed},
	StatusSucceeded: {},
	StatusFailed:    {},
}

// ErrInvalidTransition is returned for any transition not in the table.
var ErrInvalidTransition = errors.New("invalid payment state transition")

// Payment is one payment record.
type Payment struct {
	ID         string    `json:"id"`
	Amount     int64     `json:"amount"` // minor units (paise/cents), never float
	Currency   string    `json:"currency"`
	Status     Status    `json:"status"`
	MerchantID string    `json:"merchant_id"`
	CreatedAt  time.Time `json:"created_at"`
	UpdatedAt  time.Time `json:"updated_at"`
}

// New creates a payment in the pending state.
func New(id string, amount int64, currency, merchantID string) *Payment {
	now := time.Now().UTC()
	return &Payment{
		ID: id, Amount: amount, Currency: currency,
		Status: StatusPending, MerchantID: merchantID,
		CreatedAt: now, UpdatedAt: now,
	}
}

// Transition moves the payment to `to` if the state machine allows it.
func (p *Payment) Transition(to Status) error {
	for _, allowed := range validTransitions[p.Status] {
		if allowed == to {
			p.Status = to
			p.UpdatedAt = time.Now().UTC()
			return nil
		}
	}
	return fmt.Errorf("%w: %s -> %s", ErrInvalidTransition, p.Status, to)
}

// IsTerminal reports whether no further transitions are possible.
func (p *Payment) IsTerminal() bool {
	return len(validTransitions[p.Status]) == 0
}
