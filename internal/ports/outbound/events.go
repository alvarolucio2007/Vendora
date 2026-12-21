package ports

import (
	"context"

	"github.com/alvarolucio2007/vendora/internal/domain"
)

// EventPublisher is the outbound port for publishing domain events to an
// asynchronous message broker.
//
// Implementations live in the adapters layer (e.g. NATS JetStream, Kafka,
// in-memory, mocks) and must not leak broker SDK types, subjects, or wire
// serialization details to callers: every method accepts [domain] event structs
// and reports failures as plain errors.
//
// Implementations must honor the caller's [context.Context] and preserve event
// ordering/delivery semantics required by the underlying transport.
type EventPublisher interface {
	// PublishOrderCreated publishes a [domain.OrderCreated] event notifying
	// downstream consumers that a new order has been placed.
	//
	// Implementations should serialize the event into the transport's wire
	// format and retain any correlation or idempotency metadata needed for
	// safe consumption.
	//
	// Returns nil if the event was accepted by the broker.
	// Returns an error if ctx is cancelled or expires, if marshaling fails, or
	// if publishing to the broker fails.
	PublishOrderCreated(ctx context.Context, evt domain.OrderCreated) error

	// PublishPaymentSucceeded publishes a [domain.PaymentSucceeded] event
	// notifying downstream consumers that a payment attempt succeeded.
	//
	// Implementations should ensure the event carries enough identifiers to
	// correlate the charge with its order and payment attempt.
	//
	// Returns nil if the event was accepted by the broker.
	// Returns an error if ctx is cancelled or expires, if marshaling fails, or
	// if publishing to the broker fails.
	PublishPaymentSucceeded(ctx context.Context, evt domain.PaymentSucceeded) error

	// PublishPaymentFailed publishes a [domain.PaymentFailed] event notifying
	// downstream consumers that a payment attempt failed.
	//
	// Implementations should preserve the failure context and identifiers so
	// consumers can handle retries or terminal order states consistently.
	//
	// Returns nil if the event was accepted by the broker.
	// Returns an error if ctx is cancelled or expires, if marshaling fails, or
	// if publishing to the broker fails.
	PublishPaymentFailed(ctx context.Context, evt domain.PaymentFailed) error
}
