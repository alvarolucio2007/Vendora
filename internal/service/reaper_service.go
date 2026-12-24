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

type ReaperService struct {
	orderRepo   ports.OrderRepository
	paymentRepo ports.PaymentRepository
	publisher   ports.EventPublisher
	staleAfter  time.Duration
	batchSize   int
}

func NewReaperService(order ports.OrderRepository, pay ports.PaymentRepository, pub ports.EventPublisher, staleAfter time.Duration, batchSize int) *ReaperService {
	return &ReaperService{orderRepo: order, paymentRepo: pay, publisher: pub, staleAfter: staleAfter, batchSize: batchSize}
}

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
	return nil
}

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
