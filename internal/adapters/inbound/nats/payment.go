package nats

import (
	"context"
	"encoding/json"
	"errors"
	"log"
	"time"

	"github.com/alvarolucio2007/vendora/internal/adapters/outbound/nats"
	"github.com/alvarolucio2007/vendora/internal/domain"
	"github.com/alvarolucio2007/vendora/internal/service"
	"github.com/nats-io/nats.go/jetstream"
)

// PaymentHandler is the inbound adapter that consumes NATS JetStream
// messages for order-creation events and delegates payment processing to
// [service.PaymentService].
type PaymentHandler struct {
	svc     *service.PaymentService
	baseCtx context.Context
}

// NewPaymentHandler constructs a [PaymentHandler] wired to svc and using ctx
// as the parent context for per-message processing timeouts.
//
// Both svc and ctx are expected to be non-nil; passing a nil service will
// panic when handling messages.
func NewPaymentHandler(svc *service.PaymentService, ctx context.Context) *PaymentHandler {
	return &PaymentHandler{svc: svc, baseCtx: ctx}
}

// Handle decodes a JetStream message into a nats.OrderCreated payload and
// runs [service.PaymentService.Process] with a 20-second timeout derived from
// [PaymentHandler.baseCtx].
//
// Delivery outcomes are acknowledged or terminated according to the error
// classification:
//   - Malformed JSON payloads are logged and terminated with Term.
//   - Successful processing acknowledges the message with Ack.
//   - Permanent domain errors ([domain.ErrOrderNotFound],
//     [domain.ErrInvalidTransition], [domain.ErrInvalidOrderID],
//     [domain.ErrInvalidStatus], and [domain.ErrUnexpectedOrderStatus])
//     terminate delivery with Term.
//   - Concurrent processing conflicts ([domain.ErrOrderAlreadyProcessing])
//     are rescheduled with NakWithDelay for 5 seconds.
//   - All other failures are logged and rescheduled with NakWithDelay for
//     10 seconds.
func (h *PaymentHandler) Handle(msg jetstream.Msg) {
	ctx, cancel := context.WithTimeout(h.baseCtx, 20*time.Second)
	defer cancel()

	var wire nats.OrderCreated
	if err := json.Unmarshal(msg.Data(), &wire); err != nil {
		log.Printf("payment-worker: invalid payload subject=%s err=%v", msg.Subject(), err)
		_ = msg.Term()
		return
	}
	orderID := wire.OrderID

	err := h.svc.Process(ctx, orderID)
	switch {
	case err == nil:
		_ = msg.Ack()
	case errors.Is(err, domain.ErrOrderNotFound):
		_ = msg.Term()
	case errors.Is(err, domain.ErrInvalidTransition), errors.Is(err, domain.ErrInvalidOrderID), errors.Is(err, domain.ErrInvalidStatus):
		_ = msg.Term()
	case errors.Is(err, domain.ErrOrderAlreadyProcessing):
		_ = msg.NakWithDelay(5 * time.Second)
	case errors.Is(err, domain.ErrUnexpectedOrderStatus):
		_ = msg.Term()
	default:
		log.Printf("payment-worker: process failed order_id=%s err=%v", orderID, err)
		_ = msg.NakWithDelay(10 * time.Second)
	}
}
