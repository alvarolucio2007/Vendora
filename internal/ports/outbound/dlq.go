package ports

import (
	"context"

	"github.com/alvarolucio2007/vendora/internal/domain"
)

// DLQPublisher is the outbound port for publishing unrecoverable message
// envelopes to a dead letter queue (DLQ).
//
// Implementations live in the adapters layer (e.g. NATS JetStream, mocks) and
// must not leak transport details to callers: every method works with
// [domain.DLQMessage] and reports failures as plain errors (optionally
// wrapping transport or marshaling errors).
//
// Implementations must honor the caller's [context.Context]: cancellation must
// abort the publish operation and leave the broker in a consistent state.
type DLQPublisher interface {
	// PublishDLQ publishes env to the dead letter queue corresponding to
	// subject.
	//
	// Callers must populate [domain.DLQMessage.OriginalSubject],
	// [domain.DLQMessage.Consumer], [domain.DLQMessage.Reason],
	// [domain.DLQMessage.DeliveryCount], [domain.DLQMessage.FailedAt], and
	// [domain.DLQMessage.Payload]. [domain.DLQMessage.Headers] may be nil or
	// empty when no message headers are present.
	//
	// Deduplication and destination subject naming are implementation-defined;
	// see the concrete adapter's documentation.
	//
	// Returns an error if env cannot be serialized or published, or if ctx is
	// done.
	PublishDLQ(ctx context.Context, subject string, env domain.DLQMessage) error
}
