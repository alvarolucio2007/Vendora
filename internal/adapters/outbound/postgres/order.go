package postgres

import (
	"context"
	"errors"
	"log"
	"time"
	"uuid"

	"github.com/alvarolucio2007/vendora/internal/adapters/outbound/postgres/postgresdb"
	"github.com/alvarolucio2007/vendora/internal/domain"
	"github.com/alvarolucio2007/vendora/internal/platform"
	ports "github.com/alvarolucio2007/vendora/internal/ports/outbound"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"
)

var _ ports.OrderRepository = (*OrderRepo)(nil)

type OrderRepo struct {
	pool    *pgxpool.Pool
	queries *postgresdb.Queries
}
// NewOrderRepo returns a [ports.OrderRepository] backed by the given PostgreSQL pool.
func NewOrderRepo(pool *pgxpool.Pool)*OrderRepo{
	return &OrderRepo{
		pool:pool,
		queries: postgresdb.New(pool),
	}
}

// CreateOrder implements [ports.OrderRepository].
//
// CreateOrder inserts an order and its items atomically in a single transaction.
// If any item fails to insert, the whole transaction is rolled back and no
// order is persisted. Rollback failures are logged but do not override the
// original insertion error returned to the caller.
//
// [domain.Order] is expected to have [domain.Order.ID], [domain.Order.UserID],
// [domain.Order.Status], [domain.Order.TotalCents], [domain.Order.CreatedAt]
// and [domain.Order.Items] populated. Each [domain.OrderItem] must have its own
// [domain.OrderItem.ID] and [domain.OrderItem.ProductID].
//
// [domain.Order.UpdatedAt] is intentionally ignored on creation: the underlying
// INSERT does not touch the updated_at column, so the value returned by
// [OrderRepo.GetOrderByID] will be nil until [OrderRepo.UpdateOrder] is called.
//
// Returns DB errors if the query fails.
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
//
// DeleteOrder removes the order identified by orderID from the DB.
//
// If the order has items and the order_items foreign key is configured with
// ON DELETE CASCADE, the items are removed as well.
//
// Deleting a non-existent order is not an error; the method returns nil.
//
// Returns DB errors if the query fails.
func (o *OrderRepo) DeleteOrder(ctx context.Context, orderID uuid.UUID) error {
	ctx, cancel := context.WithTimeout(ctx, platform.PostgresQueryTimeout)
	defer cancel()
	if err:=o.queries.DeleteOrder(ctx,orderID);err!=nil{
		return err
	}
	return nil
}

// GetOrderByID implements [ports.OrderRepository].
//
// GetOrderByID fetches an order and its items from the DB and maps them to
// [domain.Order]. The returned [domain.Order.Items] is guaranteed to be a
// non-nil slice, empty when the order has no items.
//
// Can return [domain.ErrOrderNotFound] when no order matches orderID.
// Can return [domain.ErrItemsNotFound] when the order exists but its items
// cannot be fetched (unexpected, since items are optional).
// Can return [domain.ErrInvalidStatus] if the stored status string is unknown.
//
// Returns other DB errors if the query fails.
func (o *OrderRepo) GetOrderByID(ctx context.Context, orderID uuid.UUID) (domain.Order, error) {
	ctx, cancel := context.WithTimeout(ctx, platform.PostgresQueryTimeout)
	defer cancel()

	pgOrder, err := o.queries.GetOrderByID(ctx, orderID)
	if err != nil {
		if errors.Is(err,pgx.ErrNoRows){
			return domain.Order{},domain.ErrOrderNotFound
		}
		return domain.Order{}, err
	}

	pgItems, err := o.queries.GetOrderItemsByOrderID(ctx, orderID)
	if err != nil {
		if errors.Is(err,pgx.ErrNoRows){
			return domain.Order{},domain.ErrItemsNotFound
		}
		return domain.Order{}, err
	}

	items := make([]domain.OrderItem, 0, len(pgItems))
	for _, pi := range pgItems {
		items = append(items, domain.OrderItem{
			ID:             pi.ID,
			ProductID:      pi.ProductID,
			ProductName:    pi.ProductName,
			SKU:            pi.Sku.String,
			Quantity:       int32(pi.Quantity),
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
//
// GetOrdersByUserID fetches all orders belonging to userID and maps them to
// [domain.Order]. The [domain.Order.Items] field is not populated by this
// method; use [OrderRepo.GetOrderByID] if items are needed.
//
// Returns an empty (non-nil) slice if the user has no orders. A non-existent
// user yields an empty slice, not an error.
//
// Can return [domain.ErrOrderNotFound] if the query returns no rows (this is
// unusual since it is a list query, but mapped for consistency).
// Can return [domain.ErrInvalidStatus] if any stored status is unknown.
//
// Returns other DB errors if the query fails.
func (o *OrderRepo) GetOrdersByUserID(ctx context.Context, userID uuid.UUID) ([]domain.Order, error) {
	ctx, cancel := context.WithTimeout(ctx, platform.PostgresQueryTimeout)
	defer cancel()
	pgOrders,err:=o.queries.GetOrdersByUserID(ctx,userID)
	if err!=nil{
		if errors.Is(err,pgx.ErrNoRows){
			return nil,domain.ErrOrderNotFound
		}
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
//
// UpdateOrder updates the order identified by [domain.Order.ID] with the fields
// from [domain.Order]: user_id, status, total_cents, and updated_at. Items are
// not touched by this method; use [OrderRepo.CreateOrder] to persist items on
// creation.
//
// The underlying SQL uses COALESCE-based partial updates: passing a zero-value
// field (such as uuid.Nil() for [domain.Order.UserID], an empty string for
// [domain.Order.Status], or 0 for [domain.Order.TotalCents]) signals "leave
// unchanged" at the database level. Because of this, it is not possible to
// clear a nullable column to NULL through this method; the adapter SQL would
// need to be adjusted to support that distinction.
//
// [domain.Order.UpdatedAt] is always written to the updated_at column.
//
// Can return [domain.ErrOrderNotFound] if no order matches [domain.Order.ID].
// Returns other DB errors if the query fails, including foreign key violations
// when [domain.Order.UserID] does not reference an existing user.
func (o *OrderRepo) UpdateOrder(ctx context.Context, order domain.Order) error {
	ctx, cancel := context.WithTimeout(ctx, platform.PostgresQueryTimeout)
	defer cancel()
	if err := o.queries.UpdateOrder(ctx, postgresdb.UpdateOrderParams{
		ID:        order.ID,
		Column1:   order.UserID,
		Column2:   order.Status.String(),
		Column3:   order.TotalCents,
		UpdatedAt: &order.UpdatedAt,
	}); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return domain.ErrOrderNotFound
		}
		return err
	}
	return nil
}

// UpdateStatusOrder implements [ports.OrderRepository].
//
// UpdateStatusOrder updates only the status column of the order identified by
// orderID. Other columns, including updated_at, are left untouched.
//
// Can return [domain.ErrOrderNotFound] if no order matches orderID.
// Returns other DB errors if the query fails.
func (o *OrderRepo) UpdateStatusOrder(ctx context.Context, orderID uuid.UUID, orderStatus domain.OrderStatus) error {
	ctx, cancel := context.WithTimeout(ctx, platform.PostgresQueryTimeout)
	defer cancel()
	if err := o.queries.UpdateStatusOrder(ctx, postgresdb.UpdateStatusOrderParams{
		ID:     orderID,
		Status: orderStatus.String(),
	}); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return domain.ErrOrderNotFound
		}
		return err
	}
	return nil
}
