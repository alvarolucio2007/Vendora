package service

import (
	"context"
	"errors"
	"fmt"
	"time"
	"uuid"

	"github.com/alvarolucio2007/vendora/internal/domain"
	ports "github.com/alvarolucio2007/vendora/internal/ports/outbound"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/codes"
	"go.opentelemetry.io/otel/trace"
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
	ctx, span := tracer.Start(ctx, "OrderSagaService.PaymentSucceeded",
		trace.WithAttributes(attribute.String("order.id", orderID.String())),
	)
	defer span.End()

	order, err := s.orderRepo.GetOrderByID(ctx, orderID)
	if err != nil {
		if !errors.Is(err, domain.ErrOrderNotFound) {
			span.RecordError(err)
			span.SetStatus(codes.Error, err.Error())
		}
		return err
	}
	span.SetAttributes(attribute.String("order.status", order.Status.String()))

	switch order.Status {
	case domain.StatusPaid:
		if err := s.publisher.PublishOrderPaid(ctx, domain.OrderPaid{OrderID: orderID}); err != nil {
			span.RecordError(err)
			span.SetStatus(codes.Error, err.Error())
			return err
		}
		return nil
	case domain.StatusFailed, domain.StatusCancelled:
		return nil
	case domain.StatusProcessing:
		ok, err := s.orderRepo.TransitionOrderStatus(ctx, order.ID,
			domain.StatusProcessing, domain.StatusPaid, time.Now().UTC())
		if err != nil {
			span.RecordError(err)
			span.SetStatus(codes.Error, err.Error())
			return err
		}
		if !ok {
			return s.handleSagaConflict(ctx, orderID, domain.StatusPaid, "")
		}
		if err := s.publisher.PublishOrderPaid(ctx, domain.OrderPaid{OrderID: order.ID}); err != nil {
			span.RecordError(err)
			span.SetStatus(codes.Error, err.Error())
			return err
		}
		return nil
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
	ctx, span := tracer.Start(ctx, "OrderSagaService.PaymentFailed",
		trace.WithAttributes(
			attribute.String("order.id", orderID.String()),
			attribute.String("order.failure_reason", reason),
		),
	)
	defer span.End()

	order, err := s.orderRepo.GetOrderByID(ctx, orderID)
	if err != nil {
		if !errors.Is(err, domain.ErrOrderNotFound) {
			span.RecordError(err)
			span.SetStatus(codes.Error, err.Error())
		}
		return err
	}
	span.SetAttributes(attribute.String("order.status", order.Status.String()))

	switch order.Status {
	case domain.StatusFailed:
		if err := s.publisher.PublishOrderFailed(ctx, domain.OrderFailed{OrderID: orderID, Reason: reason}); err != nil {
			span.RecordError(err)
			span.SetStatus(codes.Error, err.Error())
			return err
		}
		return nil
	case domain.StatusPaid, domain.StatusCancelled:
		return nil
	case domain.StatusProcessing:
		ok, err := s.orderRepo.TransitionOrderStatus(ctx, order.ID,
			domain.StatusProcessing, domain.StatusFailed, time.Now().UTC())
		if err != nil {
			span.RecordError(err)
			span.SetStatus(codes.Error, err.Error())
			return err
		}
		if !ok {
			return s.handleSagaConflict(ctx, orderID, domain.StatusFailed, reason)
		}
		if err := s.publisher.PublishOrderFailed(ctx, domain.OrderFailed{OrderID: order.ID, Reason: reason}); err != nil {
			span.RecordError(err)
			span.SetStatus(codes.Error, err.Error())
			return err
		}
		return nil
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
	ctx, span := tracer.Start(ctx, "OrderSagaService.handleSagaConflict",
		trace.WithAttributes(
			attribute.String("order.id", orderID.String()),
			attribute.String("order.target_status", target.String()),
		),
	)
	defer span.End()

	order, err := s.orderRepo.GetOrderByID(ctx, orderID)
	if err != nil {
		if !errors.Is(err, domain.ErrOrderNotFound) {
			span.RecordError(err)
			span.SetStatus(codes.Error, err.Error())
		}
		return err
	}
	span.SetAttributes(attribute.String("order.status", order.Status.String()))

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
	ctx, span := tracer.Start(ctx, "OrderSagaService.publishOutcome",
		trace.WithAttributes(
			attribute.String("order.id", orderID.String()),
			attribute.String("order.status", status.String()),
		),
	)
	defer span.End()

	switch status {
	case domain.StatusPaid:
		if err := s.publisher.PublishOrderPaid(ctx, domain.OrderPaid{OrderID: orderID}); err != nil {
			span.RecordError(err)
			span.SetStatus(codes.Error, err.Error())
			return err
		}
		return nil
	case domain.StatusFailed:
		if err := s.publisher.PublishOrderFailed(ctx, domain.OrderFailed{OrderID: orderID, Reason: reason}); err != nil {
			span.RecordError(err)
			span.SetStatus(codes.Error, err.Error())
			return err
		}
		return nil
	default:
		err := fmt.Errorf("order-saga: unexpected outcome status %q", status)
		span.RecordError(err)
		span.SetStatus(codes.Error, err.Error())
		return err
	}
}
