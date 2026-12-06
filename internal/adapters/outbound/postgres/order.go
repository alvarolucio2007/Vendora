package postgres

import (
	"context"
	"github.com/alvarolucio2007/vendora/internal/adapters/outbound/postgres/postgresdb"
	"github.com/alvarolucio2007/vendora/internal/domain"
	ports "github.com/alvarolucio2007/vendora/internal/ports/outbound"
	"github.com/jackc/pgx/v5/pgxpool"
	"uuid"
)

var _ ports.OrderRepository = (*OrderRepo)(nil)

type OrderRepo struct {
	pool    *pgxpool.Pool
	queries *postgresdb.Queries
}

// CreateOrder implements [ports.OrderRepository].
func (o *OrderRepo) CreateOrder(ctx context.Context, order domain.Order) error {
	panic("unimplemented")
}

// DeleteOrder implements [ports.OrderRepository].
func (o *OrderRepo) DeleteOrder(ctx context.Context, orderID uuid.UUID) error {
	panic("unimplemented")
}

// GetOrderByID implements [ports.OrderRepository].
func (o *OrderRepo) GetOrderByID(ctx context.Context, orderID uuid.UUID) (domain.Order, error) {
	panic("unimplemented")
}

// GetOrdersByUserID implements [ports.OrderRepository].
func (o *OrderRepo) GetOrdersByUserID(ctx context.Context, userID uuid.UUID) ([]domain.Order, error) {
	panic("unimplemented")
}

// UpdateOrder implements [ports.OrderRepository].
func (o *OrderRepo) UpdateOrder(ctx context.Context, order domain.Order) error {
	panic("unimplemented")
}

// UpdateStatusOrder implements [ports.OrderRepository].
func (o *OrderRepo) UpdateStatusOrder(ctx context.Context, orderID uuid.UUID, orderStatus domain.OrderStatus) error {
	panic("unimplemented")
}
