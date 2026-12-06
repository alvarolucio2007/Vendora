package postgres

import (
	"context"
	"log"
	"time"
	"uuid"

	"github.com/alvarolucio2007/vendora/internal/adapters/outbound/postgres/postgresdb"
	"github.com/alvarolucio2007/vendora/internal/domain"
	"github.com/alvarolucio2007/vendora/internal/platform"
	ports "github.com/alvarolucio2007/vendora/internal/ports/outbound"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"
)

var _ ports.OrderRepository = (*OrderRepo)(nil)

type OrderRepo struct {
	pool    *pgxpool.Pool
	queries *postgresdb.Queries
}
func NewOrderRepo(pool *pgxpool.Pool)*OrderRepo{
	return &OrderRepo{
		pool:pool,
		queries: postgresdb.New(pool),
	}
}

// CreateOrder implements [ports.OrderRepository].
func (o *OrderRepo) CreateOrder(ctx context.Context, order domain.Order) error {
	ctx, cancel := context.WithTimeout(ctx, platform.PostgresQueryTimeout)
	defer cancel()

	tx, err := o.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer func(){
		if err:=tx.Rollback(ctx);err!=nil{
			log.Printf("error while rolling back: %v",err)
		}
	}()

	qtx := o.queries.WithTx(tx)

	params := postgresdb.CreateOrderParams{
		ID:         order.ID,
		UserID:     order.UserID,
		Status:     order.Status.String(),
		TotalCents: order.TotalCents,
		CreatedAt:  pgtype.Timestamptz{Time: order.CreatedAt, Valid: true},
	}
	if err := qtx.CreateOrder(ctx, params); err != nil {
		return err
	}

	for _, item := range order.Items {
		itemParams := postgresdb.CreateOrderItemParams{
			ID:             item.ID,
			OrderID:        order.ID,
			ProductID:      item.ProductID,
			ProductName:    item.ProductName,
			Sku:            pgtype.Text{String: item.SKU, Valid: item.SKU != ""},
			Quantity:       int32(item.Quantity),
			UnitPriceCents: item.UnitPriceCents,
			CreatedAt:      pgtype.Timestamptz{Time: time.Now(), Valid: true},
		}
		if err := qtx.CreateOrderItem(ctx, itemParams); err != nil {
			return err
		}
	}
	return tx.Commit(ctx)
}

// DeleteOrder implements [ports.OrderRepository].
func (o *OrderRepo) DeleteOrder(ctx context.Context, orderID uuid.UUID) error {
	ctx, cancel := context.WithTimeout(ctx, platform.PostgresQueryTimeout)
	defer cancel()
	if err:=o.queries.DeleteOrder(ctx,orderID);err!=nil{
		return err
	}
	return nil
}

// GetOrderByID implements [ports.OrderRepository].
func (o *OrderRepo) GetOrderByID(ctx context.Context, orderID uuid.UUID) (domain.Order, error) {
	ctx, cancel := context.WithTimeout(ctx, platform.PostgresQueryTimeout)
	defer cancel()

	pgOrder, err := o.queries.GetOrderByID(ctx, orderID)
	if err != nil {
		return domain.Order{}, err
	}

	pgItems, err := o.queries.GetOrderItemsByOrderID(ctx, orderID)
	if err != nil {
		return domain.Order{}, err
	}

	items := make([]domain.OrderItem, 0, len(pgItems))
	for _, pi := range pgItems {
		items = append(items, domain.OrderItem{
			ID:             pi.ID,
			ProductID:      pi.ProductID,
			ProductName:    pi.ProductName,
			SKU:            pi.Sku.String,
			Quantity:       int(pi.Quantity),
			UnitPriceCents: pi.UnitPriceCents,
		})
	}

	var updatedAt *time.Time
	if pgOrder.UpdatedAt != nil {
		updatedAt = *pgOrder.UpdatedAt
	}

	status, err := domain.ToStatus(pgOrder.Status)
	if err!=nil{
		return domain.Order{},err
	}

	return domain.Order{
		ID:         pgOrder.ID,
		UserID:     pgOrder.UserID,
		Status:     status,
		TotalCents: pgOrder.TotalCents,
		Items:      items,
		CreatedAt:  pgOrder.CreatedAt.Time,
		UpdatedAt:  updatedAt,
	}, nil
}

// GetOrdersByUserID implements [ports.OrderRepository].
func (o *OrderRepo) GetOrdersByUserID(ctx context.Context, userID uuid.UUID) ([]domain.Order, error) {
	ctx, cancel := context.WithTimeout(ctx, platform.PostgresQueryTimeout)
	defer cancel()
	pgOrders,err:=o.queries.GetOrdersByUserID(ctx,userID)
	if err!=nil{
		return nil,err
	}
	orders:=make([]domain.Order,0,len(pgOrders))
	for _,pgOrder:=range pgOrders{
		status,err:=domain.ToStatus(pgOrder.Status)
		if err!=nil{
			return nil,err
		}
		var updatedAt *time.Time
			if pgOrder.UpdatedAt != nil {
				updatedAt = *pgOrder.UpdatedAt
			}
		order:=domain.Order{
			ID:pgOrder.ID,
			UserID: pgOrder.UserID,
			Status: status,
			TotalCents: pgOrder.TotalCents,
			CreatedAt: pgOrder.CreatedAt.Time,
			UpdatedAt: updatedAt,
		}
		orders = append(orders, order)
	}
	return orders,nil
}

// UpdateOrder implements [ports.OrderRepository].
func (o *OrderRepo) UpdateOrder(ctx context.Context, order domain.Order) error {
	ctx, cancel := context.WithTimeout(ctx, platform.PostgresQueryTimeout)
	defer cancel()
	if err:=o.queries.UpdateOrder(ctx,postgresdb.UpdateOrderParams{
		ID: order.ID,
		UserID: order.UserID,
		Status:order.Status.String(),
		TotalCents: order.TotalCents,
		UpdatedAt: &order.UpdatedAt,
	});err!=nil{
		return err
	}
	return nil
}

// UpdateStatusOrder implements [ports.OrderRepository].
func (o *OrderRepo) UpdateStatusOrder(ctx context.Context, orderID uuid.UUID, orderStatus domain.OrderStatus) error {
	ctx, cancel := context.WithTimeout(ctx, platform.PostgresQueryTimeout)
	defer cancel()
	if err:=o.queries.UpdateStatusOrder(ctx,postgresdb.UpdateStatusOrderParams{
		ID:orderID,
		Status: orderStatus.String(),
	});err!=nil{
		return err
	}
	return nil
}
