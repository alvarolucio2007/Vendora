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

// OrderRepo implements [ports.OrderRepository] using a PostgreSQL connection
// pool.
type OrderRepo struct {
	pool    *pgxpool.Pool
	queries *postgresdb.Queries
}

// NewOrderRepo creates an order repository backed by pool.
func NewOrderRepo(pool *pgxpool.Pool) *OrderRepo {
	return &OrderRepo{
		pool:    pool,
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
// Returns translated domain errors for recognized constraint violations and
// other database errors if the query fails.
func (o *OrderRepo) CreateOrder(ctx context.Context, order domain.Order) error {
	ctx, cancel := context.WithTimeout(ctx, platform.PostgresQueryTimeout)
	defer cancel()

	tx, err := o.pool.Begin(ctx)
	if err != nil {
		return translateOrderError(err)
	}
	defer func() {
		if err := tx.Rollback(ctx); err != nil {
			log.Printf("error while rolling back: %v", err)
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
		return translateOrderError(err)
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
			return translateOrderError(err)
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
	if err := o.queries.DeleteOrder(ctx, orderID); err != nil {
		return translateOrderError(err)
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
// Can return [domain.ErrInvalidStatus] if the stored status string is unknown.
//
// Returns other DB errors if the query fails.
func (o *OrderRepo) GetOrderByID(ctx context.Context, orderID uuid.UUID) (domain.Order, error) {
	ctx, cancel := context.WithTimeout(ctx, platform.PostgresQueryTimeout)
	defer cancel()

	pgOrder, err := o.queries.GetOrderByID(ctx, orderID)
	if err != nil {
		return domain.Order{}, translateOrderError(err)
	}

	pgItems, err := o.queries.GetOrderItemsByOrderID(ctx, orderID)
	if err != nil {
		return domain.Order{}, translateOrderError(err)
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
	if err != nil {
		return domain.Order{}, translateOrderError(err)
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
// Can return [domain.ErrInvalidStatus] if any stored status is unknown.
//
// Returns other DB errors if the query fails.
func (o *OrderRepo) GetOrdersByUserID(ctx context.Context, userID uuid.UUID) ([]domain.Order, error) {
	ctx, cancel := context.WithTimeout(ctx, platform.PostgresQueryTimeout)
	defer cancel()
	pgOrders, err := o.queries.GetOrdersByUserID(ctx, userID)
	if err != nil {
		return nil, err
	}
	orders := make([]domain.Order, 0, len(pgOrders))
	for _, pgOrder := range pgOrders {
		status, err := domain.ToStatus(pgOrder.Status)
		if err != nil {
			return nil, err
		}
		var updatedAt *time.Time
		if pgOrder.UpdatedAt != nil {
			updatedAt = *pgOrder.UpdatedAt
		}
		order := domain.Order{
			ID:         pgOrder.ID,
			UserID:     pgOrder.UserID,
			Status:     status,
			TotalCents: pgOrder.TotalCents,
			CreatedAt:  pgOrder.CreatedAt.Time,
			UpdatedAt:  updatedAt,
		}
		orders = append(orders, order)
	}
	return orders, nil
}

// UpdateOrder implements [ports.OrderRepository].
//
// UpdateOrder updates the order identified by [domain.Order.ID] with the fields
// from [domain.Order]: user_id, status, total_cents, and updated_at. Items are
// not touched by this method; use [OrderRepo.CreateOrder] to persist items on
// creation.
//
// The underlying SQL treats a zero user ID and an empty status string as
// "leave unchanged". In this method, [domain.OrderStatus.String] maps the
// zero status to "pending", so a zero status updates the row to pending.
// TotalCents is always written, including when it is zero.
//
// The supplied [domain.Order.UpdatedAt] is written to the updated_at column.
//
// The query does not report whether a row matched [domain.Order.ID], so a
// missing order is not returned as [domain.ErrOrderNotFound].
// Returns translated domain errors for recognized constraint violations and
// other database errors if the query fails.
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
		return translateOrderError(err)
	}
	return nil
}

// TransitionOrderStatus implements [ports.OrderRepository].
//
// TransitionOrderStatus atomically transitions the order identified by
// orderID from [domain.OrderStatus] from to [domain.OrderStatus] to in
// PostgreSQL, recording updatedAt. The operation is bounded by
// [platform.PostgresQueryTimeout].
//
// Returns true, nil if a row was updated.
// Returns false, nil if no row matched the expected orderID and from state.
// Returns translated domain errors for recognized constraint violations and
// other database errors if the query fails.
func (o *OrderRepo) TransitionOrderStatus(ctx context.Context, orderID uuid.UUID, from domain.OrderStatus, to domain.OrderStatus, updatedAt time.Time) (bool, error) {
	ctx, cancel := context.WithTimeout(ctx, platform.PostgresQueryTimeout)
	defer cancel()
	t := &updatedAt
	rows, err := o.queries.TransitionOrderStatus(ctx, postgresdb.TransitionOrderStatusParams{
		Status:    to.String(),
		UpdatedAt: &t,
		ID:        orderID,
		Status_2:  from.String(),
	})
	if err != nil {
		return false, translateOrderError(err)
	}
	if rows == 0 {
		return false, nil
	}
	return true, nil
}

// FindStaleProcessingOrders implements [ports.OrderRepository].
//
// FindStaleProcessingOrders queries PostgreSQL for orders still in a
// processing state with UpdatedAt before updatedBefore, capped at limit rows,
// and maps them to [domain.Order] slices. The operation is bounded by
// [platform.PostgresQueryTimeout].
//
// Returns the mapped slice of orders, nil if the query and status conversions
// succeed.
// Returns an error if the database query fails or if any row has an invalid
// status string.
func (o *OrderRepo) FindStaleProcessingOrders(ctx context.Context, updatedBefore time.Time, limit int) ([]domain.Order, error) {
	ctx, cancel := context.WithTimeout(ctx, platform.PostgresQueryTimeout)
	defer cancel()
	t := &updatedBefore
	args := postgresdb.FindStaleProcessingOrdersParams{
		UpdatedAt: &t,
		Limit:     int32(limit),
	}
	pgOrders, err := o.queries.FindStaleProcessingOrders(ctx, args)
	if err != nil {
		return nil, err
	}
	orders := make([]domain.Order, 0, len(pgOrders))
	for _, pgOrder := range pgOrders {
		status, err := domain.ToStatus(pgOrder.Status)
		if err != nil {
			return nil, err
		}
		var updatedAt *time.Time
		if pgOrder.UpdatedAt != nil {
			updatedAt = *pgOrder.UpdatedAt
		}
		order := domain.Order{
			ID:         pgOrder.ID,
			UserID:     pgOrder.UserID,
			Status:     status,
			TotalCents: pgOrder.TotalCents,
			CreatedAt:  pgOrder.CreatedAt.Time,
			UpdatedAt:  updatedAt,
		}
		orders = append(orders, order)
	}
	return orders, nil
}

// FindStalePendingOrders implements [ports.OrderRepository].
func (o *OrderRepo) FindStalePendingOrders(ctx context.Context, updatedBefore time.Time, limit int) ([]domain.Order, error) {
	ctx, cancel := context.WithTimeout(ctx, platform.PostgresQueryTimeout)
	defer cancel()
	t := &updatedBefore
	args := postgresdb.FindStalePendingOrdersParams{
		CreatedAt: pgtype.Timestamptz{
			Time:             *t,
			InfinityModifier: 0,
			Valid:            true,
		},
		Limit: int32(limit),
	}
	pgOrders, err := o.queries.FindStalePendingOrders(ctx, args)
	if err != nil {
		return nil, err
	}
	orders := make([]domain.Order, 0, len(pgOrders))
	for _, pgOrder := range pgOrders {
		status, err := domain.ToStatus(pgOrder.Status)
		if err != nil {
			return nil, err
		}
		var updatedAt *time.Time
		if pgOrder.UpdatedAt != nil {
			updatedAt = *pgOrder.UpdatedAt
		}
		order := domain.Order{
			ID:         pgOrder.ID,
			UserID:     pgOrder.UserID,
			Status:     status,
			TotalCents: pgOrder.TotalCents,
			CreatedAt:  pgOrder.CreatedAt.Time,
			UpdatedAt:  updatedAt,
		}
		orders = append(orders, order)
	}
	return orders, nil
}
