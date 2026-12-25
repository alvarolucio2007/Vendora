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
	ctx, span := tracer.Start(ctx, "PaymentService.Process",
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
	span.SetAttributes(
		attribute.String("order.status", order.Status.String()),
		attribute.Int64("payment.amount_cents", order.TotalCents),
	)

	switch order.Status {
	case domain.StatusPaid, domain.StatusFailed, domain.StatusCancelled:
		return nil
	case domain.StatusPending:
		if !domain.StatusPending.CanTransitionTo(domain.StatusProcessing) {
			err := domain.ErrInvalidTransition
			span.RecordError(err)
			span.SetStatus(codes.Error, err.Error())
			return err
		}
		won, err := s.orderRepo.TransitionOrderStatus(ctx, orderID, domain.StatusPending, domain.StatusProcessing, time.Now().UTC())
		if err != nil {
			span.RecordError(err)
			span.SetStatus(codes.Error, err.Error())
			return err
		}
		if !won {
			return domain.ErrOrderAlreadyProcessing
		}
	case domain.StatusProcessing:
	default:
		err := domain.ErrUnexpectedOrderStatus
		span.RecordError(err)
		span.SetStatus(codes.Error, err.Error())
		return err
	}

	attempt := domain.NewPendingPaymentAttempt(orderID, order.TotalCents)
	attempt, err = s.paymentRepo.UpsertPending(ctx, attempt)
	if err != nil {
		span.RecordError(err)
		span.SetStatus(codes.Error, err.Error())
		return err
	}
	span.SetAttributes(
		attribute.String("payment.attempt_id", attempt.ID.String()),
		attribute.String("payment.attempt_status", attempt.Status.String()),
	)

	switch attempt.Status {
	case domain.PaymentAttemptSucceeded:
		if err := s.publisher.PublishPaymentSucceeded(ctx, domain.PaymentSucceeded{
			OrderID: orderID, ChargeID: attempt.GatewayChargeID,
		}); err != nil {
			span.RecordError(err)
			span.SetStatus(codes.Error, err.Error())
			return err
		}
		return nil
	case domain.PaymentAttemptFailed:
		if err := s.publisher.PublishPaymentFailed(ctx, domain.PaymentFailed{
			OrderID: orderID, Reason: attempt.FailureReason,
		}); err != nil {
			span.RecordError(err)
			span.SetStatus(codes.Error, err.Error())
			return err
		}
		return nil
	}
	chargeID, err := s.gateway.Charge(ctx, orderID, attempt.AmountCents, attempt.IdempotencyKey)
	if err != nil {
		if _, mErr := s.paymentRepo.MarkFailed(ctx, attempt.ID, err.Error(), time.Now().UTC()); mErr != nil {
			joined := errors.Join(
				fmt.Errorf("payment: gateway charge: %w", err),
				fmt.Errorf("payment: mark failed: %w", mErr),
			)
			span.RecordError(joined)
			span.SetStatus(codes.Error, joined.Error())
			return joined
		}
		if err := s.publisher.PublishPaymentFailed(ctx, domain.PaymentFailed{
			OrderID: orderID, Reason: err.Error(),
		}); err != nil {
			span.RecordError(err)
			span.SetStatus(codes.Error, err.Error())
			return err
		}
		return nil
	}

	if _, err := s.paymentRepo.MarkSucceeded(ctx, attempt.ID, chargeID, time.Now().UTC()); err != nil {
		span.RecordError(err)
		span.SetStatus(codes.Error, err.Error())
		return err
	}
	if err := s.publisher.PublishPaymentSucceeded(ctx, domain.PaymentSucceeded{
		OrderID: orderID, ChargeID: chargeID,
	}); err != nil {
		span.RecordError(err)
		span.SetStatus(codes.Error, err.Error())
		return err
	}
	return nil
}
