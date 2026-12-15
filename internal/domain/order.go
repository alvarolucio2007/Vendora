package domain

import (
	"errors"
	"fmt"
	"time"
	"uuid"
)

// OrderStatus represents the lifecycle state of an [Order].
//
// Valid values are [StatusPending], [StatusPaid], [StatusCancelled] and
// [StatusFailed]. The zero value is [StatusPending].
type OrderStatus int

const (
	// StatusPending is the initial state of a freshly created order.
	StatusPending OrderStatus = iota
	// StatusPaid marks an order whose payment has been confirmed.
	StatusPaid
	// StatusCancelled marks an order that was cancelled before payment.
	StatusCancelled
	// StatusFailed marks an order whose payment was rejected.
	StatusFailed
)

var (
	// ErrInvalidStatus is returned by [ToStatus] when the given string does not
	// match any valid [OrderStatus].
	ErrInvalidStatus = errors.New("invalid status")

	// ErrOrderNotFound indicates that no order with the requested identifier
	// exists.
	ErrOrderNotFound = errors.New("order not found")

	// ErrItemsNotFound indicates that no items were found for the requested
	// order.
	ErrItemsNotFound = errors.New("item not found")

	// ErrUserNotFound indicates that an order references a user that does not
	// exist.
	ErrUserNotFound = errors.New("user not found")
	// ErrConflict indicates that an order violates a uniqueness constraint.
	ErrConflict = errors.New("Conflict")
	// ErrInvalidInput indicates that order input violates a database or domain
	// constraint.
	ErrInvalidInput = errors.New("invalid input")
)

// Order represents a customer order and, when loaded individually, its items.
type Order struct {
	ID         uuid.UUID
	UserID     uuid.UUID
	Status     OrderStatus
	TotalCents int64
	Items      []OrderItem
	CreatedAt  time.Time
	UpdatedAt  *time.Time
}

// OrderItem represents a product snapshot within an [Order].
type OrderItem struct {
	ID             uuid.UUID
	ProductID      uuid.UUID
	ProductName    string
	SKU            string
	Quantity       int32
	UnitPriceCents int64
}

// String returns the database representation of the status.
//
// For unknown values, returns "status(N)" for debugging purposes. Such values
// are never accepted by [ToStatus].
func (s OrderStatus) String() string {
	switch s {
	case StatusPending:
		return "pending"
	case StatusPaid:
		return "paid"
	case StatusCancelled:
		return "cancelled"
	case StatusFailed:
		return "failed"
	default:
		return fmt.Sprintf("status(%d)", int(s))
	}
}

// ToStatus converts a serialized status string into an [OrderStatus].
//
// Returns [ErrInvalidStatus] if status is not one of "pending", "paid",
// "cancelled" or "failed". On error, the returned [OrderStatus] is
// [StatusFailed] and must not be used.
func ToStatus(status string) (OrderStatus, error) {
	switch status {
	case StatusPending.String():
		return StatusPending, nil
	case StatusPaid.String():
		return StatusPaid, nil
	case StatusCancelled.String():
		return StatusCancelled, nil
	case StatusFailed.String():
		return StatusFailed, nil
	}
	return StatusFailed, ErrInvalidStatus
}
