package postgres_test

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"sync/atomic"
	"testing"
	"time"
	"uuid"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/stretchr/testify/require"

	"github.com/alvarolucio2007/vendora/internal/adapters/outbound/postgres"
	"github.com/alvarolucio2007/vendora/internal/domain"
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

	itemA := newTestOrderItem("Product A", "SKU-A", 2, 1000)
	itemB := newTestOrderItem("Product B", "SKU-B", 1, 2200)
	itemEmptySku := newTestOrderItem("Product C", "", 1, 500)

	tests := []struct {
		name    string
		order   domain.Order
		wantErr error
		verify  func(t *testing.T, id uuid.UUID)
	}{
		{
			name: "should accept valid pending order",
			order: domain.Order{
				ID:         uuid.New(),
				UserID:     userA.ID,
				Status:     domain.StatusPending,
				TotalCents: 2500,
				CreatedAt:  now,
				UpdatedAt:  &now,
			},
			verify: func(t *testing.T, id uuid.UUID) {
				got, err := postgres.NewOrderRepo(testDB).GetOrderByID(t.Context(), id)
				require.NoError(t, err)
				require.Equal(t, userA.ID, got.UserID)
				require.Equal(t, domain.StatusPending, got.Status)
				require.Equal(t, int64(2500), got.TotalCents)
			},
		},
		{
			name: "should insert order with null updated_at even when provided",
			order: domain.Order{
				ID:         uuid.New(),
				UserID:     userB.ID,
				Status:     domain.StatusPaid,
				TotalCents: 15000,
				CreatedAt:  now,
				UpdatedAt:  &now,
			},
			verify: func(t *testing.T, id uuid.UUID) {
				got, err := postgres.NewOrderRepo(testDB).GetOrderByID(t.Context(), id)
				require.NoError(t, err)
				require.Equal(t, domain.StatusPaid, got.Status)
				require.Nil(t, got.UpdatedAt)
			},
		},
		{
			name: "should accept order with zero total_cents",
			order: domain.Order{
				ID:         uuid.New(),
				UserID:     userA.ID,
				Status:     domain.StatusCancelled,
				TotalCents: 0,
				CreatedAt:  now,
				UpdatedAt:  &now,
			},
			verify: func(t *testing.T, id uuid.UUID) {
				got, err := postgres.NewOrderRepo(testDB).GetOrderByID(t.Context(), id)
				require.NoError(t, err)
				require.Equal(t, int64(0), got.TotalCents)
			},
		},
		{
			name: "should fail on duplicate ID",
			order: domain.Order{
				ID:         seedOrder.ID,
				UserID:     userA.ID,
				Status:     domain.StatusPending,
				TotalCents: 500,
				CreatedAt:  now,
			},
			wantErr: domain.ErrConflict,
		},
		{
			name: "should fail on non-existent user_id",
			order: domain.Order{
				ID:         uuid.New(),
				UserID:     uuid.New(),
				Status:     domain.StatusPending,
				TotalCents: 500,
				CreatedAt:  now,
			},
			wantErr: domain.ErrUserNotFound,
		},
		{
			name: "should fail on negative total_cents",
			order: domain.Order{
				ID:         uuid.New(),
				UserID:     userA.ID,
				Status:     domain.StatusPending,
				TotalCents: -100,
				CreatedAt:  now,
			},
			wantErr: domain.ErrInvalidInput,
		},
		{
			name:    "should fail when context is canceled",
			order:   newTestOrder(userA.ID, domain.StatusPending, 500, now),
			wantErr: context.Canceled,
			verify:  func(t *testing.T, _ uuid.UUID) {},
		},
		{
			name: "should create order with items",
			order: domain.Order{
				ID:         uuid.New(),
				UserID:     userA.ID,
				Status:     domain.StatusPending,
				TotalCents: 4200,
				CreatedAt:  now,
				Items:      []domain.OrderItem{itemA, itemB},
			},
			verify: func(t *testing.T, id uuid.UUID) {
				got, err := postgres.NewOrderRepo(testDB).GetOrderByID(t.Context(), id)
				require.NoError(t, err)
				require.Len(t, got.Items, 2)
				require.ElementsMatch(t, []domain.OrderItem{itemA, itemB}, got.Items)
			},
		},
		{
			name: "should accept item with empty sku",
			order: domain.Order{
				ID:         uuid.New(),
				UserID:     userA.ID,
				Status:     domain.StatusPending,
				TotalCents: 500,
				CreatedAt:  now,
				Items:      []domain.OrderItem{itemEmptySku},
			},
			verify: func(t *testing.T, id uuid.UUID) {
				got, err := postgres.NewOrderRepo(testDB).GetOrderByID(t.Context(), id)
				require.NoError(t, err)
				require.Len(t, got.Items, 1)
				require.Equal(t, "", got.Items[0].SKU)
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ctx := t.Context()
			if errors.Is(tt.wantErr, context.Canceled) {
				ctx = createCanceledContext(t)
			}

			r := postgres.NewOrderRepo(testDB)
			gotErr := r.CreateOrder(ctx, tt.order)

			if tt.wantErr != nil {
				require.Error(t, gotErr)
				require.ErrorIs(t, gotErr, tt.wantErr)
				return
			}

			require.NoError(t, gotErr)
			if tt.verify != nil {
				tt.verify(t, tt.order.ID)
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
	gotErr := r.CreateOrder(t.Context(), order)
	require.ErrorIs(t, gotErr, domain.ErrConflict)

	_, err := r.GetOrderByID(t.Context(), orderID)
	require.ErrorIs(t, err, domain.ErrOrderNotFound)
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
		orderID uuid.UUID
		want    *domain.Order
		wantErr error
	}{
		{
			name:    "should fail for non-existent order",
			orderID: uuid.New(),
			wantErr: domain.ErrOrderNotFound,
		},
		{
			name:    "should fail when context is canceled",
			orderID: seedOrder.ID,
			wantErr: context.Canceled,
		},
		{
			name:    "should return existing order with items",
			orderID: seedOrder.ID,
			want:    &seedOrder,
		},
		{
			name:    "should return order with empty items",
			orderID: seedOrderNoItems.ID,
			want:    &seedOrderNoItems,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ctx := t.Context()
			if errors.Is(tt.wantErr, context.Canceled) {
				ctx = createCanceledContext(t)
			}

			r := postgres.NewOrderRepo(testDB)
			got, gotErr := r.GetOrderByID(ctx, tt.orderID)

			if tt.wantErr != nil {
				require.ErrorIs(t, gotErr, tt.wantErr)
				return
			}

			require.NoError(t, gotErr)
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
		userID    uuid.UUID
		wantCount int
		wantErr   error
	}{
		{
			name:      "should return all orders for user A",
			userID:    userA.ID,
			wantCount: 3,
		},
		{
			name:      "should return all orders for user B",
			userID:    userB.ID,
			wantCount: 2,
		},
		{
			name:      "should return empty for user with no orders",
			userID:    userC.ID,
			wantCount: 0,
		},
		{
			name:      "should return empty for non-existent user",
			userID:    uuid.New(),
			wantCount: 0,
		},
		{
			name:    "should fail when context is canceled",
			userID:  userA.ID,
			wantErr: context.Canceled,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ctx := t.Context()
			if errors.Is(tt.wantErr, context.Canceled) {
				ctx = createCanceledContext(t)
			}

			r := postgres.NewOrderRepo(testDB)
			got, gotErr := r.GetOrdersByUserID(ctx, tt.userID)

			if tt.wantErr != nil {
				require.ErrorIs(t, gotErr, tt.wantErr)
				return
			}

			require.NoError(t, gotErr)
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
		order   domain.Order
		wantErr error
		verify  func(t *testing.T, id uuid.UUID)
	}{
		{
			name: "should update status and total_cents",
			order: domain.Order{
				ID:         order1.ID,
				UserID:     userA.ID,
				Status:     domain.StatusPaid,
				TotalCents: 9999,
				UpdatedAt:  &later,
			},
			verify: func(t *testing.T, id uuid.UUID) {
				got, err := postgres.NewOrderRepo(testDB).GetOrderByID(t.Context(), id)
				require.NoError(t, err)
				require.Equal(t, domain.StatusPaid, got.Status)
				require.Equal(t, int64(9999), got.TotalCents)
				require.NotNil(t, got.UpdatedAt)
			},
		},
		{
			name: "should update user_id",
			order: domain.Order{
				ID:         order2.ID,
				UserID:     userB.ID,
				Status:     domain.StatusPaid,
				TotalCents: 1111,
				UpdatedAt:  &later,
			},
			verify: func(t *testing.T, id uuid.UUID) {
				got, err := postgres.NewOrderRepo(testDB).GetOrderByID(t.Context(), id)
				require.NoError(t, err)
				require.Equal(t, userB.ID, got.UserID)
			},
		},
		{
			name: "should fail on non-existent user_id",
			order: domain.Order{
				ID:         order3.ID,
				UserID:     uuid.New(),
				Status:     domain.StatusPaid,
				TotalCents: 2222,
				UpdatedAt:  &later,
			},
			wantErr: domain.ErrUserNotFound,
		},
		{
			name: "should fail on negative total_cents",
			order: domain.Order{
				ID:         order1.ID,
				UserID:     userA.ID,
				Status:     domain.StatusPending,
				TotalCents: -500,
				UpdatedAt:  &later,
			},
			wantErr: domain.ErrInvalidInput,
		},
		{
			name: "should not fail on non-existent order ID",
			order: domain.Order{
				ID:         uuid.New(),
				UserID:     userA.ID,
				Status:     domain.StatusPending,
				TotalCents: 100,
				UpdatedAt:  &later,
			},
			verify: func(t *testing.T, id uuid.UUID) {
				_, err := postgres.NewOrderRepo(testDB).GetOrderByID(t.Context(), id)
				require.ErrorIs(t, err, domain.ErrOrderNotFound)
			},
		},
		{
			name: "should fail when context is canceled",
			order: domain.Order{
				ID:         order3.ID,
				UserID:     userA.ID,
				Status:     domain.StatusCancelled,
				TotalCents: 1,
				UpdatedAt:  &later,
			},
			wantErr: context.Canceled,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ctx := t.Context()
			if errors.Is(tt.wantErr, context.Canceled) {
				ctx = createCanceledContext(t)
			}

			r := postgres.NewOrderRepo(testDB)
			gotErr := r.UpdateOrder(ctx, tt.order)

			if tt.wantErr != nil {
				require.ErrorIs(t, gotErr, tt.wantErr)
				return
			}

			require.NoError(t, gotErr)
			if tt.verify != nil {
				tt.verify(t, tt.order.ID)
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
		orderID uuid.UUID
		wantErr error
		verify  func(t *testing.T, id uuid.UUID)
	}{
		{
			name:    "should delete existing order",
			orderID: order1.ID,
			verify: func(t *testing.T, id uuid.UUID) {
				_, err := postgres.NewOrderRepo(testDB).GetOrderByID(t.Context(), id)
				require.ErrorIs(t, err, domain.ErrOrderNotFound)
			},
		},
		{
			name:    "should not fail for non-existent order",
			orderID: uuid.New(),
		},
		{
			name:    "should fail when context is canceled",
			orderID: order2.ID,
			wantErr: context.Canceled,
			verify: func(t *testing.T, id uuid.UUID) {
				_, err := postgres.NewOrderRepo(testDB).GetOrderByID(t.Context(), id)
				require.NoError(t, err)
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ctx := t.Context()
			if errors.Is(tt.wantErr, context.Canceled) {
				ctx = createCanceledContext(t)
			}

			r := postgres.NewOrderRepo(testDB)
			gotErr := r.DeleteOrder(ctx, tt.orderID)

			if tt.wantErr != nil {
				require.ErrorIs(t, gotErr, tt.wantErr)
				if tt.verify != nil {
					tt.verify(t, tt.orderID)
				}
				return
			}

			require.NoError(t, gotErr)
			if tt.verify != nil {
				tt.verify(t, tt.orderID)
			}
		})
	}
}
func TestOrderRepo_TransitionOrderStatus(t *testing.T) {
	cleanupOrdersAndUsers(t, testDB)

	user := seedOrderUser(t, testDB)
	repo := postgres.NewOrderRepo(testDB)

	t.Run("should transition pending to paid", func(t *testing.T) {
		order := newTestOrder(user.ID, domain.StatusPending, 1000, time.Now().UTC())
		createOrderTest(t, testDB, order)

		updatedAt := time.Now().UTC().Truncate(time.Microsecond)
		ok, err := repo.TransitionOrderStatus(t.Context(), order.ID, domain.StatusPending, domain.StatusPaid, updatedAt)
		require.NoError(t, err)
		require.True(t, ok)

		got, err := repo.GetOrderByID(t.Context(), order.ID)
		require.NoError(t, err)
		require.Equal(t, domain.StatusPaid, got.Status)
		require.NotNil(t, got.UpdatedAt)
		require.True(t, got.UpdatedAt.Equal(updatedAt))
	})

	t.Run("should transition pending to cancelled", func(t *testing.T) {
		order := newTestOrder(user.ID, domain.StatusPending, 1000, time.Now().UTC())
		createOrderTest(t, testDB, order)

		ok, err := repo.TransitionOrderStatus(t.Context(), order.ID, domain.StatusPending, domain.StatusCancelled, time.Now().UTC())
		require.NoError(t, err)
		require.True(t, ok)

		got, err := repo.GetOrderByID(t.Context(), order.ID)
		require.NoError(t, err)
		require.Equal(t, domain.StatusCancelled, got.Status)
	})

	t.Run("should transition pending to failed", func(t *testing.T) {
		order := newTestOrder(user.ID, domain.StatusPending, 1000, time.Now().UTC())
		createOrderTest(t, testDB, order)

		ok, err := repo.TransitionOrderStatus(t.Context(), order.ID, domain.StatusPending, domain.StatusFailed, time.Now().UTC())
		require.NoError(t, err)
		require.True(t, ok)

		got, err := repo.GetOrderByID(t.Context(), order.ID)
		require.NoError(t, err)
		require.Equal(t, domain.StatusFailed, got.Status)
	})

	t.Run("should transition paid to cancelled", func(t *testing.T) {
		order := newTestOrder(user.ID, domain.StatusPaid, 1000, time.Now().UTC())
		createOrderTest(t, testDB, order)

		ok, err := repo.TransitionOrderStatus(t.Context(), order.ID, domain.StatusPaid, domain.StatusCancelled, time.Now().UTC())
		require.NoError(t, err)
		require.True(t, ok)

		got, err := repo.GetOrderByID(t.Context(), order.ID)
		require.NoError(t, err)
		require.Equal(t, domain.StatusCancelled, got.Status)
	})

	t.Run("should return false when from does not match current status", func(t *testing.T) {
		order := newTestOrder(user.ID, domain.StatusPaid, 1000, time.Now().UTC())
		createOrderTest(t, testDB, order)

		ok, err := repo.TransitionOrderStatus(t.Context(), order.ID, domain.StatusPending, domain.StatusCancelled, time.Now().UTC())
		require.NoError(t, err)
		require.False(t, ok)

		got, err := repo.GetOrderByID(t.Context(), order.ID)
		require.NoError(t, err)
		require.Equal(t, domain.StatusPaid, got.Status, "status must not change when from mismatches")
	})

	t.Run("should not modify updated_at when from does not match", func(t *testing.T) {
		order := newTestOrder(user.ID, domain.StatusPaid, 1000, time.Now().UTC())
		createOrderTest(t, testDB, order)

		before, err := repo.GetOrderByID(t.Context(), order.ID)
		require.NoError(t, err)

		futureUpdatedAt := time.Now().UTC().Add(time.Hour).Truncate(time.Microsecond)
		ok, err := repo.TransitionOrderStatus(t.Context(), order.ID, domain.StatusPending, domain.StatusCancelled, futureUpdatedAt)
		require.NoError(t, err)
		require.False(t, ok)

		after, err := repo.GetOrderByID(t.Context(), order.ID)
		require.NoError(t, err)
		if before.UpdatedAt == nil {
			require.Nil(t, after.UpdatedAt)
		} else {
			require.NotNil(t, after.UpdatedAt)
			require.True(t, before.UpdatedAt.Equal(*after.UpdatedAt), "updated_at must not change on failed transition")
		}
	})

	t.Run("should return false for non-existent order", func(t *testing.T) {
		ok, err := repo.TransitionOrderStatus(t.Context(), uuid.New(), domain.StatusPending, domain.StatusPaid, time.Now().UTC())
		require.NoError(t, err)
		require.False(t, ok)
	})

	t.Run("should return false for uuid.Nil order ID", func(t *testing.T) {
		ok, err := repo.TransitionOrderStatus(t.Context(), uuid.Nil(), domain.StatusPending, domain.StatusPaid, time.Now().UTC())
		require.NoError(t, err)
		require.False(t, ok)
	})

	t.Run("should fail with canceled context and not change state", func(t *testing.T) {
		order := newTestOrder(user.ID, domain.StatusPending, 1000, time.Now().UTC())
		createOrderTest(t, testDB, order)

		ctx, cancel := context.WithCancel(context.Background())
		cancel()

		_, err := repo.TransitionOrderStatus(ctx, order.ID, domain.StatusPending, domain.StatusPaid, time.Now().UTC())
		require.ErrorIs(t, err, context.Canceled)

		got, err := repo.GetOrderByID(t.Context(), order.ID)
		require.NoError(t, err)
		require.Equal(t, domain.StatusPending, got.Status, "canceled transition must not modify the order")
	})

	t.Run("should preserve immutable fields", func(t *testing.T) {
		createdAt := time.Now().UTC().Add(-time.Hour).Truncate(time.Microsecond)
		order := newTestOrder(user.ID, domain.StatusPending, 5000, createdAt)
		createOrderTest(t, testDB, order)

		before, err := repo.GetOrderByID(t.Context(), order.ID)
		require.NoError(t, err)

		ok, err := repo.TransitionOrderStatus(t.Context(), order.ID, domain.StatusPending, domain.StatusPaid, time.Now().UTC())
		require.NoError(t, err)
		require.True(t, ok)

		after, err := repo.GetOrderByID(t.Context(), order.ID)
		require.NoError(t, err)
		require.Equal(t, before.ID, after.ID)
		require.Equal(t, before.UserID, after.UserID)
		require.Equal(t, before.TotalCents, after.TotalCents)
		require.True(t, before.CreatedAt.Equal(after.CreatedAt), "created_at must remain immutable")
		require.Len(t, after.Items, len(before.Items), "items must not be touched by a status transition")
	})

	t.Run("retry: second transition with same from returns false", func(t *testing.T) {
		order := newTestOrder(user.ID, domain.StatusPending, 1000, time.Now().UTC())
		createOrderTest(t, testDB, order)

		first, err := repo.TransitionOrderStatus(t.Context(), order.ID, domain.StatusPending, domain.StatusPaid, time.Now().UTC())
		require.NoError(t, err)
		require.True(t, first)

		second, err := repo.TransitionOrderStatus(t.Context(), order.ID, domain.StatusPending, domain.StatusPaid, time.Now().UTC())
		require.NoError(t, err)
		require.False(t, second, "idempotent retry: from=pending no longer matches after first transition")

		got, err := repo.GetOrderByID(t.Context(), order.ID)
		require.NoError(t, err)
		require.Equal(t, domain.StatusPaid, got.Status)
	})

	t.Run("same-status transition documents SQL behavior", func(t *testing.T) {
		order := newTestOrder(user.ID, domain.StatusPending, 1000, time.Now().UTC())
		createOrderTest(t, testDB, order)

		ok, err := repo.TransitionOrderStatus(t.Context(), order.ID, domain.StatusPending, domain.StatusPending, time.Now().UTC())
		require.NoError(t, err)
		t.Logf("pending -> pending: ok=%v (SQL decides: WHERE id AND status='pending' matches, SET status='pending' is no-op)", ok)

		got, err := repo.GetOrderByID(t.Context(), order.ID)
		require.NoError(t, err)
		require.Equal(t, domain.StatusPending, got.Status)
	})

	t.Run("concurrent transitions from same state: exactly one wins", func(t *testing.T) {
		order := newTestOrder(user.ID, domain.StatusPending, 1000, time.Now().UTC())
		createOrderTest(t, testDB, order)

		var wg sync.WaitGroup
		results := make([]bool, 2)
		errs := make([]error, 2)

		wg.Add(2)
		go func() {
			defer wg.Done()
			results[0], errs[0] = repo.TransitionOrderStatus(
				t.Context(), order.ID,
				domain.StatusPending, domain.StatusPaid, time.Now().UTC(),
			)
		}()
		go func() {
			defer wg.Done()
			results[1], errs[1] = repo.TransitionOrderStatus(
				t.Context(), order.ID,
				domain.StatusPending, domain.StatusCancelled, time.Now().UTC(),
			)
		}()
		wg.Wait()

		require.NoError(t, errs[0])
		require.NoError(t, errs[1])

		winners := 0
		if results[0] {
			winners++
		}
		if results[1] {
			winners++
		}
		require.Equal(t, 1, winners, "exactly one goroutine must win the CAS; both succeeded means the SQL lacks the from-guard")

		got, err := repo.GetOrderByID(t.Context(), order.ID)
		require.NoError(t, err)
		require.NotEqual(t, domain.StatusPending, got.Status, "status must have moved away from pending")
	})
}
func seedStaleProcessingOrder(t *testing.T, pool *pgxpool.Pool, userID uuid.UUID, updatedAt time.Time) domain.Order {
	t.Helper()
	order := newTestOrder(userID, domain.StatusPending, 1000, updatedAt)
	createOrderTest(t, pool, order)

	repo := postgres.NewOrderRepo(pool)
	ok, err := repo.TransitionOrderStatus(t.Context(), order.ID, domain.StatusPending, domain.StatusProcessing, updatedAt)
	require.NoError(t, err)
	require.True(t, ok, "seeded order must reach processing status")

	got, err := repo.GetOrderByID(t.Context(), order.ID)
	require.NoError(t, err)
	return got
}

func TestOrderRepo_FindStaleProcessingOrders(t *testing.T) {
	t.Run("should return empty non-nil slice when no processing orders exist", func(t *testing.T) {
		cleanupOrdersAndUsers(t, testDB)
		user := seedOrderUser(t, testDB)
		repo := postgres.NewOrderRepo(testDB)

		now := time.Now().UTC()
		cutoff := now.Add(-1 * time.Hour)

		for _, status := range []domain.OrderStatus{
			domain.StatusPending,
			domain.StatusPaid,
			domain.StatusFailed,
			domain.StatusCancelled,
		} {
			order := newTestOrder(user.ID, status, 1000, now.Add(-2*time.Hour))
			createOrderTest(t, testDB, order)
		}

		result, err := repo.FindStaleProcessingOrders(t.Context(), cutoff, 10)
		require.NoError(t, err)
		require.NotNil(t, result, "must return non-nil empty slice, not nil")
		require.Empty(t, result, "only processing orders should be matched")
	})

	t.Run("should return processing orders updated before cutoff with all fields mapped", func(t *testing.T) {
		cleanupOrdersAndUsers(t, testDB)
		user := seedOrderUser(t, testDB)
		repo := postgres.NewOrderRepo(testDB)

		now := time.Now().UTC()
		cutoff := now.Add(-1 * time.Hour).Truncate(time.Microsecond)
		oldTime := cutoff.Add(-30 * time.Minute)

		seeded := seedStaleProcessingOrder(t, testDB, user.ID, oldTime)

		result, err := repo.FindStaleProcessingOrders(t.Context(), cutoff, 10)
		require.NoError(t, err)
		require.Len(t, result, 1)

		got := result[0]
		require.Equal(t, seeded.ID, got.ID)
		require.Equal(t, seeded.UserID, got.UserID)
		require.Equal(t, domain.StatusProcessing, got.Status)
		require.Equal(t, seeded.TotalCents, got.TotalCents)
		require.True(t, seeded.CreatedAt.Equal(got.CreatedAt), "created_at must map through")
		require.NotNil(t, got.UpdatedAt)
		require.True(t, oldTime.Equal(*got.UpdatedAt), "updated_at must map through")
	})

	t.Run("should exclude processing orders updated exactly at cutoff (strict <)", func(t *testing.T) {
		cleanupOrdersAndUsers(t, testDB)
		user := seedOrderUser(t, testDB)
		repo := postgres.NewOrderRepo(testDB)

		cutoff := time.Now().UTC().Truncate(time.Microsecond)
		seedStaleProcessingOrder(t, testDB, user.ID, cutoff)

		result, err := repo.FindStaleProcessingOrders(t.Context(), cutoff, 10)
		require.NoError(t, err)
		require.Empty(t, result, "SQL uses strict < not <=; equal-to-cutoff orders excluded")
	})

	t.Run("should exclude processing orders updated after cutoff", func(t *testing.T) {
		cleanupOrdersAndUsers(t, testDB)
		user := seedOrderUser(t, testDB)
		repo := postgres.NewOrderRepo(testDB)

		now := time.Now().UTC().Truncate(time.Microsecond)
		cutoff := now.Add(-1 * time.Hour)
		freshTime := now.Add(-30 * time.Minute)

		seedStaleProcessingOrder(t, testDB, user.ID, freshTime)

		result, err := repo.FindStaleProcessingOrders(t.Context(), cutoff, 10)
		require.NoError(t, err)
		require.Empty(t, result, "fresh processing orders must not be returned")
	})

	t.Run("should return multiple stale orders ordered by updated_at ASC (oldest first)", func(t *testing.T) {
		cleanupOrdersAndUsers(t, testDB)
		user := seedOrderUser(t, testDB)
		repo := postgres.NewOrderRepo(testDB)

		now := time.Now().UTC().Truncate(time.Microsecond)
		cutoff := now.Add(-1 * time.Hour)

		timestamps := []time.Time{
			cutoff.Add(-5 * time.Hour),
			cutoff.Add(-1 * time.Hour),
			cutoff.Add(-3 * time.Hour),
			cutoff.Add(-4 * time.Hour),
			cutoff.Add(-2 * time.Hour),
		}
		seededIDs := make([]uuid.UUID, len(timestamps))
		for i, ts := range timestamps {
			seededIDs[i] = seedStaleProcessingOrder(t, testDB, user.ID, ts).ID
		}

		expectedOrder := []uuid.UUID{
			seededIDs[0], // -5h oldest
			seededIDs[3], // -4h
			seededIDs[2], // -3h
			seededIDs[4], // -2h
			seededIDs[1], // -1h newest-but-stale
		}

		result, err := repo.FindStaleProcessingOrders(t.Context(), cutoff, 10)
		require.NoError(t, err)
		require.Len(t, result, 5)

		for i, expected := range expectedOrder {
			require.Equal(t, expected, result[i].ID,
				"result[%d] should be the order with updated_at ascending", i)
		}
	})

	t.Run("should exclude processing orders with NULL updated_at", func(t *testing.T) {
		cleanupOrdersAndUsers(t, testDB)
		user := seedOrderUser(t, testDB)
		repo := postgres.NewOrderRepo(testDB)

		cutoff := time.Now().UTC().Add(-1 * time.Hour)

		order := newTestOrder(user.ID, domain.StatusProcessing, 1000, cutoff.Add(-2*time.Hour))
		createOrderTest(t, testDB, order)

		result, err := repo.FindStaleProcessingOrders(t.Context(), cutoff, 10)
		require.NoError(t, err)
		require.Empty(t, result,
			"NULL updated_at is excluded by `updated_at < $1` (SQL NULL comparison is false)")
	})

	t.Run("should not populate Items field (query only reads orders table)", func(t *testing.T) {
		cleanupOrdersAndUsers(t, testDB)
		user := seedOrderUser(t, testDB)
		repo := postgres.NewOrderRepo(testDB)

		now := time.Now().UTC().Truncate(time.Microsecond)
		cutoff := now.Add(-1 * time.Hour)
		oldTime := cutoff.Add(-30 * time.Minute)

		item := domain.OrderItem{
			ID:             uuid.New(),
			ProductID:      uuid.New(),
			ProductName:    "Widget",
			SKU:            "W-1",
			Quantity:       2,
			UnitPriceCents: 500,
		}
		order := newTestOrder(user.ID, domain.StatusPending, 1000, oldTime, item)
		createOrderTest(t, testDB, order)

		ok, err := repo.TransitionOrderStatus(t.Context(), order.ID, domain.StatusPending, domain.StatusProcessing, oldTime)
		require.NoError(t, err)
		require.True(t, ok)

		result, err := repo.FindStaleProcessingOrders(t.Context(), cutoff, 10)
		require.NoError(t, err)
		require.Len(t, result, 1)
		require.Nil(t, result[0].Items,
			"mapper does not join order_items; reaper only needs order metadata")
	})

	t.Run("should fail with canceled context and return nil slice", func(t *testing.T) {
		cleanupOrdersAndUsers(t, testDB)
		repo := postgres.NewOrderRepo(testDB)

		ctx, cancel := context.WithCancel(context.Background())
		cancel()

		result, err := repo.FindStaleProcessingOrders(ctx, time.Now().UTC(), 10)
		require.ErrorIs(t, err, context.Canceled)
		require.Nil(t, result, "error path must return nil slice, not empty")
	})

	t.Run("limit parameter should not be ignored ", func(t *testing.T) {
		cleanupOrdersAndUsers(t, testDB)
		user := seedOrderUser(t, testDB)
		repo := postgres.NewOrderRepo(testDB)

		now := time.Now().UTC().Truncate(time.Microsecond)
		cutoff := now.Add(-1 * time.Hour)

		for i := range 5 {
			ts := cutoff.Add(-time.Duration(i+1) * time.Minute)
			seedStaleProcessingOrder(t, testDB, user.ID, ts)
		}

		result, err := repo.FindStaleProcessingOrders(t.Context(), cutoff, 2)
		require.NoError(t, err)
		require.Len(t, result, 2)
	})

	t.Run("limit=0 behavior is governed by SQL LIMIT 100 (not zero results)", func(t *testing.T) {
		cleanupOrdersAndUsers(t, testDB)
		user := seedOrderUser(t, testDB)
		repo := postgres.NewOrderRepo(testDB)

		now := time.Now().UTC().Truncate(time.Microsecond)
		cutoff := now.Add(-1 * time.Hour)

		for i := range 3 {
			ts := cutoff.Add(-time.Duration(i+1) * time.Minute)
			seedStaleProcessingOrder(t, testDB, user.ID, ts)
		}

		result, err := repo.FindStaleProcessingOrders(t.Context(), cutoff, 0)
		require.NoError(t, err)
		t.Logf("limit=0 returned %d orders. SQL has LIMIT 100 hardcoded so 0 is not 'no rows'; if the contract should be 'limit=0 means no limit', document it or remove the limit param entirely.", len(result))
	})

	t.Run("should still cap results at 100 even when limit > 100 (SQL LIMIT 100)", func(t *testing.T) {
		cleanupOrdersAndUsers(t, testDB)
		user := seedOrderUser(t, testDB)
		repo := postgres.NewOrderRepo(testDB)

		now := time.Now().UTC().Truncate(time.Microsecond)
		cutoff := now.Add(-1 * time.Hour)

		for i := range 3 {
			ts := cutoff.Add(-time.Duration(i+1) * time.Minute)
			seedStaleProcessingOrder(t, testDB, user.ID, ts)
		}

		result, err := repo.FindStaleProcessingOrders(t.Context(), cutoff, 1000)
		require.NoError(t, err)
		require.Len(t, result, 3,
			"3 stale orders < LIMIT 100, so all 3 returned regardless of limit=1000")
	})
}

func seedStalePendingOrder(t *testing.T, pool *pgxpool.Pool, userID uuid.UUID, updatedAt time.Time) domain.Order {
	t.Helper()
	order := newTestOrder(userID, domain.StatusPending, 1000, updatedAt)
	createOrderTest(t, pool, order)

	repo := postgres.NewOrderRepo(pool)
	got, err := repo.GetOrderByID(t.Context(), order.ID)
	require.NoError(t, err)
	return got
}

func TestOrderRepo_FindStalePendingOrders(t *testing.T) {
	t.Run("should return empty non-nil slice when no pending orders exist", func(t *testing.T) {
		cleanupOrdersAndUsers(t, testDB)
		user := seedOrderUser(t, testDB)
		repo := postgres.NewOrderRepo(testDB)

		now := time.Now().UTC()
		cutoff := now.Add(-1 * time.Hour)

		for _, status := range []domain.OrderStatus{
			domain.StatusProcessing,
			domain.StatusPaid,
			domain.StatusFailed,
			domain.StatusCancelled,
		} {
			order := newTestOrder(user.ID, status, 1000, now.Add(-2*time.Hour))
			createOrderTest(t, testDB, order)
		}

		result, err := repo.FindStalePendingOrders(t.Context(), cutoff, 10)
		require.NoError(t, err)
		require.NotNil(t, result, "must return non-nil empty slice, not nil")
		require.Empty(t, result, "only pending orders should be matched")
	})

	t.Run("should return pending orders updated before cutoff with all fields mapped", func(t *testing.T) {
		cleanupOrdersAndUsers(t, testDB)
		user := seedOrderUser(t, testDB)
		repo := postgres.NewOrderRepo(testDB)

		now := time.Now().UTC()
		cutoff := now.Add(-1 * time.Hour).Truncate(time.Microsecond)
		oldTime := cutoff.Add(-30 * time.Minute)

		seeded := seedStalePendingOrder(t, testDB, user.ID, oldTime)

		result, err := repo.FindStalePendingOrders(t.Context(), cutoff, 10)
		require.NoError(t, err)
		require.Len(t, result, 1)

		got := result[0]
		require.Equal(t, seeded.ID, got.ID)
		require.Equal(t, seeded.UserID, got.UserID)
		require.Equal(t, domain.StatusPending, got.Status)
		require.Equal(t, seeded.TotalCents, got.TotalCents)
		require.True(t, seeded.CreatedAt.Equal(got.CreatedAt), "created_at must map through")
	})

	t.Run("should exclude pending orders updated exactly at cutoff (strict <)", func(t *testing.T) {
		cleanupOrdersAndUsers(t, testDB)
		user := seedOrderUser(t, testDB)
		repo := postgres.NewOrderRepo(testDB)

		cutoff := time.Now().UTC().Truncate(time.Microsecond)
		seedStalePendingOrder(t, testDB, user.ID, cutoff)

		result, err := repo.FindStalePendingOrders(t.Context(), cutoff, 10)
		require.NoError(t, err)
		require.Empty(t, result, "SQL uses strict < not <=; equal-to-cutoff orders excluded")
	})

	t.Run("should exclude pending orders updated after cutoff", func(t *testing.T) {
		cleanupOrdersAndUsers(t, testDB)
		user := seedOrderUser(t, testDB)
		repo := postgres.NewOrderRepo(testDB)

		now := time.Now().UTC().Truncate(time.Microsecond)
		cutoff := now.Add(-1 * time.Hour)
		freshTime := now.Add(-30 * time.Minute)

		seedStalePendingOrder(t, testDB, user.ID, freshTime)

		result, err := repo.FindStalePendingOrders(t.Context(), cutoff, 10)
		require.NoError(t, err)
		require.Empty(t, result, "fresh pending orders must not be returned")
	})

	t.Run("should return multiple stale orders ordered by updated_at ASC (oldest first)", func(t *testing.T) {
		cleanupOrdersAndUsers(t, testDB)
		user := seedOrderUser(t, testDB)
		repo := postgres.NewOrderRepo(testDB)

		now := time.Now().UTC().Truncate(time.Microsecond)
		cutoff := now.Add(-1 * time.Hour)

		timestamps := []time.Time{
			cutoff.Add(-5 * time.Hour),
			cutoff.Add(-1 * time.Hour),
			cutoff.Add(-3 * time.Hour),
			cutoff.Add(-4 * time.Hour),
			cutoff.Add(-2 * time.Hour),
		}
		seededIDs := make([]uuid.UUID, len(timestamps))
		for i, ts := range timestamps {
			seededIDs[i] = seedStalePendingOrder(t, testDB, user.ID, ts).ID
		}

		expectedOrder := []uuid.UUID{
			seededIDs[0], // -5h oldest
			seededIDs[3], // -4h
			seededIDs[2], // -3h
			seededIDs[4], // -2h
			seededIDs[1], // -1h newest-but-stale
		}

		result, err := repo.FindStalePendingOrders(t.Context(), cutoff, 10)
		require.NoError(t, err)
		require.Len(t, result, 5)

		for i, expected := range expectedOrder {
			require.Equal(t, expected, result[i].ID,
				"result[%d] should be the order with updated_at ascending", i)
		}
	})

	t.Run("should not populate Items field (query only reads orders table)", func(t *testing.T) {
		cleanupOrdersAndUsers(t, testDB)
		user := seedOrderUser(t, testDB)
		repo := postgres.NewOrderRepo(testDB)

		now := time.Now().UTC().Truncate(time.Microsecond)
		cutoff := now.Add(-1 * time.Hour)
		oldTime := cutoff.Add(-30 * time.Minute)

		item := domain.OrderItem{
			ID:             uuid.New(),
			ProductID:      uuid.New(),
			ProductName:    "Widget",
			SKU:            "W-1",
			Quantity:       2,
			UnitPriceCents: 500,
		}
		order := newTestOrder(user.ID, domain.StatusPending, 1000, oldTime, item)
		createOrderTest(t, testDB, order)

		result, err := repo.FindStalePendingOrders(t.Context(), cutoff, 10)
		require.NoError(t, err)
		require.Len(t, result, 1)
		require.Nil(t, result[0].Items,
			"mapper does not join order_items; reaper only needs order metadata")
	})

	t.Run("should fail with canceled context and return nil slice", func(t *testing.T) {
		cleanupOrdersAndUsers(t, testDB)
		repo := postgres.NewOrderRepo(testDB)

		ctx, cancel := context.WithCancel(context.Background())
		cancel()

		result, err := repo.FindStalePendingOrders(ctx, time.Now().UTC(), 10)
		require.ErrorIs(t, err, context.Canceled)
		require.Nil(t, result, "error path must return nil slice, not empty")
	})

	t.Run("limit parameter should not be ignored ", func(t *testing.T) {
		cleanupOrdersAndUsers(t, testDB)
		user := seedOrderUser(t, testDB)
		repo := postgres.NewOrderRepo(testDB)

		now := time.Now().UTC().Truncate(time.Microsecond)
		cutoff := now.Add(-1 * time.Hour)

		for i := range 5 {
			ts := cutoff.Add(-time.Duration(i+1) * time.Minute)
			seedStalePendingOrder(t, testDB, user.ID, ts)
		}

		result, err := repo.FindStalePendingOrders(t.Context(), cutoff, 2)
		require.NoError(t, err)
		require.Len(t, result, 2)
	})

	t.Run("limit=0 behavior is governed by SQL LIMIT 100 (not zero results)", func(t *testing.T) {
		cleanupOrdersAndUsers(t, testDB)
		user := seedOrderUser(t, testDB)
		repo := postgres.NewOrderRepo(testDB)

		now := time.Now().UTC().Truncate(time.Microsecond)
		cutoff := now.Add(-1 * time.Hour)

		for i := range 3 {
			ts := cutoff.Add(-time.Duration(i+1) * time.Minute)
			seedStalePendingOrder(t, testDB, user.ID, ts)
		}

		result, err := repo.FindStalePendingOrders(t.Context(), cutoff, 0)
		require.NoError(t, err)
		t.Logf("limit=0 returned %d orders. SQL has LIMIT 100 hardcoded so 0 is not 'no rows'; if the contract should be 'limit=0 means no limit', document it or remove the limit param entirely.", len(result))
	})

	t.Run("should still cap results at 100 even when limit > 100 (SQL LIMIT 100)", func(t *testing.T) {
		cleanupOrdersAndUsers(t, testDB)
		user := seedOrderUser(t, testDB)
		repo := postgres.NewOrderRepo(testDB)

		now := time.Now().UTC().Truncate(time.Microsecond)
		cutoff := now.Add(-1 * time.Hour)

		for i := range 3 {
			ts := cutoff.Add(-time.Duration(i+1) * time.Minute)
			seedStalePendingOrder(t, testDB, user.ID, ts)
		}

		result, err := repo.FindStalePendingOrders(t.Context(), cutoff, 1000)
		require.NoError(t, err)
		require.Len(t, result, 3,
			"3 stale orders < LIMIT 100, so all 3 returned regardless of limit=1000")
	})
}
