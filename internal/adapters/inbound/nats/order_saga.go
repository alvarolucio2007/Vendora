package nats

import (
	"context"
	"encoding/json"
	"errors"
	"log"
	"time"

	"github.com/alvarolucio2007/vendora/internal/adapters/outbound/nats"
	"github.com/alvarolucio2007/vendora/internal/domain"
	ports "github.com/alvarolucio2007/vendora/internal/ports/outbound"
	"github.com/alvarolucio2007/vendora/internal/service"
	"github.com/nats-io/nats.go/jetstream"
)

// OrderSagaHandler is the inbound adapter that consumes NATS JetStream
// payment outcome events, delegates saga progression to
// [service.OrderSagaService], and publishes unrecoverable failures to a DLQ.
type OrderSagaHandler struct {
	svc     *service.OrderSagaService
	dlq     ports.DLQPublisher
	baseCtx context.Context
}

// NewOrderSagaHandler constructs an [OrderSagaHandler] wired to svc, dlq, and
// ctx as the parent context for per-message processing timeouts.
//
// Both svc and ctx are expected to be non-nil; passing a nil service or ctx
// will panic when handling messages.
func NewOrderSagaHandler(
	svc *service.OrderSagaService,
	dlq ports.DLQPublisher,
	ctx context.Context,
) *OrderSagaHandler {
	return &OrderSagaHandler{svc: svc, dlq: dlq, baseCtx: ctx}
}

// Handle routes a JetStream message by subject, decodes its payload, and
// executes the corresponding [service.OrderSagaService] transition with a
// 20-second timeout derived from [OrderSagaHandler.baseCtx].
//
// Supported subjects are "payment.succeeded" (decoded as
// [nats.PaymentSucceeded]) and "payment.failed" (decoded as
// [nats.PaymentFailed]). Unsupported subjects and malformed JSON payloads
// publish a [domain.DLQMessage] and terminate delivery with Term.
//
// After service execution, delivery outcomes follow the error classification:
//   - Successful processing acknowledges the message with Ack.
//   - Permanent domain errors ([domain.ErrOrderNotFound] and
//     [domain.ErrInvalidTransition]) publish a [domain.DLQMessage] and
//     terminate delivery with Term.
//   - Concurrent processing conflicts ([domain.ErrOrderAlreadyProcessing])
//     are rescheduled with NakWithDelay for 5 seconds, or published to the
//     DLQ and terminated with Term once delivery count reaches 5.
//   - All other failures are rescheduled with NakWithDelay for 10 seconds,
//     or published to the DLQ and terminated with Term once delivery count
//     reaches 5.
func (h *OrderSagaHandler) Handle(msg jetstream.Msg) {
	ctx, cancel := context.WithTimeout(h.baseCtx, 20*time.Second)
	defer cancel()

	meta, _ := msg.Metadata()
	delivery := uint64(0)
	if meta != nil {
		delivery = meta.NumDelivered
	}

	var err error
	switch msg.Subject() {
	case "payment.succeeded":
		var wire nats.PaymentSucceeded
		if uerr := json.Unmarshal(msg.Data(), &wire); uerr != nil {
			h.publishDLQ(ctx, msg, "invalid payload: "+uerr.Error(), delivery)
			_ = msg.Term()
			return
		}
		err = h.svc.PaymentSucceeded(ctx, wire.OrderID)
	case "payment.failed":
		var wire nats.PaymentFailed
		if uerr := json.Unmarshal(msg.Data(), &wire); uerr != nil {
			h.publishDLQ(ctx, msg, "invalid payload: "+uerr.Error(), delivery)
			_ = msg.Term()
			return
		}
		err = h.svc.PaymentFailed(ctx, wire.OrderID, wire.Reason)
	default:
		h.publishDLQ(ctx, msg, "unsupported subject: "+msg.Subject(), delivery)
		_ = msg.Term()
		return
	}

	switch {
	case err == nil:
		_ = msg.Ack()
	case errors.Is(err, domain.ErrOrderNotFound),
		errors.Is(err, domain.ErrInvalidTransition):
		h.publishDLQ(ctx, msg, err.Error(), delivery)
		_ = msg.Term()
	case errors.Is(err, domain.ErrOrderAlreadyProcessing):
		if delivery >= 5 {
			h.publishDLQ(ctx, msg, "max deliveries exceeded: "+err.Error(), delivery)
			_ = msg.Term()
			return
		}
		_ = msg.NakWithDelay(5 * time.Second)
	default:
		if delivery >= 5 {
			h.publishDLQ(ctx, msg, "max deliveries exceeded: "+err.Error(), delivery)
			_ = msg.Term()
			return
		}
		_ = msg.NakWithDelay(10 * time.Second)
	}
}

// publishDLQ builds a [domain.DLQMessage] for the "order-saga" consumer and
// publishes it via [OrderSagaHandler.dlq], logging errors without blocking
// message termination.
func (o *OrderSagaHandler) publishDLQ(ctx context.Context, msg jetstream.Msg, reason string, delivery uint64) {
	env := domain.DLQMessage{
		OriginalSubject: msg.Subject(),
		Consumer:        "order-saga",
		Reason:          reason,
		DeliveryCount:   delivery,
		FailedAt:        time.Now().UTC(),
		Payload:         json.RawMessage(msg.Data()),
		Headers:         flattenHeaders(msg),
	}
	if err := o.dlq.PublishDLQ(ctx, msg.Subject(), env); err != nil {
		log.Printf("order-worker: dlq publish failed: %v", err)
	}
}

// flattenHeaders extracts the first value for each JetStream message header,
// returning nil when no headers are present.
func flattenHeaders(h jetstream.Msg) map[string]string {
	if len(h.Headers()) == 0 {
		return nil
	}
	out := make(map[string]string, len(h.Headers()))
	for k, vals := range h.Headers() {
		if len(vals) > 0 {
			out[k] = vals[0]
		}
	}
	return out
}
