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

// StockCompensatorHandler consumes NATS JetStream failure events and triggers
// stock compensation via [*service.StockCompensatorService].
type StockCompensatorHandler struct {
	svc     *service.StockCompensatorService
	baseCtx context.Context
}

// NewStockCompensatorHandler constructs a [StockCompensatorHandler] wired to
// svc and the parent context used to derive per-message timeouts.
func NewStockCompensatorHandler(svc *service.StockCompensatorService, ctx context.Context) *StockCompensatorHandler {
	return &StockCompensatorHandler{svc: svc, baseCtx: ctx}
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

	var wire nats.OrderFailed
	if err := json.Unmarshal(msg.Data(), &wire); err != nil {
		_ = msg.Term()
		return
	}

	err := h.svc.Compensate(ctx, wire.OrderID, wire.Reason)
	switch {
	case err == nil:
		_ = msg.Ack()
	case errors.Is(err, domain.ErrOrderNotFound) || errors.Is(err, domain.ErrInvalidQuantity) || errors.Is(err, domain.ErrInvalidStatus):
		_ = msg.Term()
	case errors.Is(err, domain.ErrOrderAlreadyProcessing):
		_ = msg.NakWithDelay(5 * time.Second)

	default:
		log.Printf("stock-compensator: order_id=%s err=%v", wire.OrderID, err)
		_ = msg.NakWithDelay(10 * time.Second)
	}
}
