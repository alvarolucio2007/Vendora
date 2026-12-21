package service

import (
	"context"
	"errors"
	"fmt"
	"time"
	"uuid"

	"github.com/alvarolucio2007/vendora/internal/domain"
	ports "github.com/alvarolucio2007/vendora/internal/ports/outbound"
)

// PaymentService orchestrates payment processing for orders using
// idempotent attempt persistence, an external payment gateway, and domain
// event publishing.
//
// It depends on the outbound ports [ports.OrderRepository],
// [ports.PaymentRepository], [ports.PaymentGateway], and
// [ports.EventPublisher] only, keeping it decoupled from concrete adapters.
type PaymentService struct {
	orderRepo   ports.OrderRepository
	paymentRepo ports.PaymentRepository
	gateway     ports.PaymentGateway
	publisher   ports.EventPublisher
}

// NewPaymentService wires the outbound ports required by [PaymentService].
//
// All ports are mandatory: passing nil for any dependency yields a service
// that panics when that port is invoked.
func NewPaymentService(order ports.OrderRepository, payment ports.PaymentRepository, gateway ports.PaymentGateway, publisher ports.EventPublisher) *PaymentService {
	return &PaymentService{order, payment, gateway, publisher}
}

// Process executes the idempotent payment workflow for the order identified
// by orderID.
//
// It loads the order via [ports.OrderRepository.GetOrderByID] and short-circuits
// with nil when the order is already in a terminal state
// ([domain.StatusPaid], [domain.StatusFailed], or [domain.StatusCancelled]).
// For [domain.StatusPending], it validates and atomically transitions the
// order to [domain.StatusProcessing] via
// [ports.OrderRepository.TransitionOrderStatus]; [domain.StatusProcessing]
// proceeds directly, and any other status returns
// [domain.ErrUnexpectedOrderStatus].
//
// After securing the order state, it creates or retrieves a pending
// [domain.PaymentAttempt] via [ports.PaymentRepository.UpsertPending]. If the
// attempt is already succeeded or failed, it republishes the corresponding
// domain event ([domain.PaymentSucceeded] or [domain.PaymentFailed]) and
// returns. Otherwise, it charges through [ports.PaymentGateway.Charge],
// marks the attempt failed or succeeded in [ports.PaymentRepository], and
// publishes the matching event.
//
// Returns [domain.ErrInvalidTransition] if transitioning from
// [domain.StatusPending] to [domain.StatusProcessing] is disallowed.
// Returns [domain.ErrOrderAlreadyProcessing] if another worker won the
// transition to [domain.StatusProcessing].
// Returns [domain.ErrUnexpectedOrderStatus] for unrecognized order statuses.
// Returns joined gateway and mark-failed errors if charging fails and
// persisting the failed attempt also errors.
// Returns any error from the underlying repository, gateway, or publisher
// ports.
func (s *PaymentService) Process(ctx context.Context, orderID uuid.UUID) error {
	order, err := s.orderRepo.GetOrderByID(ctx, orderID)
	if err != nil {
		return err
	}

	switch order.Status {
	case domain.StatusPaid, domain.StatusFailed, domain.StatusCancelled:
		return nil
	case domain.StatusPending:
		if !domain.StatusPending.CanTransitionTo(domain.StatusProcessing) {
			return domain.ErrInvalidTransition
		}
		won, err := s.orderRepo.TransitionOrderStatus(ctx, orderID, domain.StatusPending, domain.StatusProcessing, time.Now().UTC())
		if err != nil {
			return err
		}
		if !won {
			return domain.ErrOrderAlreadyProcessing
		}
	case domain.StatusProcessing:
	default:
		return domain.ErrUnexpectedOrderStatus
	}

	attempt := domain.NewPendingPaymentAttempt(orderID, order.TotalCents)
	attempt, err = s.paymentRepo.UpsertPending(ctx, attempt)
	if err != nil {
		return err
	}

	switch attempt.Status {
	case domain.PaymentAttemptSucceeded:
		return s.publisher.PublishPaymentSucceeded(ctx, domain.PaymentSucceeded{
			OrderID: orderID, ChargeID: attempt.GatewayChargeID,
		})
	case domain.PaymentAttemptFailed:
		return s.publisher.PublishPaymentFailed(ctx, domain.PaymentFailed{
			OrderID: orderID, Reason: attempt.FailureReason,
		})
	}
	chargeID, err := s.gateway.Charge(ctx, orderID, attempt.AmountCents, attempt.IdempotencyKey)
	if err != nil {
		if _, mErr := s.paymentRepo.MarkFailed(ctx, attempt.ID, err.Error(), time.Now().UTC()); mErr != nil {
			return errors.Join(
				fmt.Errorf("payment: gateway charge: %w", err),
				fmt.Errorf("payment: mark failed: %w", mErr),
			)
		}
		return s.publisher.PublishPaymentFailed(ctx, domain.PaymentFailed{
			OrderID: orderID, Reason: err.Error(),
		})
	}

	if _, err := s.paymentRepo.MarkSucceeded(ctx, attempt.ID, chargeID, time.Now().UTC()); err != nil {
		return err
	}
	return s.publisher.PublishPaymentSucceeded(ctx, domain.PaymentSucceeded{
		OrderID: orderID, ChargeID: chargeID,
	})
}
