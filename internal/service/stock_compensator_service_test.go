package service_test

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"
	"uuid"

	"github.com/stretchr/testify/require"
	"go.uber.org/mock/gomock"

	"github.com/alvarolucio2007/vendora/internal/domain"
	"github.com/alvarolucio2007/vendora/internal/mocks"
	"github.com/alvarolucio2007/vendora/internal/service"
)

func setupStockCompensatorTest(t *testing.T) (
	*service.StockCompensatorService,
	*mocks.MockOrderRepository,
	*mocks.MockProductRepository,
	*mocks.MockStockReleaseRepository,
) {
	t.Helper()
	ctrl := gomock.NewController(t)
	orderRepo := mocks.NewMockOrderRepository(ctrl)
	productRepo := mocks.NewMockProductRepository(ctrl)
	releaseRepo := mocks.NewMockStockReleaseRepository(ctrl)
	svc := service.NewStockCompensatorService(orderRepo, productRepo, releaseRepo)
	return svc, orderRepo, productRepo, releaseRepo
}

func failedOrderWithItems(orderID uuid.UUID, items ...domain.OrderItem) domain.Order {
	return domain.Order{
		ID:     orderID,
		Status: domain.StatusFailed,
		Items:  items,
	}
}

func TestStockCompensatorService_Compensate(t *testing.T) {
	t.Run("should compensate failed order with single item", func(t *testing.T) {
		svc, orderRepo, productRepo, releaseRepo := setupStockCompensatorTest(t)

		orderID := uuid.New()
		productID := uuid.New()
		order := failedOrderWithItems(orderID, domain.OrderItem{ProductID: productID, Quantity: 5})

		orderRepo.EXPECT().GetOrderByID(gomock.Any(), orderID).Return(order, nil)
		releaseRepo.EXPECT().InsertIfAbsent(gomock.Any(), orderID, productID, gomock.Any()).Return(true, nil)
		productRepo.EXPECT().IncrementStock(gomock.Any(), productID, int64(5)).Return(nil)

		err := svc.Compensate(t.Context(), orderID, "payment failed")
		require.NoError(t, err)
	})

	t.Run("should compensate cancelled order", func(t *testing.T) {
		svc, orderRepo, productRepo, releaseRepo := setupStockCompensatorTest(t)

		orderID := uuid.New()
		productID := uuid.New()
		order := domain.Order{
			ID:     orderID,
			Status: domain.StatusCancelled,
			Items:  []domain.OrderItem{{ProductID: productID, Quantity: 3}},
		}

		orderRepo.EXPECT().GetOrderByID(gomock.Any(), orderID).Return(order, nil)
		releaseRepo.EXPECT().InsertIfAbsent(gomock.Any(), orderID, productID, gomock.Any()).Return(true, nil)
		productRepo.EXPECT().IncrementStock(gomock.Any(), productID, int64(3)).Return(nil)

		err := svc.Compensate(t.Context(), orderID, "cancelled by user")
		require.NoError(t, err)
	})

	t.Run("should compensate failed order with multiple items", func(t *testing.T) {
		svc, orderRepo, productRepo, releaseRepo := setupStockCompensatorTest(t)

		orderID := uuid.New()
		p1, p2, p3 := uuid.New(), uuid.New(), uuid.New()
		order := failedOrderWithItems(orderID,
			domain.OrderItem{ProductID: p1, Quantity: 1},
			domain.OrderItem{ProductID: p2, Quantity: 2},
			domain.OrderItem{ProductID: p3, Quantity: 3},
		)

		orderRepo.EXPECT().GetOrderByID(gomock.Any(), orderID).Return(order, nil)
		releaseRepo.EXPECT().InsertIfAbsent(gomock.Any(), orderID, p1, gomock.Any()).Return(true, nil)
		releaseRepo.EXPECT().InsertIfAbsent(gomock.Any(), orderID, p2, gomock.Any()).Return(true, nil)
		releaseRepo.EXPECT().InsertIfAbsent(gomock.Any(), orderID, p3, gomock.Any()).Return(true, nil)
		productRepo.EXPECT().IncrementStock(gomock.Any(), p1, int64(1)).Return(nil)
		productRepo.EXPECT().IncrementStock(gomock.Any(), p2, int64(2)).Return(nil)
		productRepo.EXPECT().IncrementStock(gomock.Any(), p3, int64(3)).Return(nil)

		err := svc.Compensate(t.Context(), orderID, "payment failed")
		require.NoError(t, err)
	})

	t.Run("should no-op for failed order with empty items", func(t *testing.T) {
		svc, orderRepo, productRepo, releaseRepo := setupStockCompensatorTest(t)

		orderID := uuid.New()
		order := failedOrderWithItems(orderID)

		orderRepo.EXPECT().GetOrderByID(gomock.Any(), orderID).Return(order, nil)
		releaseRepo.EXPECT().InsertIfAbsent(gomock.Any(), gomock.Any(), gomock.Any(), gomock.Any()).Times(0)
		productRepo.EXPECT().IncrementStock(gomock.Any(), gomock.Any(), gomock.Any()).Times(0)

		err := svc.Compensate(t.Context(), orderID, "reason")
		require.NoError(t, err)
	})

	t.Run("should no-op with log for paid order", func(t *testing.T) {
		svc, orderRepo, productRepo, releaseRepo := setupStockCompensatorTest(t)

		orderID := uuid.New()
		order := domain.Order{
			ID:     orderID,
			Status: domain.StatusPaid,
			Items:  []domain.OrderItem{{ProductID: uuid.New(), Quantity: 5}},
		}

		orderRepo.EXPECT().GetOrderByID(gomock.Any(), orderID).Return(order, nil)
		releaseRepo.EXPECT().InsertIfAbsent(gomock.Any(), gomock.Any(), gomock.Any(), gomock.Any()).Times(0)
		productRepo.EXPECT().IncrementStock(gomock.Any(), gomock.Any(), gomock.Any()).Times(0)

		err := svc.Compensate(t.Context(), orderID, "reason")
		require.NoError(t, err)
	})

	t.Run("should return ErrOrderAlreadyProcessing for processing order", func(t *testing.T) {
		svc, orderRepo, productRepo, releaseRepo := setupStockCompensatorTest(t)

		orderID := uuid.New()
		order := domain.Order{
			ID:     orderID,
			Status: domain.StatusProcessing,
			Items:  []domain.OrderItem{{ProductID: uuid.New(), Quantity: 5}},
		}

		orderRepo.EXPECT().GetOrderByID(gomock.Any(), orderID).Return(order, nil)
		releaseRepo.EXPECT().InsertIfAbsent(gomock.Any(), gomock.Any(), gomock.Any(), gomock.Any()).Times(0)
		productRepo.EXPECT().IncrementStock(gomock.Any(), gomock.Any(), gomock.Any()).Times(0)

		err := svc.Compensate(t.Context(), orderID, "reason")
		require.ErrorIs(t, err, domain.ErrOrderAlreadyProcessing)
	})

	t.Run("should return ErrOrderAlreadyProcessing for pending order", func(t *testing.T) {
		svc, orderRepo, productRepo, releaseRepo := setupStockCompensatorTest(t)

		orderID := uuid.New()
		order := domain.Order{
			ID:     orderID,
			Status: domain.StatusPending,
			Items:  []domain.OrderItem{{ProductID: uuid.New(), Quantity: 5}},
		}

		orderRepo.EXPECT().GetOrderByID(gomock.Any(), orderID).Return(order, nil)
		releaseRepo.EXPECT().InsertIfAbsent(gomock.Any(), gomock.Any(), gomock.Any(), gomock.Any()).Times(0)
		productRepo.EXPECT().IncrementStock(gomock.Any(), gomock.Any(), gomock.Any()).Times(0)

		err := svc.Compensate(t.Context(), orderID, "reason")
		require.ErrorIs(t, err, domain.ErrOrderAlreadyProcessing)
	})

	t.Run("should propagate GetOrderByID error", func(t *testing.T) {
		svc, orderRepo, _, _ := setupStockCompensatorTest(t)

		orderID := uuid.New()
		orderRepo.EXPECT().GetOrderByID(gomock.Any(), orderID).Return(domain.Order{}, domain.ErrOrderNotFound)

		err := svc.Compensate(t.Context(), orderID, "reason")
		require.ErrorIs(t, err, domain.ErrOrderNotFound)
	})

	t.Run("should propagate InsertIfAbsent error and skip increment", func(t *testing.T) {
		svc, orderRepo, productRepo, releaseRepo := setupStockCompensatorTest(t)

		orderID := uuid.New()
		productID := uuid.New()
		order := failedOrderWithItems(orderID, domain.OrderItem{ProductID: productID, Quantity: 5})

		orderRepo.EXPECT().GetOrderByID(gomock.Any(), orderID).Return(order, nil)
		releaseRepo.EXPECT().InsertIfAbsent(gomock.Any(), orderID, productID, gomock.Any()).
			Return(false, errors.New("postgres down"))
		productRepo.EXPECT().IncrementStock(gomock.Any(), gomock.Any(), gomock.Any()).Times(0)

		err := svc.Compensate(t.Context(), orderID, "reason")
		require.ErrorContains(t, err, "postgres down")
	})

	t.Run("should propagate transient IncrementStock error", func(t *testing.T) {
		svc, orderRepo, productRepo, releaseRepo := setupStockCompensatorTest(t)

		orderID := uuid.New()
		productID := uuid.New()
		order := failedOrderWithItems(orderID, domain.OrderItem{ProductID: productID, Quantity: 5})

		orderRepo.EXPECT().GetOrderByID(gomock.Any(), orderID).Return(order, nil)
		releaseRepo.EXPECT().InsertIfAbsent(gomock.Any(), orderID, productID, gomock.Any()).Return(true, nil)
		productRepo.EXPECT().IncrementStock(gomock.Any(), productID, int64(5)).Return(errors.New("mongo timeout"))

		err := svc.Compensate(t.Context(), orderID, "reason")
		require.ErrorContains(t, err, "mongo timeout")
	})

	t.Run("should not skip item on IncrementStock ErrProductNotFound and continue to next", func(t *testing.T) {
		svc, orderRepo, productRepo, releaseRepo := setupStockCompensatorTest(t)

		orderID := uuid.New()
		deletedProduct := uuid.New()
		existingProduct := uuid.New()
		order := failedOrderWithItems(orderID,
			domain.OrderItem{ProductID: deletedProduct, Quantity: 5},
			domain.OrderItem{ProductID: existingProduct, Quantity: 3},
		)

		orderRepo.EXPECT().GetOrderByID(gomock.Any(), orderID).Return(order, nil)
		releaseRepo.EXPECT().InsertIfAbsent(gomock.Any(), orderID, deletedProduct, gomock.Any()).Return(true, nil)
		productRepo.EXPECT().IncrementStock(gomock.Any(), deletedProduct, int64(5)).Return(domain.ErrProductNotFound)

		err := svc.Compensate(t.Context(), orderID, "reason")
		require.ErrorIs(t, err, domain.ErrProductNotFound)

	})

	t.Run("idempotent retry: all InsertIfAbsent false skips every increment", func(t *testing.T) {
		svc, orderRepo, productRepo, releaseRepo := setupStockCompensatorTest(t)

		orderID := uuid.New()
		p1, p2 := uuid.New(), uuid.New()
		order := failedOrderWithItems(orderID,
			domain.OrderItem{ProductID: p1, Quantity: 5},
			domain.OrderItem{ProductID: p2, Quantity: 3},
		)

		orderRepo.EXPECT().GetOrderByID(gomock.Any(), orderID).Return(order, nil)
		releaseRepo.EXPECT().InsertIfAbsent(gomock.Any(), orderID, p1, gomock.Any()).Return(false, nil)
		releaseRepo.EXPECT().InsertIfAbsent(gomock.Any(), orderID, p2, gomock.Any()).Return(false, nil)
		productRepo.EXPECT().IncrementStock(gomock.Any(), gomock.Any(), gomock.Any()).Times(0)

		err := svc.Compensate(t.Context(), orderID, "reason")
		require.NoError(t, err)
	})

	t.Run("partial retry: only items not yet released get incremented", func(t *testing.T) {
		svc, orderRepo, productRepo, releaseRepo := setupStockCompensatorTest(t)

		orderID := uuid.New()
		alreadyReleased := uuid.New()
		newProduct := uuid.New()
		order := failedOrderWithItems(orderID,
			domain.OrderItem{ProductID: alreadyReleased, Quantity: 5},
			domain.OrderItem{ProductID: newProduct, Quantity: 3},
		)

		orderRepo.EXPECT().GetOrderByID(gomock.Any(), orderID).Return(order, nil)
		releaseRepo.EXPECT().InsertIfAbsent(gomock.Any(), orderID, alreadyReleased, gomock.Any()).Return(false, nil)
		releaseRepo.EXPECT().InsertIfAbsent(gomock.Any(), orderID, newProduct, gomock.Any()).Return(true, nil)
		productRepo.EXPECT().IncrementStock(gomock.Any(), newProduct, int64(3)).Return(nil)

		err := svc.Compensate(t.Context(), orderID, "reason")
		require.NoError(t, err)
	})

	t.Run("uuid.Nil order ID propagates repo error", func(t *testing.T) {
		svc, orderRepo, _, _ := setupStockCompensatorTest(t)

		orderRepo.EXPECT().GetOrderByID(gomock.Any(), uuid.Nil()).
			Return(domain.Order{}, domain.ErrOrderNotFound)

		err := svc.Compensate(t.Context(), uuid.Nil(), "reason")
		require.ErrorIs(t, err, domain.ErrOrderNotFound)
	})

	t.Run("edge: item with quantity 0 fails compensation with ErrInvalidQuantity", func(t *testing.T) {
		svc, orderRepo, productRepo, releaseRepo := setupStockCompensatorTest(t)

		orderID := uuid.New()
		productID := uuid.New()
		order := failedOrderWithItems(orderID, domain.OrderItem{ProductID: productID, Quantity: 0})

		orderRepo.EXPECT().GetOrderByID(gomock.Any(), orderID).Return(order, nil)
		releaseRepo.EXPECT().InsertIfAbsent(gomock.Any(), orderID, productID, gomock.Any()).Return(true, nil)
		productRepo.EXPECT().IncrementStock(gomock.Any(), productID, int64(0)).Return(domain.ErrInvalidQuantity)

		err := svc.Compensate(t.Context(), orderID, "reason")
		require.ErrorIs(t, err, domain.ErrInvalidQuantity)
	})

	t.Run("edge: item with negative quantity fails compensation", func(t *testing.T) {
		svc, orderRepo, productRepo, releaseRepo := setupStockCompensatorTest(t)

		orderID := uuid.New()
		productID := uuid.New()
		order := failedOrderWithItems(orderID, domain.OrderItem{ProductID: productID, Quantity: -1})

		orderRepo.EXPECT().GetOrderByID(gomock.Any(), orderID).Return(order, nil)
		releaseRepo.EXPECT().InsertIfAbsent(gomock.Any(), orderID, productID, gomock.Any()).Return(true, nil)
		productRepo.EXPECT().IncrementStock(gomock.Any(), productID, int64(-1)).Return(domain.ErrInvalidQuantity)

		err := svc.Compensate(t.Context(), orderID, "reason")
		require.ErrorIs(t, err, domain.ErrInvalidQuantity)
	})

	t.Run("should pass the same timestamp to all InsertIfAbsent calls in one Compensate", func(t *testing.T) {
		svc, orderRepo, productRepo, releaseRepo := setupStockCompensatorTest(t)

		orderID := uuid.New()
		p1, p2 := uuid.New(), uuid.New()
		order := failedOrderWithItems(orderID,
			domain.OrderItem{ProductID: p1, Quantity: 1},
			domain.OrderItem{ProductID: p2, Quantity: 2},
		)

		var captured1, captured2 time.Time
		orderRepo.EXPECT().GetOrderByID(gomock.Any(), orderID).Return(order, nil)
		releaseRepo.EXPECT().InsertIfAbsent(gomock.Any(), orderID, p1, gomock.Any()).DoAndReturn(
			func(_ context.Context, _, _ uuid.UUID, ts time.Time) (bool, error) {
				captured1 = ts
				return true, nil
			},
		)
		releaseRepo.EXPECT().InsertIfAbsent(gomock.Any(), orderID, p2, gomock.Any()).DoAndReturn(
			func(_ context.Context, _, _ uuid.UUID, ts time.Time) (bool, error) {
				captured2 = ts
				return true, nil
			},
		)
		productRepo.EXPECT().IncrementStock(gomock.Any(), p1, int64(1)).Return(nil)
		productRepo.EXPECT().IncrementStock(gomock.Any(), p2, int64(2)).Return(nil)

		err := svc.Compensate(t.Context(), orderID, "reason")
		require.NoError(t, err)
		require.True(t, captured1.Equal(captured2), "single `now` is reused across items in one Compensate call")
	})

	t.Run("should propagate the context with span values", func(t *testing.T) {
		svc, orderRepo, productRepo, releaseRepo := setupStockCompensatorTest(t)

		orderID := uuid.New()
		productID := uuid.New()
		order := failedOrderWithItems(orderID, domain.OrderItem{ProductID: productID, Quantity: 5})

		type ctxKey string
		traceKey := ctxKey("trace")
		ctx := context.WithValue(context.Background(), traceKey, "compensator-trace")

		hasTrace := gomock.Cond(func(x any) bool {
			c, ok := x.(context.Context)
			return ok && c.Value(traceKey) == "compensator-trace"
		})

		orderRepo.EXPECT().GetOrderByID(hasTrace, orderID).Return(order, nil)
		releaseRepo.EXPECT().InsertIfAbsent(hasTrace, orderID, productID, gomock.Any()).Return(true, nil)
		productRepo.EXPECT().IncrementStock(hasTrace, productID, int64(5)).Return(nil)

		err := svc.Compensate(ctx, orderID, "reason")
		require.NoError(t, err)
	})
}

func TestStockCompensatorService_Compensate_Status_And_Retry(t *testing.T) {
	t.Run("unknown order status should not silently compensate", func(t *testing.T) {
		svc, orderRepo, productRepo, releaseRepo := setupStockCompensatorTest(t)

		orderID := uuid.New()
		productID := uuid.New()
		order := domain.Order{
			ID:     orderID,
			Status: domain.OrderStatus(99),
			Items:  []domain.OrderItem{{ProductID: productID, Quantity: 5}},
		}

		orderRepo.EXPECT().GetOrderByID(gomock.Any(), orderID).Return(order, nil)

		releaseRepo.EXPECT().InsertIfAbsent(gomock.Any(), gomock.Any(), gomock.Any(), gomock.Any()).Times(0)
		productRepo.EXPECT().IncrementStock(gomock.Any(), gomock.Any(), gomock.Any()).Times(0)

		err := svc.Compensate(t.Context(), orderID, "reason")
		require.Error(t, err,
			"unknown status (OrderStatus 99) falls through the switch and runs compensation. Should return an error instead.")
	})

	t.Run("retry after transient IncrementStock failure leaves stock unrestored", func(t *testing.T) {
		svc, orderRepo, productRepo, releaseRepo := setupStockCompensatorTest(t)

		orderID := uuid.New()
		productID := uuid.New()
		order := failedOrderWithItems(orderID, domain.OrderItem{ProductID: productID, Quantity: 5})

		orderRepo.EXPECT().GetOrderByID(gomock.Any(), orderID).Return(order, nil).Times(2)
		releaseRepo.EXPECT().InsertIfAbsent(gomock.Any(), orderID, productID, gomock.Any()).Return(true, nil)
		releaseRepo.EXPECT().InsertIfAbsent(gomock.Any(), orderID, productID, gomock.Any()).Return(false, nil)
		productRepo.EXPECT().IncrementStock(gomock.Any(), productID, int64(5)).Return(errors.New("mongo timeout"))

		err := svc.Compensate(t.Context(), orderID, "first attempt")
		require.ErrorContains(t, err, "mongo timeout")

		err = svc.Compensate(t.Context(), orderID, "retry after transient failure")
		require.NoError(t, err, "retry shouldnt skip IncrementStock because InsertIfAbsent returned false (release row exists from first attempt). Stock is permanently lost - the release marker was written but the increment never ran.")
	})
}

func TestStockCompensatorService_Compensate_Concurrency(t *testing.T) {
	t.Run("two concurrent Compensate calls: exactly one inserts + increments", func(t *testing.T) {
		svc, orderRepo, productRepo, releaseRepo := setupStockCompensatorTest(t)

		orderID := uuid.New()
		productID := uuid.New()
		order := failedOrderWithItems(orderID, domain.OrderItem{ProductID: productID, Quantity: 5})

		var mu sync.Mutex
		inserted := false
		var insertCalls, incrementCalls int

		orderRepo.EXPECT().GetOrderByID(gomock.Any(), orderID).Return(order, nil).Times(2)
		releaseRepo.EXPECT().InsertIfAbsent(gomock.Any(), orderID, productID, gomock.Any()).DoAndReturn(
			func(_ context.Context, _, _ uuid.UUID, _ time.Time) (bool, error) {
				mu.Lock()
				defer mu.Unlock()
				insertCalls++
				if inserted {
					return false, nil
				}
				inserted = true
				return true, nil
			},
		).Times(2)
		productRepo.EXPECT().IncrementStock(gomock.Any(), productID, int64(5)).DoAndReturn(
			func(_ context.Context, _ uuid.UUID, _ int64) error {
				mu.Lock()
				defer mu.Unlock()
				incrementCalls++
				return nil
			},
		).Times(1)

		var wg sync.WaitGroup
		errs := make([]error, 2)
		wg.Add(2)
		for i := 0; i < 2; i++ {
			go func(idx int) {
				defer wg.Done()
				errs[idx] = svc.Compensate(t.Context(), orderID, "concurrent")
			}(i)
		}
		wg.Wait()

		require.NoError(t, errs[0])
		require.NoError(t, errs[1])
		require.Equal(t, 2, insertCalls, "both goroutines must attempt insert")
		require.Equal(t, 1, incrementCalls, "only the insert winner must increment")
	})
}
