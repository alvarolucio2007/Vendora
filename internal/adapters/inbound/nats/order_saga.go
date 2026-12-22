package nats

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	"github.com/alvarolucio2007/vendora/internal/adapters/outbound/nats"
	"github.com/alvarolucio2007/vendora/internal/domain"
	"github.com/alvarolucio2007/vendora/internal/service"
	"github.com/nats-io/nats.go/jetstream"
)

// OrderSagaHandler is the inbound adapter that consumes NATS JetStream
// payment outcome events and delegates saga progression to
// [service.OrderSagaService].
type OrderSagaHandler struct {
	svc     *service.OrderSagaService
	baseCtx context.Context
}

// NewOrderSagaHandler constructs an [OrderSagaHandler] wired to svc and using
// ctx as the parent context for per-message processing timeouts.
//
// Both svc and ctx are expected to be non-nil; passing a nil service will
// panic when handling messages.
func NewOrderSagaHandler(svc *service.OrderSagaService, ctx context.Context) *OrderSagaHandler {
	return &OrderSagaHandler{svc: svc, baseCtx: ctx}
}

// Handle routes a JetStream message by subject, decodes its payload, and
// executes the corresponding [service.OrderSagaService] transition with a
// 20-second timeout derived from [OrderSagaHandler.baseCtx].
//
// Supported subjects are "payment.succeeded" (decoded as
// [nats.PaymentSucceeded]) and "payment.failed" (decoded as
// [nats.PaymentFailed]). Unsupported subjects and malformed JSON payloads
// terminate delivery with Term.
//
// After service execution, delivery outcomes follow the error classification:
//   - Successful processing acknowledges the message with Ack.
//   - Permanent domain errors ([domain.ErrOrderNotFound] and
//     [domain.ErrInvalidTransition]) terminate delivery with Term.
//   - Concurrent processing conflicts ([domain.ErrOrderAlreadyProcessing])
//     are rescheduled with NakWithDelay for 5 seconds.
//   - All other failures are rescheduled with NakWithDelay for 10 seconds.
func (h *OrderSagaHandler) Handle(msg jetstream.Msg) {
	ctx, cancel := context.WithTimeout(h.baseCtx, 20*time.Second)
	defer cancel()

	var err error
	switch msg.Subject() {
	case "payment.succeeded":
		var wire nats.PaymentSucceeded
		if uerr := json.Unmarshal(msg.Data(), &wire); uerr != nil {
			_ = msg.Term()
			return
		}
		err = h.svc.PaymentSucceeded(ctx, wire.OrderID)
	case "payment.failed":
		var wire nats.PaymentFailed
		if uerr := json.Unmarshal(msg.Data(), &wire); uerr != nil {
			_ = msg.Term()
			return
		}
		err = h.svc.PaymentFailed(ctx, wire.OrderID, wire.Reason)
	default:
		_ = msg.Term()
		return
	}

	switch {
	case err == nil:
		_ = msg.Ack()
	case errors.Is(err, domain.ErrOrderNotFound), errors.Is(err, domain.ErrInvalidTransition):
		_ = msg.Term()
	case errors.Is(err, domain.ErrOrderAlreadyProcessing):
		_ = msg.NakWithDelay(5 * time.Second)
	default:
		_ = msg.NakWithDelay(10 * time.Second)
	}
}
