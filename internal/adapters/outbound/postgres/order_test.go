package postgres_test

import (
	"context"
	"fmt"
	"sync/atomic"
	"testing"
	"time"
	"uuid"

	"github.com/alvarolucio2007/vendora/internal/adapters/outbound/postgres"
	"github.com/alvarolucio2007/vendora/internal/domain"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/stretchr/testify/require"
)

func cleanupOrdersAndUsers(t *testing.T, pool *pgxpool.Pool) {
	t.Helper()
	t.Cleanup(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_, err := pool.Exec(ctx, "TRUNCATE TABLE order_items, orders, users RESTART IDENTITY CASCADE")
		require.NoError(t, err)
	})
}

var orderUserSeq atomic.Int64

var validOrderCPFs = []domain.CPF{
	"70350483833", "05289412058", "52998224725",
	"75174548898", "24982564040", "33730818821",
	"11144477735", "22255588809", "66699933310",
	"87067123801",
}

func seedOrderUser(t *testing.T, pool *pgxpool.Pool) domain.User {
	t.Helper()
	n := int(orderUserSeq.Add(1))
	now := time.Now().UTC().Truncate(time.Microsecond)
	u := domain.User{
		ID:           uuid.NewV7(),
		Name:         fmt.Sprintf("Order Test User %d", n),
		CPF:          validOrderCPFs[n%len(validOrderCPFs)],
		Email:        domain.Email(fmt.Sprintf("order-test-user-%d@example.com", n)),
		PasswordHash: []byte("$2a$10$examplehashvalue12345678901234567890123456"),
		CreatedAt:    now,
	}
	createUserTest(t, pool, u)
	return u
}

func createOrderTest(t *testing.T, pool *pgxpool.Pool, order domain.Order) {
	t.Helper()
	r := postgres.NewOrderRepo(pool)
	require.NoError(t, r.CreateOrder(t.Context(), order))
}

func newTestOrder(userID uuid.UUID, status domain.OrderStatus, totalCents int64, now time.Time, items ...domain.OrderItem) domain.Order {
	return domain.Order{
		ID:         uuid.New(),
		UserID:     userID,
		Status:     status,
		TotalCents: totalCents,
		Items:      items,
		CreatedAt:  now,
	}
}

func newTestOrderItem(productName, sku string, quantity int, unitPriceCents int64) domain.OrderItem {
	return domain.OrderItem{
		ID:             uuid.New(),
		ProductID:      uuid.New(),
		ProductName:    productName,
		SKU:            sku,
		Quantity:       int32(quantity),
		UnitPriceCents: unitPriceCents,
	}
}
func TestOrderRepo_CreateOrder(t *testing.T) {
	now := time.Now().UTC().Truncate(time.Microsecond)
	cleanupOrdersAndUsers(t, testDB)

	userA := seedOrderUser(t, testDB)
	userB := seedOrderUser(t, testDB)

	seedOrder := newTestOrder(userA.ID, domain.StatusPending, 1000, now)
	createOrderTest(t, testDB, seedOrder)

	tests := []struct {
		name    string
		pool    *pgxpool.Pool
		ctx     context.Context
		order   domain.Order
		wantErr bool
		verify  func(t *testing.T, pool *pgxpool.Pool, id uuid.UUID)
	}{
		{
			name: "should accept valid pending order",
			pool: testDB,
			ctx:  t.Context(),
			order: domain.Order{
				ID:         uuid.New(),
				UserID:     userA.ID,
				Status:     domain.StatusPending,
				TotalCents: 2500,
				CreatedAt:  now,
				UpdatedAt: &now,
			},
			verify: func(t *testing.T, pool *pgxpool.Pool, id uuid.UUID) {
				got, err := postgres.NewOrderRepo(pool).GetOrderByID(t.Context(), id)
				require.NoError(t, err)
				require.Equal(t, userA.ID, got.UserID)
				require.Equal(t, domain.StatusPending, got.Status)
				require.Equal(t, int64(2500), got.TotalCents)
			},
		},{
			name: "should insert order with null updated_at even when provided",
		    pool: testDB,
		    ctx:  t.Context(),
		    order: domain.Order{
		        ID:         uuid.New(),
		        UserID:     userB.ID,
		        Status:     domain.StatusPaid,
		        TotalCents: 15000,
		        CreatedAt:  now,
		        UpdatedAt:  &now,
		    },
		    verify: func(t *testing.T, pool *pgxpool.Pool, id uuid.UUID) {
		        got, err := postgres.NewOrderRepo(pool).GetOrderByID(t.Context(), id)
		        require.NoError(t, err)
		        require.Equal(t, domain.StatusPaid, got.Status)
		        require.Nil(t, got.UpdatedAt)
		    },
		},{
			name: "should accept order with zero total_cents",
			pool: testDB,
			ctx:  t.Context(),
			order: domain.Order{
				ID:         uuid.New(),
				UserID:     userA.ID,
				Status:     domain.StatusCancelled,
				TotalCents: 0,
				CreatedAt:  now,
				UpdatedAt: &now,
			},
			verify: func(t *testing.T, pool *pgxpool.Pool, id uuid.UUID) {
				got, err := postgres.NewOrderRepo(pool).GetOrderByID(t.Context(), id)
				require.NoError(t, err)
				require.Equal(t, int64(0), got.TotalCents)
			},
		},
		{
			name: "should fail on duplicate ID",
			pool: testDB,
			ctx:  t.Context(),
			order: domain.Order{
				ID:         seedOrder.ID,
				UserID:     userA.ID,
				Status:     domain.StatusPending,
				TotalCents: 500,
				CreatedAt:  now,
			},
			wantErr: true,
		},
		{
			name: "should fail on non-existent user_id",
			pool: testDB,
			ctx:  t.Context(),
			order: domain.Order{
				ID:         uuid.New(),
				UserID:     uuid.New(),
				Status:     domain.StatusPending,
				TotalCents: 500,
				CreatedAt:  now,
			},
			wantErr: true,
		},
		{
			name:    "should fail when context is canceled",
			pool:    testDB,
			ctx:     createCanceledContext(t),
			order:   newTestOrder(userA.ID, domain.StatusPending, 500, now),
			wantErr: true,
		},
		{
			name: "should create order with items",
			pool: testDB,
			ctx:  t.Context(),
			order: domain.Order{
				ID:         uuid.New(),
				UserID:     userA.ID,
				Status:     domain.StatusPending,
				TotalCents: 4200,
				CreatedAt:  now,
				Items: []domain.OrderItem{
					newTestOrderItem("Product A", "SKU-A", 2, 1000),
					newTestOrderItem("Product B", "SKU-B", 1, 2200),
				},
			},
			verify: func(t *testing.T, pool *pgxpool.Pool, id uuid.UUID) {
				got, err := postgres.NewOrderRepo(pool).GetOrderByID(t.Context(), id)
				require.NoError(t, err)
				require.Len(t, got.Items, 2)
				require.ElementsMatch(t, []domain.OrderItem{
					{ID: got.Items[0].ID, ProductID: got.Items[0].ProductID,
						ProductName: "Product A", SKU: "SKU-A", Quantity: 2, UnitPriceCents: 1000},
					{ID: got.Items[1].ID, ProductID: got.Items[1].ProductID,
						ProductName: "Product B", SKU: "SKU-B", Quantity: 1, UnitPriceCents: 2200},
				}, got.Items)
			},
		},
		{
			name: "should accept item with empty sku",
			pool: testDB,
			ctx:  t.Context(),
			order: domain.Order{
				ID:         uuid.New(),
				UserID:     userA.ID,
				Status:     domain.StatusPending,
				TotalCents: 500,
				CreatedAt:  now,
				Items: []domain.OrderItem{
					newTestOrderItem("Product C", "", 1, 500),
				},
			},
			verify: func(t *testing.T, pool *pgxpool.Pool, id uuid.UUID) {
				got, err := postgres.NewOrderRepo(pool).GetOrderByID(t.Context(), id)
				require.NoError(t, err)
				require.Len(t, got.Items, 1)
				require.Equal(t, "", got.Items[0].SKU)
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := postgres.NewOrderRepo(tt.pool)
			gotErr := r.CreateOrder(tt.ctx, tt.order)
			if gotErr != nil {
				if !tt.wantErr {
					t.Errorf("CreateOrder() failed: %v", gotErr)
				}
				return
			}
			if tt.wantErr {
				t.Fatal("CreateOrder() succeeded unexpectedly")
			}
			if tt.verify != nil {
				tt.verify(t, tt.pool, tt.order.ID)
			}
		})
	}
}
func TestOrderRepo_CreateOrder_RollbackOnItemFailure(t *testing.T) {
	now := time.Now().UTC().Truncate(time.Microsecond)
	cleanupOrdersAndUsers(t, testDB)

	user := seedOrderUser(t, testDB)
	dupItemID := uuid.New()
	orderID := uuid.New()

	order := domain.Order{
		ID:         orderID,
		UserID:     user.ID,
		Status:     domain.StatusPending,
		TotalCents: 2000,
		CreatedAt:  now,
		Items: []domain.OrderItem{
			{ID: dupItemID, ProductID: uuid.New(), ProductName: "A", SKU: "A", Quantity: 1, UnitPriceCents: 1000},
			{ID: dupItemID, ProductID: uuid.New(), ProductName: "B", SKU: "B", Quantity: 1, UnitPriceCents: 1000},
		},
	}

	r := postgres.NewOrderRepo(testDB)
	require.Error(t, r.CreateOrder(t.Context(), order))

	_, err := r.GetOrderByID(t.Context(), orderID)
	require.Error(t, err)
}
func TestOrderRepo_GetOrderByID(t *testing.T) {
	now := time.Now().UTC().Truncate(time.Microsecond)
	cleanupOrdersAndUsers(t, testDB)

	user := seedOrderUser(t, testDB)
	seedOrder := newTestOrder(user.ID, domain.StatusPaid, 4200, now,
		newTestOrderItem("Product A", "SKU-A", 2, 1000),
		newTestOrderItem("Product B", "SKU-B", 1, 2200),
	)
	createOrderTest(t, testDB, seedOrder)

	seedOrderNoItems := newTestOrder(user.ID, domain.StatusPaid, 100, now)
	createOrderTest(t, testDB, seedOrderNoItems)

	tests := []struct {
		name    string
		pool    *pgxpool.Pool
		ctx     context.Context
		orderID uuid.UUID
		want    *domain.Order
		wantErr bool
	}{
		{
			name:    "should fail for non-existent order",
			pool:    testDB,
			ctx:     t.Context(),
			orderID: uuid.New(),
			wantErr: true,
		},
		{
			name:    "should fail when context is canceled",
			pool:    testDB,
			ctx:     createCanceledContext(t),
			orderID: seedOrder.ID,
			wantErr: true,
		},
		{
			name:    "should return existing order with items",
			pool:    testDB,
			ctx:     t.Context(),
			orderID: seedOrder.ID,
			want:    &seedOrder,
		},
		{
			name:    "should return order with empty items",
			pool:    testDB,
			ctx:     t.Context(),
			orderID: seedOrderNoItems.ID,
			want:    &seedOrderNoItems,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := postgres.NewOrderRepo(tt.pool)
			got, gotErr := r.GetOrderByID(tt.ctx, tt.orderID)
			if gotErr != nil {
				if !tt.wantErr {
					t.Errorf("GetOrderByID() failed: %v", gotErr)
				}
				return
			}
			if tt.wantErr {
				t.Fatal("GetOrderByID() succeeded unexpectedly")
			}
			require.Equal(t, tt.want.ID, got.ID)
			require.Equal(t, tt.want.UserID, got.UserID)
			require.Equal(t, tt.want.Status, got.Status)
			require.Equal(t, tt.want.TotalCents, got.TotalCents)
			require.True(t, tt.want.CreatedAt.Equal(got.CreatedAt))
			if tt.want.UpdatedAt == nil {
				require.Nil(t, got.UpdatedAt)
			} else {
				require.NotNil(t, got.UpdatedAt)
				require.True(t, tt.want.UpdatedAt.Equal(*got.UpdatedAt))
			}
			require.Len(t, got.Items, len(tt.want.Items))
			for _, wantItem := range tt.want.Items {
				require.Contains(t, got.Items, wantItem)
			}
		})
	}
}
func TestOrderRepo_GetOrdersByUserID(t *testing.T) {
	now := time.Now().UTC().Truncate(time.Microsecond)
	cleanupOrdersAndUsers(t, testDB)

	userA := seedOrderUser(t, testDB)
	userB := seedOrderUser(t, testDB)
	userC := seedOrderUser(t, testDB)

	createOrderTest(t, testDB, newTestOrder(userA.ID, domain.StatusPending, 1000, now))
	createOrderTest(t, testDB, newTestOrder(userA.ID, domain.StatusPaid, 2000, now))
	createOrderTest(t, testDB, newTestOrder(userA.ID, domain.StatusCancelled, 3000, now))
	createOrderTest(t, testDB, newTestOrder(userB.ID, domain.StatusFailed, 4000, now))
	createOrderTest(t, testDB, newTestOrder(userB.ID, domain.StatusPending, 5000, now))

	tests := []struct {
		name      string
		pool      *pgxpool.Pool
		ctx       context.Context
		userID    uuid.UUID
		wantCount int
		wantErr   bool
	}{
		{
			name:      "should return all orders for user A",
			pool:      testDB,
			ctx:       t.Context(),
			userID:    userA.ID,
			wantCount: 3,
		},
		{
			name:      "should return all orders for user B",
			pool:      testDB,
			ctx:       t.Context(),
			userID:    userB.ID,
			wantCount: 2,
		},
		{
			name:      "should return empty for user with no orders",
			pool:      testDB,
			ctx:       t.Context(),
			userID:    userC.ID,
			wantCount: 0,
		},
		{
			name:      "should return empty for non-existent user",
			pool:      testDB,
			ctx:       t.Context(),
			userID:    uuid.New(),
			wantCount: 0,
		},
		{
			name:    "should fail when context is canceled",
			pool:    testDB,
			ctx:     createCanceledContext(t),
			userID:  userA.ID,
			wantErr: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := postgres.NewOrderRepo(tt.pool)
			got, gotErr := r.GetOrdersByUserID(tt.ctx, tt.userID)
			if gotErr != nil {
				if !tt.wantErr {
					t.Errorf("GetOrdersByUserID() failed: %v", gotErr)
				}
				return
			}
			if tt.wantErr {
				t.Fatal("GetOrdersByUserID() succeeded unexpectedly")
			}
			require.Len(t, got, tt.wantCount)
			for _, o := range got {
				require.Equal(t, tt.userID, o.UserID)
			}
		})
	}
}
func TestOrderRepo_UpdateOrder(t *testing.T) {
	now := time.Now().UTC().Truncate(time.Microsecond)
	later := now.Add(time.Hour)
	cleanupOrdersAndUsers(t, testDB)

	userA := seedOrderUser(t, testDB)
	userB := seedOrderUser(t, testDB)

	order1 := newTestOrder(userA.ID, domain.StatusPending, 1000, now)
	order2 := newTestOrder(userA.ID, domain.StatusPending, 1000, now)
	order3 := newTestOrder(userA.ID, domain.StatusPending, 1000, now)
	createOrderTest(t, testDB, order1)
	createOrderTest(t, testDB, order2)
	createOrderTest(t, testDB, order3)

	tests := []struct {
		name    string
		pool    *pgxpool.Pool
		ctx     context.Context
		order   domain.Order
		wantErr bool
		verify  func(t *testing.T, pool *pgxpool.Pool, id uuid.UUID)
	}{
		{
			name: "should update status and total_cents",
			pool: testDB,
			ctx:  t.Context(),
			order: domain.Order{
				ID:         order1.ID,
				UserID:     userA.ID,
				Status:     domain.StatusPaid,
				TotalCents: 9999,
				UpdatedAt:  &later,
			},
			verify: func(t *testing.T, pool *pgxpool.Pool, id uuid.UUID) {
				got, err := postgres.NewOrderRepo(pool).GetOrderByID(t.Context(), id)
				require.NoError(t, err)
				require.Equal(t, domain.StatusPaid, got.Status)
				require.Equal(t, int64(9999), got.TotalCents)
				require.NotNil(t, got.UpdatedAt)
			},
		},
		{
			name: "should update user_id",
			pool: testDB,
			ctx:  t.Context(),
			order: domain.Order{
				ID:         order2.ID,
				UserID:     userB.ID,
				Status:     domain.StatusPaid,
				TotalCents: 1111,
				UpdatedAt:  &later,
			},
			verify: func(t *testing.T, pool *pgxpool.Pool, id uuid.UUID) {
				got, err := postgres.NewOrderRepo(pool).GetOrderByID(t.Context(), id)
				require.NoError(t, err)
				require.Equal(t, userB.ID, got.UserID)
			},
		},
		{
			name: "should fail on non-existent user_id",
			pool: testDB,
			ctx:  t.Context(),
			order: domain.Order{
				ID:         order3.ID,
				UserID:     uuid.New(),
				Status:     domain.StatusPaid,
				TotalCents: 2222,
				UpdatedAt:  &later,
			},
			wantErr: true,
		},
		{
			name: "should fail when context is canceled",
			pool: testDB,
			ctx:  createCanceledContext(t),
			order: domain.Order{
				ID:         order3.ID,
				UserID:     userA.ID,
				Status:     domain.StatusCancelled,
				TotalCents: 1,
				UpdatedAt:  &later,
			},
			wantErr: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := postgres.NewOrderRepo(tt.pool)
			gotErr := r.UpdateOrder(tt.ctx, tt.order)
			if gotErr != nil {
				if !tt.wantErr {
					t.Errorf("UpdateOrder() failed: %v", gotErr)
				}
				return
			}
			if tt.wantErr {
				t.Fatal("UpdateOrder() succeeded unexpectedly")
			}
			if tt.verify != nil {
				tt.verify(t, tt.pool, tt.order.ID)
			}
		})
	}
}
func TestOrderRepo_UpdateStatusOrder(t *testing.T) {
	now := time.Now().UTC().Truncate(time.Microsecond)
	cleanupOrdersAndUsers(t, testDB)

	user := seedOrderUser(t, testDB)
	order1 := newTestOrder(user.ID, domain.StatusPending, 1000, now)
	order2 := newTestOrder(user.ID, domain.StatusPending, 2000, now)
	order3 := newTestOrder(user.ID, domain.StatusPending, 3000, now)
	createOrderTest(t, testDB, order1)
	createOrderTest(t, testDB, order2)
	createOrderTest(t, testDB, order3)

	tests := []struct {
		name    string
		pool    *pgxpool.Pool
		ctx     context.Context
		orderID uuid.UUID
		status  domain.OrderStatus
		wantErr bool
		verify  func(t *testing.T, pool *pgxpool.Pool, id uuid.UUID, want domain.OrderStatus)
	}{
		{
			name:    "should update status to paid",
			pool:    testDB,
			ctx:     t.Context(),
			orderID: order1.ID,
			status:  domain.StatusPaid,
			verify: func(t *testing.T, pool *pgxpool.Pool, id uuid.UUID, want domain.OrderStatus) {
				got, err := postgres.NewOrderRepo(pool).GetOrderByID(t.Context(), id)
				require.NoError(t, err)
				require.Equal(t, want, got.Status)
			},
		},
		{
			name:    "should update status to cancelled",
			pool:    testDB,
			ctx:     t.Context(),
			orderID: order2.ID,
			status:  domain.StatusCancelled,
			verify: func(t *testing.T, pool *pgxpool.Pool, id uuid.UUID, want domain.OrderStatus) {
				got, err := postgres.NewOrderRepo(pool).GetOrderByID(t.Context(), id)
				require.NoError(t, err)
				require.Equal(t, want, got.Status)
			},
		},
		{
			name:    "should update status to failed",
			pool:    testDB,
			ctx:     t.Context(),
			orderID: order3.ID,
			status:  domain.StatusFailed,
			verify: func(t *testing.T, pool *pgxpool.Pool, id uuid.UUID, want domain.OrderStatus) {
				got, err := postgres.NewOrderRepo(pool).GetOrderByID(t.Context(), id)
				require.NoError(t, err)
				require.Equal(t, want, got.Status)
			},
		},
		{
			name:    "should fail when context is canceled",
			pool:    testDB,
			ctx:     createCanceledContext(t),
			orderID: order1.ID,
			status:  domain.StatusCancelled,
			wantErr: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := postgres.NewOrderRepo(tt.pool)
			gotErr := r.UpdateStatusOrder(tt.ctx, tt.orderID, tt.status)
			if gotErr != nil {
				if !tt.wantErr {
					t.Errorf("UpdateStatusOrder() failed: %v", gotErr)
				}
				return
			}
			if tt.wantErr {
				t.Fatal("UpdateStatusOrder() succeeded unexpectedly")
			}
			if tt.verify != nil {
				tt.verify(t, tt.pool, tt.orderID, tt.status)
			}
		})
	}
}
func TestOrderRepo_DeleteOrder(t *testing.T) {
	now := time.Now().UTC().Truncate(time.Microsecond)
	cleanupOrdersAndUsers(t, testDB)

	user := seedOrderUser(t, testDB)
	order1 := newTestOrder(user.ID, domain.StatusPending, 1000, now)
	order2 := newTestOrder(user.ID, domain.StatusPaid, 2000, now)
	createOrderTest(t, testDB, order1)
	createOrderTest(t, testDB, order2)

	tests := []struct {
		name    string
		pool    *pgxpool.Pool
		ctx     context.Context
		orderID uuid.UUID
		wantErr bool
		verify  func(t *testing.T, pool *pgxpool.Pool, id uuid.UUID)
	}{
		{
			name:    "should delete existing order",
			pool:    testDB,
			ctx:     t.Context(),
			orderID: order1.ID,
			verify: func(t *testing.T, pool *pgxpool.Pool, id uuid.UUID) {
				_, err := postgres.NewOrderRepo(pool).GetOrderByID(t.Context(), id)
				require.Error(t, err)
			},
		},
		{
			name:    "should not fail for non-existent order",
			pool:    testDB,
			ctx:     t.Context(),
			orderID: uuid.New(),
		},
		{
			name:    "should fail when context is canceled",
			pool:    testDB,
			ctx:     createCanceledContext(t),
			orderID: order2.ID,
			wantErr: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := postgres.NewOrderRepo(tt.pool)
			gotErr := r.DeleteOrder(tt.ctx, tt.orderID)
			if gotErr != nil {
				if !tt.wantErr {
					t.Errorf("DeleteOrder() failed: %v", gotErr)
				}
				return
			}
			if tt.wantErr {
				t.Fatal("DeleteOrder() succeeded unexpectedly")
			}
			if tt.verify != nil {
				tt.verify(t, tt.pool, tt.orderID)
			}
		})
		_, err := postgres.NewOrderRepo(testDB).GetOrderByID(t.Context(), order2.ID)
		require.NoError(t, err)
	}
}
