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

// StockCompensatorHandler consumes NATS JetStream failure events and triggers
// stock compensation via [*service.StockCompensatorService].
type StockCompensatorHandler struct {
	svc     *service.StockCompensatorService
	dlq     ports.DLQPublisher
	baseCtx context.Context
}

// NewStockCompensatorHandler constructs a [StockCompensatorHandler] wired to
// svc and the parent context used to derive per-message timeouts.
func NewStockCompensatorHandler(svc *service.StockCompensatorService, dlq ports.DLQPublisher, ctx context.Context) *StockCompensatorHandler {
	return &StockCompensatorHandler{svc: svc, dlq: dlq, baseCtx: ctx}
}

// Handle processes a single JetStream message containing a serialized
// [nats.OrderFailed] payload.
//
// Malformed payloads and non-retryable domain errors
// ([domain.ErrOrderNotFound], [domain.ErrInvalidQuantity],
// [domain.ErrInvalidStatus]) terminate the message with Term.
// [domain.ErrOrderAlreadyProcessing] schedules a retry after 5 seconds; other
// errors are logged and retried after 10 seconds.
func (h *StockCompensatorHandler) Handle(msg jetstream.Msg) {
	ctx, cancel := context.WithTimeout(h.baseCtx, 20*time.Second)
	defer cancel()

	meta, _ := msg.Metadata()
	delivery := uint64(0)
	if meta != nil {
		delivery = meta.NumDelivered
	}

	var wire nats.OrderFailed
	if err := json.Unmarshal(msg.Data(), &wire); err != nil {
		h.publishDLQ(ctx, msg, "invalid payload: "+err.Error(), delivery)
		_ = msg.Term()
		return
	}

	err := h.svc.Compensate(ctx, wire.OrderID, wire.Reason)
	switch {
	case err == nil:
		_ = msg.Ack()
	case errors.Is(err, domain.ErrOrderNotFound) || errors.Is(err, domain.ErrInvalidQuantity) || errors.Is(err, domain.ErrInvalidStatus):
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
		log.Printf("stock-compensator: order_id=%s err=%v", wire.OrderID, err)
		if delivery >= 5 {
			h.publishDLQ(ctx, msg, "max deliveries exceeded: "+err.Error(), delivery)
			_ = msg.Term()
			return
		}
		_ = msg.NakWithDelay(10 * time.Second)
	}
}

func (h *StockCompensatorHandler) publishDLQ(ctx context.Context, msg jetstream.Msg, reason string, delivery uint64) {
	env := domain.DLQMessage{
		OriginalSubject: msg.Subject(),
		Consumer:        "stock-comp-worker",
		Reason:          reason,
		DeliveryCount:   delivery,
		FailedAt:        time.Now().UTC(),
		Payload:         json.RawMessage(msg.Data()),
		Headers:         flattenHeaders(msg),
	}
	if err := h.dlq.PublishDLQ(ctx, msg.Subject(), env); err != nil {
		log.Printf("stock-comp-worker: dlq publish failed: %v", err)
	}
}
