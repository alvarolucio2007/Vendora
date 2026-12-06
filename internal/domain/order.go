package domain

import (
	"fmt"
	"time"
	"uuid"
)

type OrderStatus int

const (
	StatusPending OrderStatus = iota
	StatusPaid
	StatusCancelled
	StatusFailed
)

type Order struct {
	ID         uuid.UUID
	UserID     uuid.UUID
	Status     OrderStatus
	TotalCents int64
	CreatedAt  time.Time
	UpdatedAt  *time.Time
}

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
