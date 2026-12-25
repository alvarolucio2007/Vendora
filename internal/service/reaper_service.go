package service

import (
	"context"
	"errors"
	"log"
	"time"
	"uuid"

	"github.com/alvarolucio2007/vendora/internal/domain"
	ports "github.com/alvarolucio2007/vendora/internal/ports/outbound"
)

// ReaperService periodically sweeps stale processing orders and reconciles
// their state against [ports.PaymentRepository], republishing corresponding
// domain events via [ports.EventPublisher].
type ReaperService struct {
	orderRepo   ports.OrderRepository
	paymentRepo ports.PaymentRepository
	publisher   ports.EventPublisher
	staleAfter  time.Duration
	batchSize   int
}

// NewReaperService constructs a [ReaperService] wired to order, pay, and pub,
// configured to flag orders older than staleAfter in batches of batchSize.
func NewReaperService(order ports.OrderRepository, pay ports.PaymentRepository, pub ports.EventPublisher, staleAfter time.Duration, batchSize int) *ReaperService {
	return &ReaperService{orderRepo: order, paymentRepo: pay, publisher: pub, staleAfter: staleAfter, batchSize: batchSize}
}

// Sweep finds up to batchSize orders stuck in processing past staleAfter and
// reconciles each one independently.
//
// Individual reconciliation errors are logged without aborting the batch.
// Returns the repository error only if listing stale orders fails.
func (r *ReaperService) Sweep(ctx context.Context) error {
	cutoff := time.Now().UTC().Add(-r.staleAfter)
	orders, err := r.orderRepo.FindStaleProcessingOrders(ctx, cutoff, r.batchSize)
	if err != nil {
		return err
	}
	for _, order := range orders {
		if err := r.reconcile(ctx, order.ID); err != nil {
			log.Printf("reaper: order_id=%s err=%v", order.ID, err)
			//doesn't abort the patch
		}
	}
	pending, err := r.orderRepo.FindStalePendingOrders(ctx, cutoff, r.batchSize)
	if err != nil {
		return err
	}
	for _, order := range pending {
		if err := r.publisher.PublishOrderCreated(ctx, domain.OrderCreated{OrderID: order.ID}); err != nil {
			log.Printf("reaper: republish order.created order_id=%s err=%v", order.ID, err)
		}
	}
	return nil
}

// reconcile inspects the latest payment attempt for orderID, transitions the
// order out of [domain.StatusProcessing] when possible, and emits the
// matching saga event.
//
// Outcomes:
//   - Missing attempt ([domain.ErrPaymentAttemptNotFound]) or
//     [domain.PaymentAttemptPending]: transitions to [domain.StatusPending]
//     and publishes [domain.OrderCreated].
//   - [domain.PaymentAttemptSucceeded]: transitions to [domain.StatusPaid] and
//     publishes [domain.OrderPaid].
//   - [domain.PaymentAttemptFailed]: transitions to [domain.StatusFailed] and
//     publishes [domain.OrderFailed].
//   - Any other attempt status returns [domain.ErrInvalidPaymentAttemptStatus].
//
// Compare-and-swap misses return nil to tolerate concurrent transitions;
// repository and publisher errors are returned as-is.
func (r *ReaperService) reconcile(ctx context.Context, orderID uuid.UUID) error {
	attempt, err := r.paymentRepo.GetByOrderID(ctx, orderID)
	if errors.Is(err, domain.ErrPaymentAttemptNotFound) {
		ok, err := r.orderRepo.TransitionOrderStatus(ctx, orderID,
			domain.StatusProcessing, domain.StatusPending, time.Now().UTC())
		if err != nil {
			return err
		}
		if ok {
			return r.publisher.PublishOrderCreated(ctx, domain.OrderCreated{OrderID: orderID})
		}
		return nil // race
	}
	if err != nil {
		return err
	}

	switch attempt.Status {
	case domain.PaymentAttemptSucceeded:
		ok, err := r.orderRepo.TransitionOrderStatus(ctx, orderID,
			domain.StatusProcessing, domain.StatusPaid, time.Now().UTC())
		if err != nil {
			return err
		}
		if ok {
			return r.publisher.PublishOrderPaid(ctx, domain.OrderPaid{OrderID: orderID})
		}
		return nil

	case domain.PaymentAttemptFailed:
		ok, err := r.orderRepo.TransitionOrderStatus(ctx, orderID,
			domain.StatusProcessing, domain.StatusFailed, time.Now().UTC())
		if err != nil {
			return err
		}
		if ok {
			return r.publisher.PublishOrderFailed(ctx, domain.OrderFailed{
				OrderID: orderID, Reason: attempt.FailureReason,
			})
		}
		return nil

	case domain.PaymentAttemptPending:
		ok, err := r.orderRepo.TransitionOrderStatus(ctx, orderID,
			domain.StatusProcessing, domain.StatusPending, time.Now().UTC())
		if err != nil {
			return err
		}
		if ok {
			return r.publisher.PublishOrderCreated(ctx, domain.OrderCreated{OrderID: orderID})
		}
		return nil
	default:
		return domain.ErrInvalidPaymentAttemptStatus
	}
}
