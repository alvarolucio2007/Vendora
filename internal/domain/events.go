package domain

import "uuid"

// OrderCreated is the domain event emitted when a new order is created.
type OrderCreated struct {
	OrderID uuid.UUID
}

// OrderPaid is the domain event emitted when payment for an order succeeds.
type OrderPaid struct {
	OrderID uuid.UUID
}

// OrderFailed is the domain event emitted when an order fails during
// processing or payment.
type OrderFailed struct {
	OrderID uuid.UUID
	Reason  string
}
