package domain

import (
	"errors"
	"time"
	"uuid"
)

// PaymentAttemptStatus represents the lifecycle state of a [PaymentAttempt].
type PaymentAttemptStatus string

var (
	// ErrOrderAlreadyProcessing indicates that another worker is already
	// processing payment for the order.
	ErrOrderAlreadyProcessing = errors.New("order already processing")

	// ErrPaymentAttemptNotFound indicates that no [PaymentAttempt] matches the
	// requested identifier or key.
	ErrPaymentAttemptNotFound = errors.New("payment attempt not found")

	// ErrPaymentDeclined indicates that the payment provider rejected the charge.
	ErrPaymentDeclined = errors.New("payment declined")

	// ErrPaymentUnavailable indicates that the payment provider could not be
	// reached or is temporarily unavailable.
	ErrPaymentUnavailable = errors.New("payment unavailable")
)

const (
	// PaymentAttemptPending marks a payment attempt awaiting gateway
	// completion.
	PaymentAttemptPending PaymentAttemptStatus = "pending"

	// PaymentAttemptSucceeded marks a payment attempt confirmed by the gateway.
	PaymentAttemptSucceeded PaymentAttemptStatus = "succeeded"

	// PaymentAttemptFailed marks a payment attempt rejected or aborted before
	// settlement.
	PaymentAttemptFailed PaymentAttemptStatus = "failed"
)

// String returns the underlying string representation of [PaymentAttemptStatus].
func (s PaymentAttemptStatus) String() string { return string(s) }

// IsValid reports whether s is one of [PaymentAttemptPending],
// [PaymentAttemptSucceeded], or [PaymentAttemptFailed].
func (s PaymentAttemptStatus) IsValid() bool {
	switch s {
	case PaymentAttemptPending, PaymentAttemptSucceeded, PaymentAttemptFailed:
		return true
	}
	return false
}

// ToPaymentAttemptStatus parses s into a [PaymentAttemptStatus].
//
// Returns [ErrInvalidPaymentAttemptStatus] if s does not match a known
// status.
func ToPaymentAttemptStatus(s string) (PaymentAttemptStatus, error) {
	switch PaymentAttemptStatus(s) {
	case PaymentAttemptPending, PaymentAttemptSucceeded, PaymentAttemptFailed:
		return PaymentAttemptStatus(s), nil
	}
	return "", ErrInvalidPaymentAttemptStatus
}

var (
	// ErrInvalidPaymentAttempt indicates that a [PaymentAttempt] violates
	// required identifiers, amount, or status invariants.
	ErrInvalidPaymentAttempt = errors.New("invalid payment attempt")

	// ErrInvalidPaymentAttemptStatus indicates that a [PaymentAttemptStatus]
	// value is unrecognized.
	ErrInvalidPaymentAttemptStatus = errors.New("invalid payment attempt status")
)

// PaymentAttempt represents a domain payment attempt entity.
type PaymentAttempt struct {
	ID              uuid.UUID
	OrderID         uuid.UUID
	IdempotencyKey  uuid.UUID
	AmountCents     int64
	Status          PaymentAttemptStatus
	GatewayChargeID string
	FailureReason   string
	CreatedAt       time.Time
	UpdatedAt       *time.Time
}

// PaymentSucceeded represents a domain event emitted when a payment succeeds.
type PaymentSucceeded struct {
	OrderID  uuid.UUID
	ChargeID string
}

// PaymentFailed represents a domain event emitted when a payment fails.
type PaymentFailed struct {
	OrderID uuid.UUID
	Reason  string
}

// Validate checks that p has non-zero identifiers, a non-negative amount, and
// a valid [PaymentAttemptStatus].
//
// Returns [ErrInvalidPaymentAttempt] if any invariant fails.
func (p PaymentAttempt) Validate() error {
	if p.ID == uuid.Nil() {
		return ErrInvalidPaymentAttempt
	}
	if p.OrderID == uuid.Nil() {
		return ErrInvalidPaymentAttempt
	}
	if p.IdempotencyKey == uuid.Nil() {
		return ErrInvalidPaymentAttempt
	}
	if p.AmountCents < 0 {
		return ErrInvalidPaymentAttempt
	}
	if !p.Status.IsValid() {
		return ErrInvalidPaymentAttempt
	}
	return nil
}

// NewPendingPaymentAttempt constructs a pending [PaymentAttempt] with a
// UUIDv7 ID and orderID as the idempotency key.
func NewPendingPaymentAttempt(orderID uuid.UUID, amountCents int64) PaymentAttempt {
	now := time.Now()
	return PaymentAttempt{
		ID:             uuid.NewV7(),
		OrderID:        orderID,
		IdempotencyKey: orderID,
		AmountCents:    amountCents,
		Status:         PaymentAttemptPending,
		CreatedAt:      now,
		UpdatedAt:      &now,
	}
}
