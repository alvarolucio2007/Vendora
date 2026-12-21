package ports

import (
	"context"
	"time"
	"uuid"

	"github.com/alvarolucio2007/vendora/internal/domain"
)

// PaymentRepository is the outbound port for persisting and querying
// [domain.PaymentAttempt] records.
//
// Implementations live in the adapters layer (e.g. PostgreSQL, in-memory, mocks)
// and must not leak storage details to callers: every method operates on
// [domain.PaymentAttempt] values and reports failures as plain errors
// (optionally wrapping domain sentinel errors).
//
// Implementations must enforce idempotency guarantees on writes and honor the
// caller's [context.Context]: cancellation must abort the underlying operation
// and leave persisted state consistent.
type PaymentRepository interface {
	// UpsertPending inserts a new pending [domain.PaymentAttempt] or returns the
	// existing record when a conflicting attempt already exists for the order or
	// idempotency key.
	//
	// Implementations must perform an atomic upsert so concurrent workers
	// cannot create duplicate pending attempts for the same payment intent.
	//
	// Returns the persisted [domain.PaymentAttempt], nil on success.
	// Returns an error if ctx is cancelled or expires, or if the underlying
	// storage operation fails.
	UpsertPending(ctx context.Context, payAtt domain.PaymentAttempt) (domain.PaymentAttempt, error)

	// MarkSucceeded atomically transitions the payment attempt identified by
	// attemptID to the succeeded state and records chargeID and updatedAt.
	//
	// Implementations should guard the transition with a conditional update so
	// terminal or already-finalized attempts are not silently overwritten.
	//
	// Returns true, nil if the attempt was updated.
	// Returns false, nil if no matching attempt was eligible for transition.
	// Returns an error if ctx is cancelled or expires, or if the underlying
	// storage operation fails.
	MarkSucceeded(ctx context.Context, attemptID uuid.UUID, chargeID string, updatedAt time.Time) (bool, error)

	// MarkFailed atomically transitions the payment attempt identified by
	// attemptID to the failed state and records reason and updatedAt.
	//
	// Implementations should guard the transition with a conditional update so
	// terminal or already-finalized attempts are not silently overwritten.
	//
	// Returns true, nil if the attempt was updated.
	// Returns false, nil if no matching attempt was eligible for transition.
	// Returns an error if ctx is cancelled or expires, or if the underlying
	// storage operation fails.
	MarkFailed(ctx context.Context, attemptID uuid.UUID, reason string, updatedAt time.Time) (bool, error)

	// GetByOrderID retrieves the [domain.PaymentAttempt] associated with orderID.
	//
	// Returns the matching [domain.PaymentAttempt], nil if found.
	// Returns an error if no record exists, if ctx is cancelled or expires, or
	// if the underlying storage operation fails.
	GetByOrderID(ctx context.Context, orderID uuid.UUID) (domain.PaymentAttempt, error)

	// GetByIdempotencyKey retrieves the [domain.PaymentAttempt] associated with
	// the given idempotency key.
	//
	// Returns the matching [domain.PaymentAttempt], nil if found.
	// Returns an error if no record exists, if ctx is cancelled or expires, or
	// if the underlying storage operation fails.
	GetByIdempotencyKey(ctx context.Context, key uuid.UUID) (domain.PaymentAttempt, error)
}

// PaymentGateway is the outbound port for authorizing and capturing payments
// against an external or simulated payment provider.
//
// Implementations live in the adapters layer (e.g. Stripe, Adyen, fake/test
// gateways) and must not leak provider SDK types or transport details to
// callers.
//
// All methods honor the caller's [context.Context] and must forward
// idempotencyKey so retries do not double-charge the customer.
type PaymentGateway interface {
	// Charge submits a payment charge of amountCents for orderID using
	// idempotencyKey to deduplicate retries.
	//
	// Implementations must treat idempotencyKey as the deduplication boundary
	// across network retries and timeouts.
	//
	// Returns the provider's charge identifier, nil if the charge succeeds.
	// Returns an error if ctx is cancelled or expires, if the charge is
	// declined, or if communication with the provider fails.
	Charge(ctx context.Context, orderID uuid.UUID, amountCents int64, idempotencyKey uuid.UUID) (string, error)
}
