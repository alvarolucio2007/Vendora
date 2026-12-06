package ports

import (
	"context"
	"uuid"

	"github.com/alvarolucio2007/vendora/internal/domain"
)
type OrderRepository interface{
	CreateOrder(ctx context.Context, order domain.Order) error
	GetOrderByID(ctx context.Context, orderID uuid.UUID) (domain.Order,error)
	GetOrdersByUserID(ctx context.Context, userID uuid.UUID) ([]domain.Order,error)
	UpdateOrder(ctx context.Context, order domain.Order) error
	UpdateStatusOrder(ctx context.Context, orderID uuid.UUID, orderStatus domain.OrderStatus) error
	DeleteOrder(ctx context.Context, orderID uuid.UUID) error
}
