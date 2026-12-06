package ports

import (
	"context"
	"uuid"

	"github.com/alvarolucio2007/vendora/internal/domain"
)

// OrderRepository is the outbound port for persisting and querying [domain.Order]
// aggregates.
//
// Implementations live in the adapters layer (e.g. PostgreSQL, in-memory, mocks)
// and must not leak their storage details to callers: every method works with
// [domain.Order] and [domain.OrderItem] only, and reports failures as plain
// errors (optionally wrapping domain sentinel errors such as
// [domain.ErrInvalidStatus]).
//
// All methods honor the caller's [context.Context]: cancellation must abort
// the underlying operation and leave the repository in a consistent state.
type OrderRepository interface {
	// CreateOrder persists an order together with all of its items.
	//
	// The operation is atomic: either the order and every item are persisted,
	// or nothing is. Callers must populate [domain.Order.ID],
	// [domain.Order.UserID], [domain.Order.Status], [domain.Order.TotalCents],
	// [domain.Order.CreatedAt], and provide an [domain.OrderItem.ID] and
	// [domain.OrderItem.ProductID] for each item.
	//
	// [domain.Order.UpdatedAt] is a persistence concern and its handling is
	// implementation-defined; see the concrete adapter's documentation.
	//
	// Returns an error if the order or any of its items cannot be persisted,
	// if a uniqueness or referential constraint is violated, or if the
	// context is done.
	CreateOrder(ctx context.Context, order domain.Order) error

	// GetOrderByID returns the order identified by orderID, including its
	// items.
	//
	// [domain.Order.Items] is always a non-nil slice, empty when the order has
	// no items. [domain.Order.UpdatedAt] is nil when the order has never been
	// updated since creation.
	//
	// Returns an error if the order does not exist, if it cannot be fully
	// loaded, or if the context is done.
	GetOrderByID(ctx context.Context, orderID uuid.UUID) (domain.Order, error)

	// GetOrdersByUserID returns all orders owned by userID.
	//
	// The returned slice is empty (never nil) when the user has no orders. A
	// user that does not exist also yields an empty slice, not an error: the
	// contract is "return what is there", not "assert the user exists".
	//
	// Items are not required to be populated by this method; callers that need
	// the full aggregate must follow up with [OrderRepository.GetOrderByID].
	//
	// Returns an error if the query fails or if the context is done.
	GetOrdersByUserID(ctx context.Context, userID uuid.UUID) ([]domain.Order, error)

	// UpdateOrder replaces the mutable fields of an existing order.
	//
	// The order is identified by [domain.Order.ID]. Fields updated by this
	// method are implementation-defined, but at minimum the order's
	// [domain.Order.UserID], [domain.Order.Status] and [domain.Order.TotalCents]
	// must be persisted. Items are not replaced by this method.
	//
	// Returns an error if the order does not exist, if a referential or
	// domain constraint is violated, or if the context is done. Whether a
	// missing order is an error is implementation-defined; adapters that
	// choose to make it an error should document it explicitly.
	UpdateOrder(ctx context.Context, order domain.Order) error

	// UpdateStatusOrder changes only the status of the order identified by
	// orderID. All other fields are left untouched.
	//
	// This is the recommended entry point for state transitions such as
	// pending → paid or pending → cancelled; it does not reload or rewrite
	// unrelated fields.
	//
	// Returns an error if the status is not a valid [domain.OrderStatus], if a
	// domain constraint is violated, or if the context is done. Whether a
	// missing order is an error is implementation-defined; adapters that
	// choose to make it an error should document it explicitly.
	UpdateStatusOrder(ctx context.Context, orderID uuid.UUID, orderStatus domain.OrderStatus) error

	// DeleteOrder removes the order identified by orderID.
	//
	// Deleting an order that does not exist is not an error: the operation is
	// idempotent from the caller's point of view.
	//
	// Whether items are removed together with the order is
	// implementation-defined; adapters that cascade deletes should document
	// that behavior.
	//
	// Returns an error if the delete is refused (e.g. because of a referential
	// constraint) or if the context is done.
	DeleteOrder(ctx context.Context, orderID uuid.UUID) error
}
