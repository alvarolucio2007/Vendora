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

	t.Run("should propagate the exact context to the repository", func(t *testing.T) {
		svc, repo := setupOrderTest(t)
		type ctxKey string
		ctx := context.WithValue(context.Background(), ctxKey("trace_id"), "12345")

		repo.EXPECT().CreateOrder(ctx, gomock.Any()).Return(nil)
		pub.EXPECT().PublishOrderCreated(gomock.Any(), gomock.AssignableToTypeOf(domain.OrderCreated{})).MaxTimes(1)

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

func TestOrderService_UpdateStatusOrder(t *testing.T) {
	orderID := uuid.New()

	t.Run("should update status successfully", func(t *testing.T) {
		svc, repo := setupOrderTest(t)

		repo.EXPECT().UpdateStatusOrder(gomock.Any(), orderID, domain.StatusCancelled).Return(nil)

		err := svc.UpdateStatusOrder(t.Context(), orderID, "cancelled")
		require.NoError(t, err)
	})

	t.Run("should abort on empty status string", func(t *testing.T) {
		svc, repo := setupOrderTest(t)

		repo.EXPECT().UpdateStatusOrder(gomock.Any(), gomock.Any(), gomock.Any()).Times(0)

		err := svc.UpdateStatusOrder(t.Context(), orderID, "")
		require.ErrorIs(t, err, domain.ErrInvalidStatus)
	})

	t.Run("should abort on invalid status string", func(t *testing.T) {
		svc, repo := setupOrderTest(t)

		repo.EXPECT().UpdateStatusOrder(gomock.Any(), gomock.Any(), gomock.Any()).Times(0)

		err := svc.UpdateStatusOrder(t.Context(), orderID, "invalid")
		require.ErrorIs(t, err, domain.ErrInvalidStatus)
	})

	t.Run("should propagate repo error", func(t *testing.T) {
		svc, repo := setupOrderTest(t)

		repo.EXPECT().UpdateStatusOrder(gomock.Any(), orderID, domain.StatusPaid).Return(domain.ErrNotFound)

		err := svc.UpdateStatusOrder(t.Context(), orderID, "paid")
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
