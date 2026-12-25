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
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/codes"
	"go.opentelemetry.io/otel/trace"
)

// PaymentHandler is the inbound adapter that consumes NATS JetStream
// messages for order-creation events, delegates payment processing to
// [service.PaymentService], and publishes unrecoverable failures to a DLQ.
type PaymentHandler struct {
	svc     *service.PaymentService
	dlq     ports.DLQPublisher
	baseCtx context.Context
}

// NewPaymentHandler constructs a [PaymentHandler] wired to svc, dlq, and ctx
// as the parent context for per-message processing timeouts.
//
// Both svc and ctx are expected to be non-nil; passing a nil service or ctx
// will panic when handling messages.
func NewPaymentHandler(svc *service.PaymentService, dlq ports.DLQPublisher, ctx context.Context) *PaymentHandler {
	return &PaymentHandler{svc: svc, dlq: dlq, baseCtx: ctx}
}

// Handle decodes a JetStream message into a [nats.OrderCreated] payload and
// runs [service.PaymentService.Process] with a 20-second timeout derived from
// [PaymentHandler.baseCtx].
//
// Delivery outcomes follow the error classification:
//   - Malformed JSON payloads publish a [domain.DLQMessage] and terminate
//     delivery with Term.
//   - Successful processing acknowledges the message with Ack.
//   - Permanent domain errors ([domain.ErrOrderNotFound],
//     [domain.ErrInvalidTransition], and [domain.ErrInvalidOrderID]) publish a
//     [domain.DLQMessage] and terminate delivery with Term.
//   - Concurrent processing conflicts ([domain.ErrOrderAlreadyProcessing])
//     are rescheduled with NakWithDelay for 5 seconds, or published to the
//     DLQ and terminated with Term once delivery count reaches 5.
//   - All other failures are rescheduled with NakWithDelay for 10 seconds,
//     or published to the DLQ and terminated with Term once delivery count
//     reaches 5.
func (h *PaymentHandler) Handle(msg jetstream.Msg) {
	ctx := extractTraceContext(h.baseCtx, msg.Headers())
	ctx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	ctx, span := tracer.Start(ctx, "PaymentHandler.Handle")
	defer span.End()

	meta, _ := msg.Metadata()
	delivery := uint64(0)
	if meta != nil {
		delivery = meta.NumDelivered
	}
	span.SetAttributes(
		attribute.String("messaging.subject", msg.Subject()),
		attribute.Int64("messaging.delivery_count", int64(delivery)),
	)

	var wire nats.OrderCreated
	if err := json.Unmarshal(msg.Data(), &wire); err != nil {
		span.RecordError(err)
		span.SetStatus(codes.Error, err.Error())
		h.publishDLQ(ctx, msg, "invalid payload: "+err.Error(), delivery)
		_ = msg.Term()
		return
	}
	span.SetAttributes(attribute.String("order.id", wire.OrderID.String()))

	// 2. Process
	err := h.svc.Process(ctx, wire.OrderID)
	switch {
	case err == nil:
		_ = msg.Ack()
	case errors.Is(err, domain.ErrOrderNotFound),
		errors.Is(err, domain.ErrInvalidTransition),
		errors.Is(err, domain.ErrInvalidOrderID):
		span.RecordError(err)
		span.SetStatus(codes.Error, err.Error())
		h.publishDLQ(ctx, msg, err.Error(), delivery)
		_ = msg.Term()
	case errors.Is(err, domain.ErrOrderAlreadyProcessing):
		if delivery >= 5 {
			span.RecordError(err)
			span.SetStatus(codes.Error, err.Error())
			h.publishDLQ(ctx, msg, "max deliveries exceeded: "+err.Error(), delivery)
			_ = msg.Term()
			return
		}
		_ = msg.NakWithDelay(5 * time.Second)
	default:
		if delivery >= 5 {
			span.RecordError(err)
			span.SetStatus(codes.Error, err.Error())
			h.publishDLQ(ctx, msg, "max deliveries exceeded: "+err.Error(), delivery)
			_ = msg.Term()
			return
		}
		_ = msg.NakWithDelay(10 * time.Second)
	}
}

// publishDLQ builds a [domain.DLQMessage] for the "payment-worker" consumer
// and publishes it via [PaymentHandler.dlq], logging errors without blocking
// message termination.
func (h *PaymentHandler) publishDLQ(ctx context.Context, msg jetstream.Msg, reason string, delivery uint64) {
	ctx, span := tracer.Start(ctx, "PaymentHandler.publishDLQ",
		trace.WithAttributes(
			attribute.String("messaging.subject", msg.Subject()),
			attribute.Int64("messaging.delivery_count", int64(delivery)),
		),
	)
	defer span.End()

	env := domain.DLQMessage{
		OriginalSubject: msg.Subject(),
		Consumer:        "payment-worker",
		Reason:          reason,
		DeliveryCount:   delivery,
		FailedAt:        time.Now().UTC(),
		Payload:         json.RawMessage(msg.Data()),
		Headers:         flattenHeaders(msg),
	}
	if err := h.dlq.PublishDLQ(ctx, msg.Subject(), env); err != nil {
		span.RecordError(err)
		span.SetStatus(codes.Error, err.Error())
		log.Printf("payment-worker: dlq publish failed: %v", err)
	}
}
