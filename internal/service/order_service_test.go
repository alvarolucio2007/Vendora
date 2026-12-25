package service_test

import (
	"context"
	"errors"
	"testing"
	"time"
	"uuid"

	"github.com/stretchr/testify/require"
	"go.uber.org/mock/gomock"

	"github.com/alvarolucio2007/vendora/internal/domain"
	"github.com/alvarolucio2007/vendora/internal/mocks"
	"github.com/alvarolucio2007/vendora/internal/service"
)

var pub *mocks.MockEventPublisher

func setupOrderTest(t *testing.T) (*service.OrderService, *mocks.MockOrderRepository) {
	t.Helper()
	ctrl := gomock.NewController(t)
	repo := mocks.NewMockOrderRepository(ctrl)
	pub = mocks.NewMockEventPublisher(ctrl)
	return service.NewOrderService(repo, pub), repo
}

func TestOrderService_CreateOrder(t *testing.T) {
	validPayload := service.CreateOrderPayload{
		UserID:     uuid.New(),
		Status:     "pending",
		TotalCents: 5000,
		Items: []service.CreateOrderItemPayload{
			{ProductID: uuid.New(), ProductName: "Item 1", SKU: "SKU-1", Quantity: 1, UnitPriceCents: 5000},
		},
	}

	t.Run("should generate IDs, set CreatedAt and persist order", func(t *testing.T) {
		svc, repo := setupOrderTest(t)

		repo.EXPECT().CreateOrder(gomock.Any(), gomock.AssignableToTypeOf(domain.Order{})).DoAndReturn(
			func(_ context.Context, o domain.Order) error {
				require.NotEqual(t, uuid.Nil(), o.ID)
				require.Equal(t, validPayload.UserID, o.UserID)
				require.Equal(t, domain.StatusPending, o.Status)
				require.Equal(t, int64(5000), o.TotalCents)
				require.WithinDuration(t, time.Now(), o.CreatedAt, time.Second)
				require.Len(t, o.Items, 1)
				require.NotEqual(t, uuid.Nil(), o.Items[0].ID)
				require.Equal(t, "Item 1", o.Items[0].ProductName)
				require.Equal(t, int32(1), o.Items[0].Quantity)
				return nil
			},
		)
		pub.EXPECT().PublishOrderCreated(gomock.Any(), gomock.AssignableToTypeOf(domain.OrderCreated{})).MaxTimes(1)

		orderID, err := svc.CreateOrder(t.Context(), validPayload)
		require.NoError(t, err)
		require.NotEqual(t, uuid.Nil(), orderID)
	})

	t.Run("should accept nil items list", func(t *testing.T) {
		svc, repo := setupOrderTest(t)
		payload := validPayload
		payload.Items = nil

		repo.EXPECT().CreateOrder(gomock.Any(), gomock.Any()).DoAndReturn(
			func(_ context.Context, o domain.Order) error {
				require.Empty(t, o.Items)
				return nil
			},
		)
		pub.EXPECT().PublishOrderCreated(gomock.Any(), gomock.AssignableToTypeOf(domain.OrderCreated{})).MaxTimes(1)

		_, err := svc.CreateOrder(t.Context(), payload)
		require.NoError(t, err)
	})

	t.Run("should accept empty items slice", func(t *testing.T) {
		svc, repo := setupOrderTest(t)
		payload := validPayload
		payload.Items = []service.CreateOrderItemPayload{}

		repo.EXPECT().CreateOrder(gomock.Any(), gomock.Any()).DoAndReturn(
			func(_ context.Context, o domain.Order) error {
				require.Empty(t, o.Items)
				return nil
			},
		)
		pub.EXPECT().PublishOrderCreated(gomock.Any(), gomock.AssignableToTypeOf(domain.OrderCreated{})).MaxTimes(1)

		_, err := svc.CreateOrder(t.Context(), payload)
		require.NoError(t, err)
	})

	t.Run("should abort on invalid status string", func(t *testing.T) {
		svc, repo := setupOrderTest(t)
		payload := validPayload
		payload.Status = "invalid-status"

		repo.EXPECT().CreateOrder(gomock.Any(), gomock.Any()).Times(0)

		_, err := svc.CreateOrder(t.Context(), payload)
		require.ErrorIs(t, err, domain.ErrInvalidStatus)
	})

	t.Run("should reject status with leading or trailing spaces", func(t *testing.T) {
		svc, repo := setupOrderTest(t)
		payload := validPayload
		payload.Status = " pending "

		repo.EXPECT().CreateOrder(gomock.Any(), gomock.Any()).Times(0)

		_, err := svc.CreateOrder(t.Context(), payload)
		require.ErrorIs(t, err, domain.ErrInvalidStatus)
	})

	t.Run("should propagate the context with span values to the repository", func(t *testing.T) {
		svc, repo := setupOrderTest(t)
		type ctxKey string
		traceKey := ctxKey("trace_id")
		ctx := context.WithValue(context.Background(), traceKey, "12345")

		hasTrace := gomock.Cond(func(x any) bool {
			c, ok := x.(context.Context)
			return ok && c.Value(traceKey) == "12345"
		})

		repo.EXPECT().CreateOrder(hasTrace, gomock.Any()).Return(nil)
		pub.EXPECT().PublishOrderCreated(hasTrace, gomock.AssignableToTypeOf(domain.OrderCreated{})).MaxTimes(1)

		_, err := svc.CreateOrder(ctx, validPayload)
		require.NoError(t, err)
	})

	t.Run("should allow zero or negative values passing to repo", func(t *testing.T) {
		svc, repo := setupOrderTest(t)
		payload := service.CreateOrderPayload{
			Status:     "pending",
			TotalCents: -500,
			Items: []service.CreateOrderItemPayload{
				{Quantity: -1, UnitPriceCents: -100},
			},
		}
		repo.EXPECT().CreateOrder(gomock.Any(), gomock.Any()).MaxTimes(0)
		_, err := svc.CreateOrder(t.Context(), payload)
		require.ErrorIs(t, err, domain.ErrInvalidInput)
	})

	t.Run("should propagate repo error", func(t *testing.T) {
		svc, repo := setupOrderTest(t)

		repo.EXPECT().CreateOrder(gomock.Any(), gomock.Any()).Return(errors.New("fk violation"))

		_, err := svc.CreateOrder(t.Context(), validPayload)
		require.ErrorContains(t, err, "fk violation")
	})
}

func TestOrderService_GetOrderByID(t *testing.T) {
	t.Run("should return order", func(t *testing.T) {
		svc, repo := setupOrderTest(t)
		id := uuid.New()
		expectedOrder := domain.Order{ID: id}

		repo.EXPECT().GetOrderByID(gomock.Any(), id).Return(expectedOrder, nil)

		order, err := svc.GetOrderByID(t.Context(), id)
		require.NoError(t, err)
		require.Equal(t, expectedOrder, order)
	})

	t.Run("should pass uuid.Nil to repo", func(t *testing.T) {
		svc, repo := setupOrderTest(t)

		repo.EXPECT().GetOrderByID(gomock.Any(), uuid.Nil()).Return(domain.Order{}, domain.ErrNotFound)

		_, err := svc.GetOrderByID(t.Context(), uuid.Nil())
		require.ErrorIs(t, err, domain.ErrNotFound)
	})

	t.Run("should propagate repo error", func(t *testing.T) {
		svc, repo := setupOrderTest(t)
		id := uuid.New()

		repo.EXPECT().GetOrderByID(gomock.Any(), id).Return(domain.Order{}, domain.ErrNotFound)

		_, err := svc.GetOrderByID(t.Context(), id)
		require.ErrorIs(t, err, domain.ErrNotFound)
	})
}

func TestOrderService_GetOrderByUserID(t *testing.T) {
	t.Run("should return list of orders", func(t *testing.T) {
		svc, repo := setupOrderTest(t)
		userID := uuid.New()
		expectedOrders := []domain.Order{{ID: uuid.New()}, {ID: uuid.New()}}

		repo.EXPECT().GetOrdersByUserID(gomock.Any(), userID).Return(expectedOrders, nil)

		orders, err := svc.GetOrderByUserID(t.Context(), userID)
		require.NoError(t, err)
		require.Equal(t, expectedOrders, orders)
	})

	t.Run("should return empty slice when repo returns empty slice", func(t *testing.T) {
		svc, repo := setupOrderTest(t)
		userID := uuid.New()

		repo.EXPECT().GetOrdersByUserID(gomock.Any(), userID).Return([]domain.Order{}, nil)

		orders, err := svc.GetOrderByUserID(t.Context(), userID)
		require.NoError(t, err)
		require.NotNil(t, orders)
		require.Empty(t, orders)
	})

	t.Run("should return nil when repo returns nil slice", func(t *testing.T) {
		svc, repo := setupOrderTest(t)
		userID := uuid.New()

		repo.EXPECT().GetOrdersByUserID(gomock.Any(), userID).Return(nil, nil)

		orders, err := svc.GetOrderByUserID(t.Context(), userID)
		require.NoError(t, err)
		require.Nil(t, orders)
	})

	t.Run("should propagate repo error", func(t *testing.T) {
		svc, repo := setupOrderTest(t)
		userID := uuid.New()

		repo.EXPECT().GetOrdersByUserID(gomock.Any(), userID).Return(nil, errors.New("db error"))

		_, err := svc.GetOrderByUserID(t.Context(), userID)
		require.ErrorContains(t, err, "db error")
	})
}

func TestOrderService_UpdateOrder(t *testing.T) {
	orderID := uuid.New()

	t.Run("should update all provided fields", func(t *testing.T) {
		svc, repo := setupOrderTest(t)
		newUserID := uuid.New()
		newStatus := "paid"
		newTotal := int64(1500)

		repo.EXPECT().UpdateOrder(gomock.Any(), gomock.AssignableToTypeOf(domain.Order{})).DoAndReturn(
			func(_ context.Context, o domain.Order) error {
				require.Equal(t, orderID, o.ID)
				require.Equal(t, newUserID, o.UserID)
				require.Equal(t, domain.StatusPaid, o.Status)
				require.Equal(t, int64(1500), o.TotalCents)
				require.NotNil(t, o.UpdatedAt)
				return nil
			},
		)

		err := svc.UpdateOrder(t.Context(), service.UpdateOrderPayload{
			ID:         orderID,
			UserID:     &newUserID,
			Status:     &newStatus,
			TotalCents: &newTotal,
		})
		require.NoError(t, err)
	})

	t.Run("should update only provided fields and ignore nil pointers", func(t *testing.T) {
		svc, repo := setupOrderTest(t)
		newStatus := "paid"

		repo.EXPECT().UpdateOrder(gomock.Any(), gomock.AssignableToTypeOf(domain.Order{})).DoAndReturn(
			func(_ context.Context, o domain.Order) error {
				require.Equal(t, orderID, o.ID)
				require.Equal(t, domain.StatusPaid, o.Status)
				require.Equal(t, uuid.Nil(), o.UserID)
				require.Equal(t, int64(0), o.TotalCents)
				require.NotNil(t, o.UpdatedAt)
				return nil
			},
		)

		err := svc.UpdateOrder(t.Context(), service.UpdateOrderPayload{
			ID:     orderID,
			Status: &newStatus,
		})
		require.NoError(t, err)
	})

	t.Run("should ignore empty status string", func(t *testing.T) {
		svc, repo := setupOrderTest(t)
		emptyStr := ""

		repo.EXPECT().UpdateOrder(gomock.Any(), gomock.Any()).DoAndReturn(
			func(_ context.Context, o domain.Order) error {
				require.Equal(t, domain.OrderStatus(0), o.Status)
				return nil
			},
		)

		err := svc.UpdateOrder(t.Context(), service.UpdateOrderPayload{
			ID:     orderID,
			Status: &emptyStr,
		})
		require.NoError(t, err)
	})

	t.Run("should ignore nil UserID and uuid.Nil UserID", func(t *testing.T) {
		svc, repo := setupOrderTest(t)
		nilUUID := uuid.Nil()

		repo.EXPECT().UpdateOrder(gomock.Any(), gomock.Any()).DoAndReturn(
			func(_ context.Context, o domain.Order) error {
				require.Equal(t, uuid.Nil(), o.UserID)
				return nil
			},
		)

		err := svc.UpdateOrder(t.Context(), service.UpdateOrderPayload{
			ID:     orderID,
			UserID: &nilUUID,
		})
		require.NoError(t, err)
	})

	t.Run("should allow updating TotalCents to zero", func(t *testing.T) {
		svc, repo := setupOrderTest(t)
		zero := int64(0)

		repo.EXPECT().UpdateOrder(gomock.Any(), gomock.Any()).DoAndReturn(
			func(_ context.Context, o domain.Order) error {
				require.Equal(t, int64(0), o.TotalCents)
				return nil
			},
		)

		err := svc.UpdateOrder(t.Context(), service.UpdateOrderPayload{
			ID:         orderID,
			TotalCents: &zero,
		})
		require.NoError(t, err)
	})

	t.Run("should allow negative TotalCents", func(t *testing.T) {
		svc, repo := setupOrderTest(t)
		negativeTotal := int64(-1000)

		repo.EXPECT().UpdateOrder(gomock.Any(), gomock.Any()).DoAndReturn(
			func(_ context.Context, o domain.Order) error {
				require.Equal(t, int64(-1000), o.TotalCents)
				return nil
			},
		)

		err := svc.UpdateOrder(t.Context(), service.UpdateOrderPayload{
			ID:         orderID,
			TotalCents: &negativeTotal,
		})
		require.NoError(t, err)
	})

	t.Run("should abort on invalid status string", func(t *testing.T) {
		svc, repo := setupOrderTest(t)
		invalidStatus := "invalid"

		repo.EXPECT().UpdateOrder(gomock.Any(), gomock.Any()).Times(0)

		err := svc.UpdateOrder(t.Context(), service.UpdateOrderPayload{
			ID:     orderID,
			Status: &invalidStatus,
		})
		require.ErrorIs(t, err, domain.ErrInvalidStatus)
	})

	t.Run("should abort on status with leading or trailing spaces", func(t *testing.T) {
		svc, repo := setupOrderTest(t)
		invalidStatus := "  PAID  "

		repo.EXPECT().UpdateOrder(gomock.Any(), gomock.Any()).Times(0)

		err := svc.UpdateOrder(t.Context(), service.UpdateOrderPayload{
			ID:     orderID,
			Status: &invalidStatus,
		})
		require.ErrorIs(t, err, domain.ErrInvalidStatus)
	})

	t.Run("should propagate repo error", func(t *testing.T) {
		svc, repo := setupOrderTest(t)
		status := "paid"

		repo.EXPECT().UpdateOrder(gomock.Any(), gomock.Any()).Return(domain.ErrNotFound)

		err := svc.UpdateOrder(t.Context(), service.UpdateOrderPayload{
			ID:     orderID,
			Status: &status,
		})
		require.ErrorIs(t, err, domain.ErrNotFound)
	})
}

func TestOrderService_DeleteOrder(t *testing.T) {
	orderID := uuid.New()

	t.Run("should delete successfully", func(t *testing.T) {
		svc, repo := setupOrderTest(t)

		repo.EXPECT().DeleteOrder(gomock.Any(), orderID).Return(nil)

		err := svc.DeleteOrder(t.Context(), orderID)
		require.NoError(t, err)
	})

	t.Run("should propagate repo error", func(t *testing.T) {
		svc, repo := setupOrderTest(t)

		repo.EXPECT().DeleteOrder(gomock.Any(), orderID).Return(errors.New("fk constraint"))

		err := svc.DeleteOrder(t.Context(), orderID)
		require.ErrorContains(t, err, "fk constraint")
	})
}
func TestOrderService_TransitionOrderStatus(t *testing.T) {
	orderID := uuid.New()

	t.Run("should pass valid transitions to repo", func(t *testing.T) {
		cases := []struct {
			name     string
			from, to domain.OrderStatus
		}{
			{"pending -> processing", domain.StatusPending, domain.StatusProcessing},
			{"pending -> cancelled", domain.StatusPending, domain.StatusCancelled},
			{"processing -> paid", domain.StatusProcessing, domain.StatusPaid},
			{"processing -> failed", domain.StatusProcessing, domain.StatusFailed},
			{"processing -> cancelled", domain.StatusProcessing, domain.StatusCancelled},
		}

		for _, tc := range cases {
			t.Run(tc.name, func(t *testing.T) {
				svc, repo := setupOrderTest(t)

				repo.EXPECT().TransitionOrderStatus(
					gomock.Any(), orderID, tc.from, tc.to, gomock.Any(),
				).Return(true, nil)

				ok, err := svc.TransitionOrderStatus(t.Context(), orderID, tc.from, tc.to)
				require.NoError(t, err)
				require.True(t, ok)
			})
		}
	})

	t.Run("should reject uuid.Nil order id before hitting repo", func(t *testing.T) {
		svc, repo := setupOrderTest(t)

		repo.EXPECT().TransitionOrderStatus(
			gomock.Any(), gomock.Any(), gomock.Any(), gomock.Any(), gomock.Any(),
		).Times(0)

		ok, err := svc.TransitionOrderStatus(t.Context(), uuid.Nil(), domain.StatusPending, domain.StatusProcessing)
		require.ErrorIs(t, err, domain.ErrInvalidOrderID)
		require.False(t, ok)
	})

	t.Run("should reject from == to with ErrInvalidTransition", func(t *testing.T) {
		statuses := []domain.OrderStatus{
			domain.StatusPending,
			domain.StatusProcessing,
			domain.StatusPaid,
			domain.StatusFailed,
			domain.StatusCancelled,
		}

		for _, s := range statuses {
			t.Run(s.String(), func(t *testing.T) {
				svc, repo := setupOrderTest(t)

				repo.EXPECT().TransitionOrderStatus(
					gomock.Any(), gomock.Any(), gomock.Any(), gomock.Any(), gomock.Any(),
				).Times(0)

				ok, err := svc.TransitionOrderStatus(t.Context(), orderID, s, s)
				require.ErrorIs(t, err, domain.ErrInvalidTransition)
				require.False(t, ok)
			})
		}
	})

	t.Run("should reject invalid transitions per state machine", func(t *testing.T) {
		invalid := []struct {
			name     string
			from, to domain.OrderStatus
		}{
			{"pending -> paid", domain.StatusPending, domain.StatusPaid},
			{"pending -> failed", domain.StatusPending, domain.StatusFailed},
			{"paid -> pending", domain.StatusPaid, domain.StatusPending},
			{"paid -> processing", domain.StatusPaid, domain.StatusProcessing},
			{"paid -> failed", domain.StatusPaid, domain.StatusFailed},
			{"paid -> cancelled", domain.StatusPaid, domain.StatusCancelled},
			{"failed -> pending", domain.StatusFailed, domain.StatusPending},
			{"failed -> paid", domain.StatusFailed, domain.StatusPaid},
			{"failed -> processing", domain.StatusFailed, domain.StatusProcessing},
			{"failed -> cancelled", domain.StatusFailed, domain.StatusCancelled},
			{"cancelled -> pending", domain.StatusCancelled, domain.StatusPending},
			{"cancelled -> paid", domain.StatusCancelled, domain.StatusPaid},
			{"cancelled -> processing", domain.StatusCancelled, domain.StatusProcessing},
			{"cancelled -> failed", domain.StatusCancelled, domain.StatusFailed},
		}

		for _, tc := range invalid {
			t.Run(tc.name, func(t *testing.T) {
				svc, repo := setupOrderTest(t)

				repo.EXPECT().TransitionOrderStatus(
					gomock.Any(), gomock.Any(), gomock.Any(), gomock.Any(), gomock.Any(),
				).Times(0)

				ok, err := svc.TransitionOrderStatus(t.Context(), orderID, tc.from, tc.to)
				require.ErrorIs(t, err, domain.ErrInvalidTransition)
				require.False(t, ok)
			})
		}
	})

	t.Run("should reject unknown status values", func(t *testing.T) {
		svc, repo := setupOrderTest(t)

		repo.EXPECT().TransitionOrderStatus(
			gomock.Any(), gomock.Any(), gomock.Any(), gomock.Any(), gomock.Any(),
		).Times(0)

		ok, err := svc.TransitionOrderStatus(t.Context(), orderID, domain.OrderStatus(99), domain.OrderStatus(98))
		require.ErrorIs(t, err, domain.ErrInvalidTransition)
		require.False(t, ok)
	})

	t.Run("should reject known from with unknown to", func(t *testing.T) {
		svc, repo := setupOrderTest(t)

		repo.EXPECT().TransitionOrderStatus(
			gomock.Any(), gomock.Any(), gomock.Any(), gomock.Any(), gomock.Any(),
		).Times(0)

		ok, err := svc.TransitionOrderStatus(t.Context(), orderID, domain.StatusPending, domain.OrderStatus(99))
		require.ErrorIs(t, err, domain.ErrInvalidTransition)
		require.False(t, ok)
	})

	t.Run("should short-circuit nil orderID before invalid transition check", func(t *testing.T) {
		svc, repo := setupOrderTest(t)

		repo.EXPECT().TransitionOrderStatus(
			gomock.Any(), gomock.Any(), gomock.Any(), gomock.Any(), gomock.Any(),
		).Times(0)

		ok, err := svc.TransitionOrderStatus(t.Context(), uuid.Nil(), domain.StatusPaid, domain.StatusPaid)
		require.ErrorIs(t, err, domain.ErrInvalidOrderID, "nil orderID check must run before from==to check")
		require.False(t, ok)
	})

	t.Run("should return false when repo rejects transition (guard returned false)", func(t *testing.T) {
		svc, repo := setupOrderTest(t)

		repo.EXPECT().TransitionOrderStatus(
			gomock.Any(), orderID,
			domain.StatusPending, domain.StatusProcessing, gomock.Any(),
		).Return(false, nil)

		ok, err := svc.TransitionOrderStatus(t.Context(), orderID, domain.StatusPending, domain.StatusProcessing)
		require.NoError(t, err)
		require.False(t, ok)
	})

	t.Run("should propagate generic repo error", func(t *testing.T) {
		svc, repo := setupOrderTest(t)

		repo.EXPECT().TransitionOrderStatus(
			gomock.Any(), orderID,
			domain.StatusPending, domain.StatusProcessing, gomock.Any(),
		).Return(false, errors.New("db timeout"))

		ok, err := svc.TransitionOrderStatus(t.Context(), orderID, domain.StatusPending, domain.StatusProcessing)
		require.ErrorContains(t, err, "db timeout")
		require.False(t, ok)
	})

	t.Run("should propagate ErrOrderNotFound from repo", func(t *testing.T) {
		svc, repo := setupOrderTest(t)

		repo.EXPECT().TransitionOrderStatus(
			gomock.Any(), orderID,
			domain.StatusPending, domain.StatusProcessing, gomock.Any(),
		).Return(false, domain.ErrOrderNotFound)

		ok, err := svc.TransitionOrderStatus(t.Context(), orderID, domain.StatusPending, domain.StatusProcessing)
		require.ErrorIs(t, err, domain.ErrOrderNotFound)
		require.False(t, ok)
	})

	t.Run("should pass a recent UTC time to repo", func(t *testing.T) {
		svc, repo := setupOrderTest(t)

		before := time.Now().UTC()

		repo.EXPECT().TransitionOrderStatus(
			gomock.Any(), orderID,
			domain.StatusPending, domain.StatusProcessing,
			gomock.Any(),
		).DoAndReturn(func(_ context.Context, _ uuid.UUID, _, _ domain.OrderStatus, updatedAt time.Time) (bool, error) {
			after := time.Now().UTC()
			require.False(t, updatedAt.Before(before.Add(-time.Second)), "updatedAt should not be in the past")
			require.False(t, updatedAt.After(after.Add(time.Second)), "updatedAt should not be in the future")
			require.Equal(t, time.UTC, updatedAt.Location(), "updatedAt must be in UTC")
			return true, nil
		})

		ok, err := svc.TransitionOrderStatus(t.Context(), orderID, domain.StatusPending, domain.StatusProcessing)
		require.NoError(t, err)
		require.True(t, ok)
	})

	t.Run("should propagate the context with span values to repo", func(t *testing.T) {
		svc, repo := setupOrderTest(t)
		type ctxKey string
		traceKey := ctxKey("trace_id")
		ctx := context.WithValue(context.Background(), traceKey, "trace-abc-123")

		hasTrace := gomock.Cond(func(x any) bool {
			c, ok := x.(context.Context)
			return ok && c.Value(traceKey) == "trace-abc-123"
		})

		repo.EXPECT().TransitionOrderStatus(
			hasTrace, orderID,
			domain.StatusPending, domain.StatusProcessing, gomock.Any(),
		).Return(true, nil)

		ok, err := svc.TransitionOrderStatus(ctx, orderID, domain.StatusPending, domain.StatusProcessing)
		require.NoError(t, err)
		require.True(t, ok)
	})
}
