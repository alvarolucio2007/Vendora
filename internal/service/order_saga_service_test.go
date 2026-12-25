package service_test

import (
	"context"
	"errors"
	"testing"
	"time"
	"uuid"

	"github.com/alvarolucio2007/vendora/internal/domain"
	"github.com/alvarolucio2007/vendora/internal/mocks"
	"github.com/alvarolucio2007/vendora/internal/service"
	"github.com/stretchr/testify/require"
	"go.uber.org/mock/gomock"
)

func setupOrderSagaServiceTest(t *testing.T) (
	*service.OrderSagaService,
	*mocks.MockOrderRepository,
	*mocks.MockEventPublisher,
) {
	t.Helper()
	ctrl := gomock.NewController(t)
	orderRepo := mocks.NewMockOrderRepository(ctrl)
	publisher := mocks.NewMockEventPublisher(ctrl)
	svc := service.NewOrderSagaService(orderRepo, publisher)
	return svc, orderRepo, publisher
}

func TestOrderSagaService_PaymentSucceeded(t *testing.T) {
	orderID := uuid.New()

	t.Run("should propagate error from GetOrderByID", func(t *testing.T) {
		svc, orderRepo, publisher := setupOrderSagaServiceTest(t)

		orderRepo.EXPECT().GetOrderByID(gomock.Any(), orderID).Return(domain.Order{}, domain.ErrOrderNotFound)
		orderRepo.EXPECT().TransitionOrderStatus(gomock.Any(), gomock.Any(), gomock.Any(), gomock.Any(), gomock.Any()).Times(0)
		publisher.EXPECT().PublishOrderPaid(gomock.Any(), gomock.Any()).Times(0)

		err := svc.PaymentSucceeded(t.Context(), orderID)
		require.ErrorIs(t, err, domain.ErrOrderNotFound)
	})

	t.Run("should republish OrderPaid when order is already paid (idempotency)", func(t *testing.T) {
		svc, orderRepo, publisher := setupOrderSagaServiceTest(t)

		orderRepo.EXPECT().GetOrderByID(gomock.Any(), orderID).Return(domain.Order{
			ID: orderID, Status: domain.StatusPaid,
		}, nil)
		orderRepo.EXPECT().TransitionOrderStatus(gomock.Any(), gomock.Any(), gomock.Any(), gomock.Any(), gomock.Any()).Times(0)

		publisher.EXPECT().PublishOrderPaid(gomock.Any(), gomock.Any()).DoAndReturn(
			func(_ context.Context, evt domain.OrderPaid) error {
				require.Equal(t, orderID, evt.OrderID)
				return nil
			},
		)

		err := svc.PaymentSucceeded(t.Context(), orderID)
		require.NoError(t, err)
	})

	t.Run("should be no-op when order is failed (opposite terminal)", func(t *testing.T) {
		svc, orderRepo, publisher := setupOrderSagaServiceTest(t)

		orderRepo.EXPECT().GetOrderByID(gomock.Any(), orderID).Return(domain.Order{
			ID: orderID, Status: domain.StatusFailed,
		}, nil)
		orderRepo.EXPECT().TransitionOrderStatus(gomock.Any(), gomock.Any(), gomock.Any(), gomock.Any(), gomock.Any()).Times(0)
		publisher.EXPECT().PublishOrderPaid(gomock.Any(), gomock.Any()).Times(0)
		publisher.EXPECT().PublishOrderFailed(gomock.Any(), gomock.Any()).Times(0)

		err := svc.PaymentSucceeded(t.Context(), orderID)
		require.NoError(t, err)
		t.Log("edge: payment succeeded but order already Failed - silent no-op; no compensation triggered")
	})

	t.Run("should be no-op when order is cancelled", func(t *testing.T) {
		svc, orderRepo, publisher := setupOrderSagaServiceTest(t)

		orderRepo.EXPECT().GetOrderByID(gomock.Any(), orderID).Return(domain.Order{
			ID: orderID, Status: domain.StatusCancelled,
		}, nil)
		orderRepo.EXPECT().TransitionOrderStatus(gomock.Any(), gomock.Any(), gomock.Any(), gomock.Any(), gomock.Any()).Times(0)
		publisher.EXPECT().PublishOrderPaid(gomock.Any(), gomock.Any()).Times(0)

		err := svc.PaymentSucceeded(t.Context(), orderID)
		require.NoError(t, err)
	})

	t.Run("should transition processing to paid and publish", func(t *testing.T) {
		svc, orderRepo, publisher := setupOrderSagaServiceTest(t)

		orderRepo.EXPECT().GetOrderByID(gomock.Any(), orderID).Return(domain.Order{
			ID: orderID, Status: domain.StatusProcessing,
		}, nil)
		orderRepo.EXPECT().TransitionOrderStatus(
			gomock.Any(), orderID, domain.StatusProcessing, domain.StatusPaid, gomock.Any(),
		).Return(true, nil)
		publisher.EXPECT().PublishOrderPaid(gomock.Any(), gomock.Any()).DoAndReturn(
			func(_ context.Context, evt domain.OrderPaid) error {
				require.Equal(t, orderID, evt.OrderID)
				return nil
			},
		)

		err := svc.PaymentSucceeded(t.Context(), orderID)
		require.NoError(t, err)
	})

	t.Run("should propagate transition error", func(t *testing.T) {
		svc, orderRepo, publisher := setupOrderSagaServiceTest(t)

		orderRepo.EXPECT().GetOrderByID(gomock.Any(), orderID).Return(domain.Order{
			ID: orderID, Status: domain.StatusProcessing,
		}, nil)
		orderRepo.EXPECT().TransitionOrderStatus(
			gomock.Any(), orderID, domain.StatusProcessing, domain.StatusPaid, gomock.Any(),
		).Return(false, errors.New("db deadlock"))
		publisher.EXPECT().PublishOrderPaid(gomock.Any(), gomock.Any()).Times(0)

		err := svc.PaymentSucceeded(t.Context(), orderID)
		require.ErrorContains(t, err, "db deadlock")
	})

	t.Run("should propagate publish error after successful transition (dual-write gap)", func(t *testing.T) {
		svc, orderRepo, publisher := setupOrderSagaServiceTest(t)

		orderRepo.EXPECT().GetOrderByID(gomock.Any(), orderID).Return(domain.Order{
			ID: orderID, Status: domain.StatusProcessing,
		}, nil)
		orderRepo.EXPECT().TransitionOrderStatus(
			gomock.Any(), orderID, domain.StatusProcessing, domain.StatusPaid, gomock.Any(),
		).Return(true, nil)
		publisher.EXPECT().PublishOrderPaid(gomock.Any(), gomock.Any()).Return(errors.New("nats down"))

		err := svc.PaymentSucceeded(t.Context(), orderID)
		require.ErrorContains(t, err, "nats down")
		t.Log("edge: state moved to Paid but event not published - retry must re-invoke and hit the Paid idempotent branch")
	})

	t.Run("should reject pending order with ErrInvalidTransition", func(t *testing.T) {
		svc, orderRepo, publisher := setupOrderSagaServiceTest(t)

		orderRepo.EXPECT().GetOrderByID(gomock.Any(), orderID).Return(domain.Order{
			ID: orderID, Status: domain.StatusPending,
		}, nil)
		orderRepo.EXPECT().TransitionOrderStatus(gomock.Any(), gomock.Any(), gomock.Any(), gomock.Any(), gomock.Any()).Times(0)
		publisher.EXPECT().PublishOrderPaid(gomock.Any(), gomock.Any()).Times(0)

		err := svc.PaymentSucceeded(t.Context(), orderID)
		require.ErrorIs(t, err, domain.ErrInvalidTransition)
	})

	t.Run("should reject unknown status with ErrInvalidTransition", func(t *testing.T) {
		svc, orderRepo, publisher := setupOrderSagaServiceTest(t)

		orderRepo.EXPECT().GetOrderByID(gomock.Any(), orderID).Return(domain.Order{
			ID: orderID, Status: domain.OrderStatus(99),
		}, nil)
		orderRepo.EXPECT().TransitionOrderStatus(gomock.Any(), gomock.Any(), gomock.Any(), gomock.Any(), gomock.Any()).Times(0)
		publisher.EXPECT().PublishOrderPaid(gomock.Any(), gomock.Any()).Times(0)

		err := svc.PaymentSucceeded(t.Context(), orderID)
		require.ErrorIs(t, err, domain.ErrInvalidTransition)
	})

	t.Run("CAS conflict: re-read shows Paid -> republish", func(t *testing.T) {
		svc, orderRepo, publisher := setupOrderSagaServiceTest(t)

		gomock.InOrder(
			orderRepo.EXPECT().GetOrderByID(gomock.Any(), orderID).Return(domain.Order{
				ID: orderID, Status: domain.StatusProcessing,
			}, nil),
			orderRepo.EXPECT().TransitionOrderStatus(
				gomock.Any(), orderID, domain.StatusProcessing, domain.StatusPaid, gomock.Any(),
			).Return(false, nil),
			orderRepo.EXPECT().GetOrderByID(gomock.Any(), orderID).Return(domain.Order{
				ID: orderID, Status: domain.StatusPaid,
			}, nil),
			publisher.EXPECT().PublishOrderPaid(gomock.Any(), gomock.Any()).Return(nil),
		)

		err := svc.PaymentSucceeded(t.Context(), orderID)
		require.NoError(t, err)
	})

	t.Run("CAS conflict: re-read shows Failed -> silent no-op", func(t *testing.T) {
		svc, orderRepo, publisher := setupOrderSagaServiceTest(t)

		gomock.InOrder(
			orderRepo.EXPECT().GetOrderByID(gomock.Any(), orderID).Return(domain.Order{
				ID: orderID, Status: domain.StatusProcessing,
			}, nil),
			orderRepo.EXPECT().TransitionOrderStatus(
				gomock.Any(), orderID, domain.StatusProcessing, domain.StatusPaid, gomock.Any(),
			).Return(false, nil),
			orderRepo.EXPECT().GetOrderByID(gomock.Any(), orderID).Return(domain.Order{
				ID: orderID, Status: domain.StatusFailed,
			}, nil),
		)
		publisher.EXPECT().PublishOrderPaid(gomock.Any(), gomock.Any()).Times(0)

		err := svc.PaymentSucceeded(t.Context(), orderID)
		require.NoError(t, err)
		t.Log("edge: PaymentSucceeded raced and lost to PaymentFailed - silent no-op, no refund/compensation")
	})

	t.Run("CAS conflict: re-read shows Cancelled -> silent no-op", func(t *testing.T) {
		svc, orderRepo, publisher := setupOrderSagaServiceTest(t)

		gomock.InOrder(
			orderRepo.EXPECT().GetOrderByID(gomock.Any(), orderID).Return(domain.Order{
				ID: orderID, Status: domain.StatusProcessing,
			}, nil),
			orderRepo.EXPECT().TransitionOrderStatus(
				gomock.Any(), orderID, domain.StatusProcessing, domain.StatusPaid, gomock.Any(),
			).Return(false, nil),
			orderRepo.EXPECT().GetOrderByID(gomock.Any(), orderID).Return(domain.Order{
				ID: orderID, Status: domain.StatusCancelled,
			}, nil),
		)
		publisher.EXPECT().PublishOrderPaid(gomock.Any(), gomock.Any()).Times(0)

		err := svc.PaymentSucceeded(t.Context(), orderID)
		require.NoError(t, err)
	})

	t.Run("CAS conflict: re-read still Processing -> ErrOrderAlreadyProcessing", func(t *testing.T) {
		svc, orderRepo, publisher := setupOrderSagaServiceTest(t)

		gomock.InOrder(
			orderRepo.EXPECT().GetOrderByID(gomock.Any(), orderID).Return(domain.Order{
				ID: orderID, Status: domain.StatusProcessing,
			}, nil),
			orderRepo.EXPECT().TransitionOrderStatus(
				gomock.Any(), orderID, domain.StatusProcessing, domain.StatusPaid, gomock.Any(),
			).Return(false, nil),
			orderRepo.EXPECT().GetOrderByID(gomock.Any(), orderID).Return(domain.Order{
				ID: orderID, Status: domain.StatusProcessing,
			}, nil),
		)
		publisher.EXPECT().PublishOrderPaid(gomock.Any(), gomock.Any()).Times(0)

		err := svc.PaymentSucceeded(t.Context(), orderID)
		require.ErrorIs(t, err, domain.ErrOrderAlreadyProcessing)
	})

	t.Run("CAS conflict: re-read Pending -> ErrInvalidTransition", func(t *testing.T) {
		svc, orderRepo, publisher := setupOrderSagaServiceTest(t)

		gomock.InOrder(
			orderRepo.EXPECT().GetOrderByID(gomock.Any(), orderID).Return(domain.Order{
				ID: orderID, Status: domain.StatusProcessing,
			}, nil),
			orderRepo.EXPECT().TransitionOrderStatus(
				gomock.Any(), orderID, domain.StatusProcessing, domain.StatusPaid, gomock.Any(),
			).Return(false, nil),
			orderRepo.EXPECT().GetOrderByID(gomock.Any(), orderID).Return(domain.Order{
				ID: orderID, Status: domain.StatusPending,
			}, nil),
		)
		publisher.EXPECT().PublishOrderPaid(gomock.Any(), gomock.Any()).Times(0)

		err := svc.PaymentSucceeded(t.Context(), orderID)
		require.ErrorIs(t, err, domain.ErrInvalidTransition)
	})

	t.Run("CAS conflict: re-read GetOrderByID fails -> propagate", func(t *testing.T) {
		svc, orderRepo, publisher := setupOrderSagaServiceTest(t)

		gomock.InOrder(
			orderRepo.EXPECT().GetOrderByID(gomock.Any(), orderID).Return(domain.Order{
				ID: orderID, Status: domain.StatusProcessing,
			}, nil),
			orderRepo.EXPECT().TransitionOrderStatus(
				gomock.Any(), orderID, domain.StatusProcessing, domain.StatusPaid, gomock.Any(),
			).Return(false, nil),
			orderRepo.EXPECT().GetOrderByID(gomock.Any(), orderID).Return(domain.Order{}, errors.New("db down")),
		)
		publisher.EXPECT().PublishOrderPaid(gomock.Any(), gomock.Any()).Times(0)

		err := svc.PaymentSucceeded(t.Context(), orderID)
		require.ErrorContains(t, err, "db down")
	})

	t.Run("CAS conflict: re-read Paid, republish fails -> propagate", func(t *testing.T) {
		svc, orderRepo, publisher := setupOrderSagaServiceTest(t)

		gomock.InOrder(
			orderRepo.EXPECT().GetOrderByID(gomock.Any(), orderID).Return(domain.Order{
				ID: orderID, Status: domain.StatusProcessing,
			}, nil),
			orderRepo.EXPECT().TransitionOrderStatus(
				gomock.Any(), orderID, domain.StatusProcessing, domain.StatusPaid, gomock.Any(),
			).Return(false, nil),
			orderRepo.EXPECT().GetOrderByID(gomock.Any(), orderID).Return(domain.Order{
				ID: orderID, Status: domain.StatusPaid,
			}, nil),
		)
		publisher.EXPECT().PublishOrderPaid(gomock.Any(), gomock.Any()).Return(errors.New("nats down"))

		err := svc.PaymentSucceeded(t.Context(), orderID)
		require.ErrorContains(t, err, "nats down")
	})

	t.Run("uuid.Nil propagates error from first read", func(t *testing.T) {
		svc, orderRepo, publisher := setupOrderSagaServiceTest(t)

		orderRepo.EXPECT().GetOrderByID(gomock.Any(), uuid.Nil()).Return(domain.Order{}, domain.ErrOrderNotFound)
		publisher.EXPECT().PublishOrderPaid(gomock.Any(), gomock.Any()).Times(0)

		err := svc.PaymentSucceeded(t.Context(), uuid.Nil())
		require.ErrorIs(t, err, domain.ErrOrderNotFound)
	})

	t.Run("retry after publish failure: order is paid, republishes", func(t *testing.T) {
		svc, orderRepo, publisher := setupOrderSagaServiceTest(t)

		gomock.InOrder(
			orderRepo.EXPECT().GetOrderByID(gomock.Any(), orderID).Return(domain.Order{
				ID: orderID, Status: domain.StatusProcessing,
			}, nil),
			orderRepo.EXPECT().TransitionOrderStatus(
				gomock.Any(), orderID, domain.StatusProcessing, domain.StatusPaid, gomock.Any(),
			).Return(true, nil),
			publisher.EXPECT().PublishOrderPaid(gomock.Any(), gomock.Any()).Return(errors.New("nats down")),
			orderRepo.EXPECT().GetOrderByID(gomock.Any(), orderID).Return(domain.Order{
				ID: orderID, Status: domain.StatusPaid,
			}, nil),
			publisher.EXPECT().PublishOrderPaid(gomock.Any(), gomock.Any()).Return(nil),
		)

		err1 := svc.PaymentSucceeded(t.Context(), orderID)
		require.ErrorContains(t, err1, "nats down")

		err2 := svc.PaymentSucceeded(t.Context(), orderID)
		require.NoError(t, err2)
	})

	t.Run("should pass a recent UTC time to TransitionOrderStatus", func(t *testing.T) {
		svc, orderRepo, publisher := setupOrderSagaServiceTest(t)
		before := time.Now().UTC()

		orderRepo.EXPECT().GetOrderByID(gomock.Any(), orderID).Return(domain.Order{
			ID: orderID, Status: domain.StatusProcessing,
		}, nil)
		orderRepo.EXPECT().TransitionOrderStatus(
			gomock.Any(), orderID,
			domain.StatusProcessing, domain.StatusPaid,
			gomock.Any(),
		).DoAndReturn(func(_ context.Context, _ uuid.UUID, _, _ domain.OrderStatus, ts time.Time) (bool, error) {
			after := time.Now().UTC()
			require.False(t, ts.Before(before.Add(-time.Second)))
			require.False(t, ts.After(after.Add(time.Second)))
			require.Equal(t, time.UTC, ts.Location())
			return true, nil
		})
		publisher.EXPECT().PublishOrderPaid(gomock.Any(), gomock.Any()).Return(nil)

		err := svc.PaymentSucceeded(t.Context(), orderID)
		require.NoError(t, err)
	})

	t.Run("should propagate the context with span values", func(t *testing.T) {
		svc, orderRepo, publisher := setupOrderSagaServiceTest(t)
		type ctxKey string
		traceKey := ctxKey("trace")
		ctx := context.WithValue(context.Background(), traceKey, "saga-trace")

		hasTrace := gomock.Cond(func(x any) bool {
			c, ok := x.(context.Context)
			return ok && c.Value(traceKey) == "saga-trace"
		})

		orderRepo.EXPECT().GetOrderByID(hasTrace, orderID).Return(domain.Order{
			ID: orderID, Status: domain.StatusProcessing,
		}, nil)
		orderRepo.EXPECT().TransitionOrderStatus(
			hasTrace, orderID, domain.StatusProcessing, domain.StatusPaid, gomock.Any(),
		).Return(true, nil)
		publisher.EXPECT().PublishOrderPaid(hasTrace, gomock.Any()).Return(nil)

		err := svc.PaymentSucceeded(ctx, orderID)
		require.NoError(t, err)
	})
}

func TestOrderSagaService_PaymentFailed(t *testing.T) {
	orderID := uuid.New()
	reason := "card declined"

	t.Run("should propagate error from GetOrderByID", func(t *testing.T) {
		svc, orderRepo, publisher := setupOrderSagaServiceTest(t)

		orderRepo.EXPECT().GetOrderByID(gomock.Any(), orderID).Return(domain.Order{}, domain.ErrOrderNotFound)
		publisher.EXPECT().PublishOrderFailed(gomock.Any(), gomock.Any()).Times(0)

		err := svc.PaymentFailed(t.Context(), orderID, reason)
		require.ErrorIs(t, err, domain.ErrOrderNotFound)
	})

	t.Run("should republish OrderFailed with reason when order is already failed", func(t *testing.T) {
		svc, orderRepo, publisher := setupOrderSagaServiceTest(t)

		orderRepo.EXPECT().GetOrderByID(gomock.Any(), orderID).Return(domain.Order{
			ID: orderID, Status: domain.StatusFailed,
		}, nil)
		orderRepo.EXPECT().TransitionOrderStatus(gomock.Any(), gomock.Any(), gomock.Any(), gomock.Any(), gomock.Any()).Times(0)
		publisher.EXPECT().PublishOrderFailed(gomock.Any(), gomock.Any()).DoAndReturn(
			func(_ context.Context, evt domain.OrderFailed) error {
				require.Equal(t, orderID, evt.OrderID)
				require.Equal(t, reason, evt.Reason)
				return nil
			},
		)

		err := svc.PaymentFailed(t.Context(), orderID, reason)
		require.NoError(t, err)
	})

	t.Run("should be no-op when order is paid", func(t *testing.T) {
		svc, orderRepo, publisher := setupOrderSagaServiceTest(t)

		orderRepo.EXPECT().GetOrderByID(gomock.Any(), orderID).Return(domain.Order{
			ID: orderID, Status: domain.StatusPaid,
		}, nil)
		orderRepo.EXPECT().TransitionOrderStatus(gomock.Any(), gomock.Any(), gomock.Any(), gomock.Any(), gomock.Any()).Times(0)
		publisher.EXPECT().PublishOrderFailed(gomock.Any(), gomock.Any()).Times(0)
		publisher.EXPECT().PublishOrderPaid(gomock.Any(), gomock.Any()).Times(0)

		err := svc.PaymentFailed(t.Context(), orderID, reason)
		require.NoError(t, err)
		t.Log("edge: payment failed but order already Paid - silent no-op; customer may have been charged")
	})

	t.Run("should be no-op when order is cancelled", func(t *testing.T) {
		svc, orderRepo, publisher := setupOrderSagaServiceTest(t)

		orderRepo.EXPECT().GetOrderByID(gomock.Any(), orderID).Return(domain.Order{
			ID: orderID, Status: domain.StatusCancelled,
		}, nil)
		publisher.EXPECT().PublishOrderFailed(gomock.Any(), gomock.Any()).Times(0)

		err := svc.PaymentFailed(t.Context(), orderID, reason)
		require.NoError(t, err)
	})

	t.Run("should transition processing to failed and publish with reason", func(t *testing.T) {
		svc, orderRepo, publisher := setupOrderSagaServiceTest(t)

		orderRepo.EXPECT().GetOrderByID(gomock.Any(), orderID).Return(domain.Order{
			ID: orderID, Status: domain.StatusProcessing,
		}, nil)
		orderRepo.EXPECT().TransitionOrderStatus(
			gomock.Any(), orderID, domain.StatusProcessing, domain.StatusFailed, gomock.Any(),
		).Return(true, nil)
		publisher.EXPECT().PublishOrderFailed(gomock.Any(), gomock.Any()).DoAndReturn(
			func(_ context.Context, evt domain.OrderFailed) error {
				require.Equal(t, orderID, evt.OrderID)
				require.Equal(t, reason, evt.Reason)
				return nil
			},
		)

		err := svc.PaymentFailed(t.Context(), orderID, reason)
		require.NoError(t, err)
	})

	t.Run("should propagate empty reason through to publisher", func(t *testing.T) {
		svc, orderRepo, publisher := setupOrderSagaServiceTest(t)

		orderRepo.EXPECT().GetOrderByID(gomock.Any(), orderID).Return(domain.Order{
			ID: orderID, Status: domain.StatusProcessing,
		}, nil)
		orderRepo.EXPECT().TransitionOrderStatus(
			gomock.Any(), orderID, domain.StatusProcessing, domain.StatusFailed, gomock.Any(),
		).Return(true, nil)
		publisher.EXPECT().PublishOrderFailed(gomock.Any(), gomock.Any()).DoAndReturn(
			func(_ context.Context, evt domain.OrderFailed) error {
				require.Equal(t, "", evt.Reason)
				return nil
			},
		)

		err := svc.PaymentFailed(t.Context(), orderID, "")
		require.NoError(t, err)
	})

	t.Run("should propagate transition error", func(t *testing.T) {
		svc, orderRepo, publisher := setupOrderSagaServiceTest(t)

		orderRepo.EXPECT().GetOrderByID(gomock.Any(), orderID).Return(domain.Order{
			ID: orderID, Status: domain.StatusProcessing,
		}, nil)
		orderRepo.EXPECT().TransitionOrderStatus(
			gomock.Any(), orderID, domain.StatusProcessing, domain.StatusFailed, gomock.Any(),
		).Return(false, errors.New("db deadlock"))
		publisher.EXPECT().PublishOrderFailed(gomock.Any(), gomock.Any()).Times(0)

		err := svc.PaymentFailed(t.Context(), orderID, reason)
		require.ErrorContains(t, err, "db deadlock")
	})

	t.Run("should propagate publish error", func(t *testing.T) {
		svc, orderRepo, publisher := setupOrderSagaServiceTest(t)

		orderRepo.EXPECT().GetOrderByID(gomock.Any(), orderID).Return(domain.Order{
			ID: orderID, Status: domain.StatusProcessing,
		}, nil)
		orderRepo.EXPECT().TransitionOrderStatus(
			gomock.Any(), orderID, domain.StatusProcessing, domain.StatusFailed, gomock.Any(),
		).Return(true, nil)
		publisher.EXPECT().PublishOrderFailed(gomock.Any(), gomock.Any()).Return(errors.New("nats down"))

		err := svc.PaymentFailed(t.Context(), orderID, reason)
		require.ErrorContains(t, err, "nats down")
	})

	t.Run("should reject pending order with ErrInvalidTransition", func(t *testing.T) {
		svc, orderRepo, publisher := setupOrderSagaServiceTest(t)

		orderRepo.EXPECT().GetOrderByID(gomock.Any(), orderID).Return(domain.Order{
			ID: orderID, Status: domain.StatusPending,
		}, nil)
		publisher.EXPECT().PublishOrderFailed(gomock.Any(), gomock.Any()).Times(0)

		err := svc.PaymentFailed(t.Context(), orderID, reason)
		require.ErrorIs(t, err, domain.ErrInvalidTransition)
	})

	t.Run("should reject unknown status with ErrInvalidTransition", func(t *testing.T) {
		svc, orderRepo, publisher := setupOrderSagaServiceTest(t)

		orderRepo.EXPECT().GetOrderByID(gomock.Any(), orderID).Return(domain.Order{
			ID: orderID, Status: domain.OrderStatus(99),
		}, nil)
		publisher.EXPECT().PublishOrderFailed(gomock.Any(), gomock.Any()).Times(0)

		err := svc.PaymentFailed(t.Context(), orderID, reason)
		require.ErrorIs(t, err, domain.ErrInvalidTransition)
	})

	t.Run("CAS conflict: re-read Failed -> republish with reason", func(t *testing.T) {
		svc, orderRepo, publisher := setupOrderSagaServiceTest(t)

		gomock.InOrder(
			orderRepo.EXPECT().GetOrderByID(gomock.Any(), orderID).Return(domain.Order{
				ID: orderID, Status: domain.StatusProcessing,
			}, nil),
			orderRepo.EXPECT().TransitionOrderStatus(
				gomock.Any(), orderID, domain.StatusProcessing, domain.StatusFailed, gomock.Any(),
			).Return(false, nil),
			orderRepo.EXPECT().GetOrderByID(gomock.Any(), orderID).Return(domain.Order{
				ID: orderID, Status: domain.StatusFailed,
			}, nil),
			publisher.EXPECT().PublishOrderFailed(gomock.Any(), gomock.Any()).DoAndReturn(
				func(_ context.Context, evt domain.OrderFailed) error {
					require.Equal(t, reason, evt.Reason, "reason must be preserved through conflict path")
					return nil
				},
			),
		)

		err := svc.PaymentFailed(t.Context(), orderID, reason)
		require.NoError(t, err)
	})

	t.Run("CAS conflict: re-read Paid -> silent no-op", func(t *testing.T) {
		svc, orderRepo, publisher := setupOrderSagaServiceTest(t)

		gomock.InOrder(
			orderRepo.EXPECT().GetOrderByID(gomock.Any(), orderID).Return(domain.Order{
				ID: orderID, Status: domain.StatusProcessing,
			}, nil),
			orderRepo.EXPECT().TransitionOrderStatus(
				gomock.Any(), orderID, domain.StatusProcessing, domain.StatusFailed, gomock.Any(),
			).Return(false, nil),
			orderRepo.EXPECT().GetOrderByID(gomock.Any(), orderID).Return(domain.Order{
				ID: orderID, Status: domain.StatusPaid,
			}, nil),
		)
		publisher.EXPECT().PublishOrderFailed(gomock.Any(), gomock.Any()).Times(0)

		err := svc.PaymentFailed(t.Context(), orderID, reason)
		require.NoError(t, err)
		t.Log("edge: PaymentFailed raced and lost to PaymentSucceeded - silent no-op; need compensation to refund")
	})

	t.Run("CAS conflict: re-read still Processing -> ErrOrderAlreadyProcessing", func(t *testing.T) {
		svc, orderRepo, publisher := setupOrderSagaServiceTest(t)

		gomock.InOrder(
			orderRepo.EXPECT().GetOrderByID(gomock.Any(), orderID).Return(domain.Order{
				ID: orderID, Status: domain.StatusProcessing,
			}, nil),
			orderRepo.EXPECT().TransitionOrderStatus(
				gomock.Any(), orderID, domain.StatusProcessing, domain.StatusFailed, gomock.Any(),
			).Return(false, nil),
			orderRepo.EXPECT().GetOrderByID(gomock.Any(), orderID).Return(domain.Order{
				ID: orderID, Status: domain.StatusProcessing,
			}, nil),
		)
		publisher.EXPECT().PublishOrderFailed(gomock.Any(), gomock.Any()).Times(0)

		err := svc.PaymentFailed(t.Context(), orderID, reason)
		require.ErrorIs(t, err, domain.ErrOrderAlreadyProcessing)
	})

	t.Run("CAS conflict: re-read GetOrderByID fails -> propagate", func(t *testing.T) {
		svc, orderRepo, publisher := setupOrderSagaServiceTest(t)

		gomock.InOrder(
			orderRepo.EXPECT().GetOrderByID(gomock.Any(), orderID).Return(domain.Order{
				ID: orderID, Status: domain.StatusProcessing,
			}, nil),
			orderRepo.EXPECT().TransitionOrderStatus(
				gomock.Any(), orderID, domain.StatusProcessing, domain.StatusFailed, gomock.Any(),
			).Return(false, nil),
			orderRepo.EXPECT().GetOrderByID(gomock.Any(), orderID).Return(domain.Order{}, errors.New("db down")),
		)
		publisher.EXPECT().PublishOrderFailed(gomock.Any(), gomock.Any()).Times(0)

		err := svc.PaymentFailed(t.Context(), orderID, reason)
		require.ErrorContains(t, err, "db down")
	})

	t.Run("retry after publish failure: order is failed, republishes", func(t *testing.T) {
		svc, orderRepo, publisher := setupOrderSagaServiceTest(t)

		gomock.InOrder(
			orderRepo.EXPECT().GetOrderByID(gomock.Any(), orderID).Return(domain.Order{
				ID: orderID, Status: domain.StatusProcessing,
			}, nil),
			orderRepo.EXPECT().TransitionOrderStatus(
				gomock.Any(), orderID, domain.StatusProcessing, domain.StatusFailed, gomock.Any(),
			).Return(true, nil),
			publisher.EXPECT().PublishOrderFailed(gomock.Any(), gomock.Any()).Return(errors.New("nats down")),
			orderRepo.EXPECT().GetOrderByID(gomock.Any(), orderID).Return(domain.Order{
				ID: orderID, Status: domain.StatusFailed,
			}, nil),
			publisher.EXPECT().PublishOrderFailed(gomock.Any(), gomock.Any()).Return(nil),
		)

		err1 := svc.PaymentFailed(t.Context(), orderID, reason)
		require.ErrorContains(t, err1, "nats down")

		err2 := svc.PaymentFailed(t.Context(), orderID, reason)
		require.NoError(t, err2)
	})

	t.Run("repeated republish preserves first reason at NATS level (dedup by order_id)", func(t *testing.T) {
		svc, orderRepo, publisher := setupOrderSagaServiceTest(t)

		orderRepo.EXPECT().GetOrderByID(gomock.Any(), orderID).Return(domain.Order{
			ID: orderID, Status: domain.StatusFailed,
		}, nil).Times(2)

		publisher.EXPECT().PublishOrderFailed(gomock.Any(), gomock.Any()).DoAndReturn(
			func(_ context.Context, evt domain.OrderFailed) error {
				require.Equal(t, "first reason", evt.Reason)
				return nil
			},
		)
		publisher.EXPECT().PublishOrderFailed(gomock.Any(), gomock.Any()).DoAndReturn(
			func(_ context.Context, evt domain.OrderFailed) error {
				require.Equal(t, "different reason", evt.Reason)
				return nil
			},
		)

		require.NoError(t, svc.PaymentFailed(t.Context(), orderID, "first reason"))
		require.NoError(t, svc.PaymentFailed(t.Context(), orderID, "different reason"))
		t.Log("NOTE: service publishes both with distinct reasons; NATS dedups by MsgID (order-failed-<id>) so only the first reaches consumers")
	})

	t.Run("uuid.Nil propagates error from first read", func(t *testing.T) {
		svc, orderRepo, publisher := setupOrderSagaServiceTest(t)

		orderRepo.EXPECT().GetOrderByID(gomock.Any(), uuid.Nil()).Return(domain.Order{}, domain.ErrOrderNotFound)
		publisher.EXPECT().PublishOrderFailed(gomock.Any(), gomock.Any()).Times(0)

		err := svc.PaymentFailed(t.Context(), uuid.Nil(), reason)
		require.ErrorIs(t, err, domain.ErrOrderNotFound)
	})

	t.Run("should pass a recent UTC time to TransitionOrderStatus", func(t *testing.T) {
		svc, orderRepo, publisher := setupOrderSagaServiceTest(t)
		before := time.Now().UTC()

		orderRepo.EXPECT().GetOrderByID(gomock.Any(), orderID).Return(domain.Order{
			ID: orderID, Status: domain.StatusProcessing,
		}, nil)
		orderRepo.EXPECT().TransitionOrderStatus(
			gomock.Any(), orderID,
			domain.StatusProcessing, domain.StatusFailed,
			gomock.Any(),
		).DoAndReturn(func(_ context.Context, _ uuid.UUID, _, _ domain.OrderStatus, ts time.Time) (bool, error) {
			after := time.Now().UTC()
			require.False(t, ts.Before(before.Add(-time.Second)))
			require.False(t, ts.After(after.Add(time.Second)))
			require.Equal(t, time.UTC, ts.Location())
			return true, nil
		})
		publisher.EXPECT().PublishOrderFailed(gomock.Any(), gomock.Any()).Return(nil)

		err := svc.PaymentFailed(t.Context(), orderID, reason)
		require.NoError(t, err)
	})

	t.Run("should propagate the context with span values", func(t *testing.T) {
		svc, orderRepo, publisher := setupOrderSagaServiceTest(t)
		type ctxKey string
		traceKey := ctxKey("trace")
		ctx := context.WithValue(context.Background(), traceKey, "saga-fail-trace")

		hasTrace := gomock.Cond(func(x any) bool {
			c, ok := x.(context.Context)
			return ok && c.Value(traceKey) == "saga-fail-trace"
		})

		orderRepo.EXPECT().GetOrderByID(hasTrace, orderID).Return(domain.Order{
			ID: orderID, Status: domain.StatusProcessing,
		}, nil)
		orderRepo.EXPECT().TransitionOrderStatus(
			hasTrace, orderID, domain.StatusProcessing, domain.StatusFailed, gomock.Any(),
		).Return(true, nil)
		publisher.EXPECT().PublishOrderFailed(hasTrace, gomock.Any()).Return(nil)

		err := svc.PaymentFailed(ctx, orderID, reason)
		require.NoError(t, err)
	})
}
