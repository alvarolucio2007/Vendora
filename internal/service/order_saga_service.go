package service

import (
	"context"
	"fmt"
	"time"
	"uuid"

	"github.com/alvarolucio2007/vendora/internal/domain"
	ports "github.com/alvarolucio2007/vendora/internal/ports/outbound"
)

// OrderSagaService coordinates order payment outcome transitions across
// [ports.OrderRepository] and publishes terminal saga events via
// [ports.EventPublisher].
type OrderSagaService struct {
	orderRepo ports.OrderRepository
	publisher ports.EventPublisher
}

// NewOrderSagaService constructs an [OrderSagaService] wired to repo and pub.
func NewOrderSagaService(repo ports.OrderRepository, pub ports.EventPublisher) *OrderSagaService {
	return &OrderSagaService{orderRepo: repo, publisher: pub}
}

// PaymentSucceeded advances an order in [domain.StatusProcessing] to
// [domain.StatusPaid] and publishes [domain.OrderPaid].
//
// Idempotency and terminal states:
//   - Orders already in [domain.StatusPaid] republish [domain.OrderPaid].
//   - Orders in [domain.StatusFailed] or [domain.StatusCancelled] return nil
//     without publishing.
//   - Any other status returns [domain.ErrInvalidTransition].
//
// Returns repository or publisher errors as-is; if compare-and-swap
// transition reports no update, delegates resolution to handleSagaConflict.
func (s *OrderSagaService) PaymentSucceeded(ctx context.Context, orderID uuid.UUID) error {
	order, err := s.orderRepo.GetOrderByID(ctx, orderID)
	if err != nil {
		return err
	}
	switch order.Status {
	case domain.StatusPaid:
		return s.publisher.PublishOrderPaid(ctx, domain.OrderPaid{OrderID: orderID})
	case domain.StatusFailed, domain.StatusCancelled:
		return nil
	case domain.StatusProcessing:
		ok, err := s.orderRepo.TransitionOrderStatus(ctx, order.ID,
			domain.StatusProcessing, domain.StatusPaid, time.Now().UTC())
		if err != nil {
			return err
		}
		if !ok {
			return s.handleSagaConflict(ctx, orderID, domain.StatusPaid, "")
		}
		return s.publisher.PublishOrderPaid(ctx, domain.OrderPaid{OrderID: order.ID})
	default:
		return domain.ErrInvalidTransition
	}
}

// PaymentFailed advances an order in [domain.StatusProcessing] to
// [domain.StatusFailed] and publishes [domain.OrderFailed] with reason.
//
// Idempotency and terminal states:
//   - Orders already in [domain.StatusFailed] republish [domain.OrderFailed].
//   - Orders in [domain.StatusPaid] or [domain.StatusCancelled] return nil
//     without publishing.
//   - Any other status returns [domain.ErrInvalidTransition].
//
// Returns repository or publisher errors as-is; if compare-and-swap
// transition reports no update, delegates resolution to handleSagaConflict.
func (s *OrderSagaService) PaymentFailed(ctx context.Context, orderID uuid.UUID, reason string) error {
	order, err := s.orderRepo.GetOrderByID(ctx, orderID)
	if err != nil {
		return err
	}
	switch order.Status {
	case domain.StatusFailed:
		return s.publisher.PublishOrderFailed(ctx, domain.OrderFailed{OrderID: orderID, Reason: reason})
	case domain.StatusPaid, domain.StatusCancelled:
		return nil
	case domain.StatusProcessing:
		ok, err := s.orderRepo.TransitionOrderStatus(ctx, orderID,
			domain.StatusProcessing, domain.StatusFailed, time.Now().UTC())
		if err != nil {
			return err
		}
		if !ok {
			return s.handleSagaConflict(ctx, orderID, domain.StatusFailed, reason)
		}
		return s.publisher.PublishOrderFailed(ctx, domain.OrderFailed{OrderID: orderID, Reason: reason})
	default:
		return domain.ErrInvalidTransition
	}
}

// handleSagaConflict re-reads the order after a non-updating status transition
// to reconcile concurrent saga outcomes.
//
// Outcomes:
//   - Matching target status publishes the corresponding outcome event.
//   - Conflicting terminal states ([domain.StatusPaid], [domain.StatusFailed],
//     [domain.StatusCancelled]) return nil.
//   - Still in [domain.StatusProcessing] returns [domain.ErrOrderAlreadyProcessing].
//   - Any other status returns [domain.ErrInvalidTransition].
func (s *OrderSagaService) handleSagaConflict(
	ctx context.Context,
	orderID uuid.UUID,
	target domain.OrderStatus,
	reason string,
) error {
	order, err := s.orderRepo.GetOrderByID(ctx, orderID)
	if err != nil {
		return err
	}

	switch order.Status {
	case target:
		return s.publishOutcome(ctx, orderID, target, reason)
	case domain.StatusPaid, domain.StatusFailed, domain.StatusCancelled:
		return nil
	case domain.StatusProcessing:
		return domain.ErrOrderAlreadyProcessing
	default:
		return domain.ErrInvalidTransition
	}
}

// publishOutcome emits the domain event corresponding to status, including
// reason on [domain.StatusFailed]. Returns a wrapped error for unsupported
// outcome statuses.
func (s *OrderSagaService) publishOutcome(
	ctx context.Context,
	orderID uuid.UUID,
	status domain.OrderStatus,
	reason string,
) error {
	switch status {
	case domain.StatusPaid:
		return s.publisher.PublishOrderPaid(ctx, domain.OrderPaid{OrderID: orderID})
	case domain.StatusFailed:
		return s.publisher.PublishOrderFailed(ctx, domain.OrderFailed{OrderID: orderID, Reason: reason})
	default:
		return fmt.Errorf("order-saga: unexpected outcome status %q", status)
	}
}
