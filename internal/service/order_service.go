package service

import (
	"context"
	"errors"
	"log"
	"time"
	"uuid"

	"github.com/alvarolucio2007/vendora/internal/domain"
	ports "github.com/alvarolucio2007/vendora/internal/ports/outbound"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/codes"
	"go.opentelemetry.io/otel/trace"
)

// OrderService orchestrates order-related use cases: creation, lookup,
// update, status transitions and deletion.
//
// It depends on the outbound port [ports.OrderRepository] only and does not
// know about concrete adapters, keeping it implementation-agnostic.
type OrderService struct {
	repo      ports.OrderRepository
	publisher ports.EventPublisher
}

// NewOrderService wires the outbound port required by [OrderService].
//
// The repository is mandatory: passing nil yields a service that panics on
// the first method call.
func NewOrderService(repo ports.OrderRepository, publisher ports.EventPublisher) *OrderService {
	return &OrderService{repo: repo, publisher: publisher}
}

// CreateOrderPayload carries the raw input for [OrderService.CreateOrder].
//
// [CreateOrderPayload.Status] must be one of the strings accepted by
// [domain.ToStatus]. [CreateOrderPayload.Items] may be empty or nil; the
// resulting order is still persisted.
type CreateOrderPayload struct {
	UserID     uuid.UUID
	Status     string
	TotalCents int64
	Items      []CreateOrderItemPayload
}

// CreateOrderItemPayload carries the raw input for a single item in
// [CreateOrderPayload].
//
// [CreateOrderItemPayload.Quantity] and
// [CreateOrderItemPayload.UnitPriceCents] are persisted as supplied; callers
// are responsible for validating those values.
type CreateOrderItemPayload struct {
	ProductID      uuid.UUID
	ProductName    string
	SKU            string
	Quantity       int32
	UnitPriceCents int64
}

// CreateOrder implements the order-creation use case.
//
// It validates [CreateOrderPayload.Status] through [domain.ToStatus],
// generates a UUIDv7 for the order and for each item, stamps
// [domain.Order.CreatedAt] with the current time, and persists the aggregate
// through [ports.OrderRepository.CreateOrder].
// It rejects a negative [CreateOrderPayload.TotalCents].
//
// The returned [uuid.UUID] is the generated order ID; callers use it to build
// location headers or immediate follow-up lookups.
//
// Returns [domain.ErrInvalidInput] if TotalCents is negative.
// Returns [domain.ErrInvalidStatus] when the status string does not map to a
// valid [domain.OrderStatus].
//
// Returns an error from the repository if persistence fails, including
// [domain.ErrUserNotFound] when [CreateOrderPayload.UserID] does not exist.
func (o *OrderService) CreateOrder(ctx context.Context, payload CreateOrderPayload) (uuid.UUID, error) {
	ctx, span := tracer.Start(ctx, "OrderService.CreateOrder",
		trace.WithAttributes(
			attribute.String("user.id", payload.UserID.String()),
			attribute.Int64("order.total_cents", payload.TotalCents),
			attribute.Int("order.items_count", len(payload.Items)),
		),
	)
	defer span.End()

	if payload.TotalCents < 0 {
		return uuid.Nil(), domain.ErrInvalidInput
	}
	orderStatus, err := domain.ToStatus(payload.Status)
	if err != nil {
		return uuid.Nil(), domain.ErrInvalidStatus
	}
	orderID := uuid.NewV7()
	span.SetAttributes(
		attribute.String("order.id", orderID.String()),
		attribute.String("order.status", orderStatus.String()),
	)

	order := domain.Order{
		ID:         orderID,
		UserID:     payload.UserID,
		Status:     orderStatus,
		TotalCents: payload.TotalCents,
		CreatedAt:  time.Now(),
	}
	orderItems := make([]domain.OrderItem, 0, len(payload.Items))
	for _, item := range payload.Items {
		orderItem := domain.OrderItem{
			ID:             uuid.NewV7(),
			ProductID:      item.ProductID,
			ProductName:    item.ProductName,
			SKU:            item.SKU,
			Quantity:       item.Quantity,
			UnitPriceCents: item.UnitPriceCents,
		}
		orderItems = append(orderItems, orderItem)
	}
	order.Items = orderItems
	if err := o.repo.CreateOrder(ctx, order); err != nil {
		if !errors.Is(err, domain.ErrUserNotFound) {
			span.RecordError(err)
			span.SetStatus(codes.Error, err.Error())
		}
		return uuid.Nil(), err
	}
	if err := o.publisher.PublishOrderCreated(ctx, domain.OrderCreated{OrderID: order.ID}); err != nil {
		span.RecordError(err)
		log.Printf("order %s: failed to publish order.created: %v", order.ID, err)
	}
	return orderID, nil
}

// GetOrderByID returns the [domain.Order] identified by id, including its
// items.
//
// Returns [domain.ErrOrderNotFound] when no order matches the given id.
//
// Returns other errors from the repository layer.
func (o *OrderService) GetOrderByID(ctx context.Context, id uuid.UUID) (domain.Order, error) {
	ctx, span := tracer.Start(ctx, "OrderService.GetOrderByID",
		trace.WithAttributes(attribute.String("order.id", id.String())),
	)
	defer span.End()

	order, err := o.repo.GetOrderByID(ctx, id)
	if err != nil {
		if !errors.Is(err, domain.ErrOrderNotFound) {
			span.RecordError(err)
			span.SetStatus(codes.Error, err.Error())
		}
		return domain.Order{}, err
	}
	return order, nil
}

// GetOrderByUserID returns the orders returned by the repository for the given
// user ID.
//
// Returns an error if the repository fails to load the orders.
func (o *OrderService) GetOrderByUserID(ctx context.Context, id uuid.UUID) ([]domain.Order, error) {
	ctx, span := tracer.Start(ctx, "OrderService.GetOrderByUserID",
		trace.WithAttributes(attribute.String("user.id", id.String())),
	)
	defer span.End()

	orders, err := o.repo.GetOrdersByUserID(ctx, id)
	if err != nil {
		span.RecordError(err)
		span.SetStatus(codes.Error, err.Error())
		return nil, err
	}
	span.SetAttributes(attribute.Int("result.count", len(orders)))
	return orders, nil
}

// UpdateOrderPayload carries the input for [OrderService.UpdateOrder].
//
// [UpdateOrderPayload.ID] identifies the order. The zero
// [UpdateOrderPayload.UserID] is treated as unchanged. A nil or empty status
// results in the zero [domain.OrderStatus] ([domain.StatusPending]) being
// sent to the repository, and a nil [UpdateOrderPayload.TotalCents] is passed
// to the repository as zero.
type UpdateOrderPayload struct {
	ID         uuid.UUID
	UserID     *uuid.UUID
	Status     *string
	TotalCents *int64
}

// UpdateOrder implements the partial-update use case for orders.
//
// The user ID is left unchanged when it is nil or the zero UUID. A non-empty
// status is parsed with [domain.ToStatus]; nil or empty status results in
// [domain.StatusPending] being sent to the repository. A nil total becomes
// zero. Callers should therefore supply the status and total they want
// persisted rather than relying on nil to preserve their current values.
//
// [domain.Order.UpdatedAt] is set to the current time, even if all optional
// fields are omitted.
//
// Returns [domain.ErrInvalidStatus] if the supplied status is invalid, or an
// error from the repository if the update fails.
func (o *OrderService) UpdateOrder(ctx context.Context, payload UpdateOrderPayload) error {
	ctx, span := tracer.Start(ctx, "OrderService.UpdateOrder",
		trace.WithAttributes(attribute.String("order.id", payload.ID.String())),
	)
	defer span.End()

	now := time.Now()
	order := domain.Order{ID: payload.ID, UpdatedAt: &now}
	if raw := DerefOrZero(payload.UserID); raw != uuid.Nil() {
		order.UserID = raw
	}
	if payload.Status != nil && *payload.Status != "" {
		status, err := domain.ToStatus(*payload.Status)
		if err != nil {
			return err
		}
		order.Status = status
	}
	if payload.TotalCents != nil {
		order.TotalCents = *payload.TotalCents
	}
	if err := o.repo.UpdateOrder(ctx, order); err != nil {
		span.RecordError(err)
		span.SetStatus(codes.Error, err.Error())
		return err
	}
	return nil
}

// DeleteOrder removes the order identified by orderID, together with its
// items (subject to the repository's cascade behavior).
//
// The operation is idempotent from the caller's point of view: deleting an
// order that does not exist must not be reported as an error by the
// repository.
//
// Returns errors from the repository if the deletion is refused (for example,
// by a referential constraint).
func (o *OrderService) DeleteOrder(ctx context.Context, orderID uuid.UUID) error {
	ctx, span := tracer.Start(ctx, "OrderService.DeleteOrder",
		trace.WithAttributes(attribute.String("order.id", orderID.String())),
	)
	defer span.End()

	if err := o.repo.DeleteOrder(ctx, orderID); err != nil {
		span.RecordError(err)
		span.SetStatus(codes.Error, err.Error())
		return err
	}
	return nil
}

// TransitionOrderStatus validates an order status transition and applies it
// through [ports.OrderRepository] using the current UTC timestamp.
//
// Validation errors:
//   - Returns [domain.ErrInvalidOrderID] if orderID is [uuid.Nil].
//   - Returns [domain.ErrInvalidTransition] if from equals to or
//     [domain.OrderStatus.CanTransitionTo] rejects the transition.
//
// Returns repository errors as-is; otherwise returns whether the compare-and-swap
// update modified a row.
func (o *OrderService) TransitionOrderStatus(ctx context.Context, orderID uuid.UUID, from, to domain.OrderStatus) (bool, error) {
	ctx, span := tracer.Start(ctx, "OrderService.TransitionOrderStatus",
		trace.WithAttributes(
			attribute.String("order.id", orderID.String()),
			attribute.String("order.status.from", from.String()),
			attribute.String("order.status.to", to.String()),
		),
	)
	defer span.End()

	if orderID == uuid.Nil() {
		return false, domain.ErrInvalidOrderID
	}
	if from == to {
		return false, domain.ErrInvalidTransition
	}
	if !from.CanTransitionTo(to) {
		return false, domain.ErrInvalidTransition
	}
	ok, err := o.repo.TransitionOrderStatus(ctx, orderID, from, to, time.Now().UTC())
	if err != nil {
		span.RecordError(err)
		span.SetStatus(codes.Error, err.Error())
		return false, err
	}
	span.SetAttributes(attribute.Bool("order.transitioned", ok))
	return ok, nil
}
