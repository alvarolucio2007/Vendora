package domain

import "uuid"

type OrderCreated struct {
	OrderID uuid.UUID
}
