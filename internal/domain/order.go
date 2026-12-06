package domain

import (
	"errors"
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

var InvalidStatusError = errors.New("invalid status")

type Order struct {
	ID         uuid.UUID
	UserID     uuid.UUID
	Status     OrderStatus
	TotalCents int64
	Items []OrderItem
	CreatedAt  time.Time
	UpdatedAt  *time.Time
}
type OrderItem struct{
	ID uuid.UUID
	ProductID uuid.UUID
	ProductName string
	SKU string
	Quantity int
	UnitPriceCents int64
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
func ToStatus(status string) (OrderStatus,error){
	switch status{
		case StatusPending.String():
			return StatusPending,nil
		case StatusPaid.String():
			return StatusPaid,nil
		case StatusCancelled.String():
			return StatusCancelled,nil
		case StatusFailed.String():
			return StatusFailed,nil
	}
	return StatusFailed,InvalidStatusError
}
