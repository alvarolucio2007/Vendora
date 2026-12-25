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

func setupPaymentServiceTest(t *testing.T) (
	*service.PaymentService,
	*mocks.MockOrderRepository,
	*mocks.MockPaymentRepository,
	*mocks.MockPaymentGateway,
	*mocks.MockEventPublisher,
) {
	t.Helper()
	ctrl := gomock.NewController(t)
	orderRepo := mocks.NewMockOrderRepository(ctrl)
	paymentRepo := mocks.NewMockPaymentRepository(ctrl)
	gateway := mocks.NewMockPaymentGateway(ctrl)
	publisher := mocks.NewMockEventPublisher(ctrl)
	svc := service.NewPaymentService(orderRepo, paymentRepo, gateway, publisher)
	return svc, orderRepo, paymentRepo, gateway, publisher
}

func TestPaymentService_Process(t *testing.T) {
	orderID := uuid.New()
	totalCents := int64(5000)

	t.Run("should propagate error from GetOrderByID", func(t *testing.T) {
		svc, orderRepo, paymentRepo, gateway, publisher := setupPaymentServiceTest(t)

		orderRepo.EXPECT().GetOrderByID(gomock.Any(), orderID).Return(domain.Order{}, domain.ErrOrderNotFound)
		paymentRepo.EXPECT().UpsertPending(gomock.Any(), gomock.Any()).Times(0)
		gateway.EXPECT().Charge(gomock.Any(), gomock.Any(), gomock.Any(), gomock.Any()).Times(0)
		publisher.EXPECT().PublishPaymentSucceeded(gomock.Any(), gomock.Any()).Times(0)
		publisher.EXPECT().PublishPaymentFailed(gomock.Any(), gomock.Any()).Times(0)

		err := svc.Process(t.Context(), orderID)
		require.ErrorIs(t, err, domain.ErrOrderNotFound)
	})

	t.Run("should be no-op when order is already paid", func(t *testing.T) {
		svc, orderRepo, paymentRepo, gateway, publisher := setupPaymentServiceTest(t)

		orderRepo.EXPECT().GetOrderByID(gomock.Any(), orderID).Return(domain.Order{
			ID: orderID, Status: domain.StatusPaid, TotalCents: totalCents,
		}, nil)
		paymentRepo.EXPECT().UpsertPending(gomock.Any(), gomock.Any()).Times(0)
		gateway.EXPECT().Charge(gomock.Any(), gomock.Any(), gomock.Any(), gomock.Any()).Times(0)
		publisher.EXPECT().PublishPaymentSucceeded(gomock.Any(), gomock.Any()).Times(0)
		publisher.EXPECT().PublishPaymentFailed(gomock.Any(), gomock.Any()).Times(0)

		err := svc.Process(t.Context(), orderID)
		require.NoError(t, err)
	})

	t.Run("should be no-op when order is already failed", func(t *testing.T) {
		svc, orderRepo, paymentRepo, gateway, publisher := setupPaymentServiceTest(t)

		orderRepo.EXPECT().GetOrderByID(gomock.Any(), orderID).Return(domain.Order{
			ID: orderID, Status: domain.StatusFailed, TotalCents: totalCents,
		}, nil)
		paymentRepo.EXPECT().UpsertPending(gomock.Any(), gomock.Any()).Times(0)
		gateway.EXPECT().Charge(gomock.Any(), gomock.Any(), gomock.Any(), gomock.Any()).Times(0)
		publisher.EXPECT().PublishPaymentSucceeded(gomock.Any(), gomock.Any()).Times(0)
		publisher.EXPECT().PublishPaymentFailed(gomock.Any(), gomock.Any()).Times(0)

		err := svc.Process(t.Context(), orderID)
		require.NoError(t, err)
	})

	t.Run("should be no-op when order is already cancelled", func(t *testing.T) {
		svc, orderRepo, paymentRepo, gateway, publisher := setupPaymentServiceTest(t)

		orderRepo.EXPECT().GetOrderByID(gomock.Any(), orderID).Return(domain.Order{
			ID: orderID, Status: domain.StatusCancelled, TotalCents: totalCents,
		}, nil)
		paymentRepo.EXPECT().UpsertPending(gomock.Any(), gomock.Any()).Times(0)
		gateway.EXPECT().Charge(gomock.Any(), gomock.Any(), gomock.Any(), gomock.Any()).Times(0)
		publisher.EXPECT().PublishPaymentSucceeded(gomock.Any(), gomock.Any()).Times(0)
		publisher.EXPECT().PublishPaymentFailed(gomock.Any(), gomock.Any()).Times(0)

		err := svc.Process(t.Context(), orderID)
		require.NoError(t, err)
	})

	t.Run("should fail on unknown order status", func(t *testing.T) {
		svc, orderRepo, paymentRepo, gateway, publisher := setupPaymentServiceTest(t)

		orderRepo.EXPECT().GetOrderByID(gomock.Any(), orderID).Return(domain.Order{
			ID: orderID, Status: domain.OrderStatus(99), TotalCents: totalCents,
		}, nil)
		paymentRepo.EXPECT().UpsertPending(gomock.Any(), gomock.Any()).Times(0)
		gateway.EXPECT().Charge(gomock.Any(), gomock.Any(), gomock.Any(), gomock.Any()).Times(0)
		publisher.EXPECT().PublishPaymentSucceeded(gomock.Any(), gomock.Any()).Times(0)
		publisher.EXPECT().PublishPaymentFailed(gomock.Any(), gomock.Any()).Times(0)

		err := svc.Process(t.Context(), orderID)
		require.ErrorContains(t, err, "unexpected order status")
	})

	t.Run("should transition pending to processing and complete happy path", func(t *testing.T) {
		svc, orderRepo, paymentRepo, gateway, publisher := setupPaymentServiceTest(t)

		orderRepo.EXPECT().GetOrderByID(gomock.Any(), orderID).Return(domain.Order{
			ID: orderID, Status: domain.StatusPending, TotalCents: totalCents,
		}, nil)

		orderRepo.EXPECT().TransitionOrderStatus(
			gomock.Any(), orderID, domain.StatusPending, domain.StatusProcessing, gomock.Any(),
		).Return(true, nil)

		paymentRepo.EXPECT().UpsertPending(gomock.Any(), gomock.Any()).DoAndReturn(
			func(_ context.Context, a domain.PaymentAttempt) (domain.PaymentAttempt, error) {
				require.Equal(t, orderID, a.OrderID)
				require.Equal(t, totalCents, a.AmountCents)
				return a, nil
			},
		)

		gateway.EXPECT().Charge(gomock.Any(), orderID, totalCents, gomock.Any()).Return("ch_happy", nil)
		paymentRepo.EXPECT().MarkSucceeded(gomock.Any(), gomock.Any(), "ch_happy", gomock.Any()).Return(true, nil)

		publisher.EXPECT().PublishPaymentSucceeded(gomock.Any(), gomock.Any()).DoAndReturn(
			func(_ context.Context, evt domain.PaymentSucceeded) error {
				require.Equal(t, orderID, evt.OrderID)
				require.Equal(t, "ch_happy", evt.ChargeID)
				return nil
			},
		)

		err := svc.Process(t.Context(), orderID)
		require.NoError(t, err)
	})

	t.Run("should return ErrOrderAlreadyProcessing when pending transition loses CAS", func(t *testing.T) {
		svc, orderRepo, paymentRepo, gateway, publisher := setupPaymentServiceTest(t)

		orderRepo.EXPECT().GetOrderByID(gomock.Any(), orderID).Return(domain.Order{
			ID: orderID, Status: domain.StatusPending, TotalCents: totalCents,
		}, nil)

		orderRepo.EXPECT().TransitionOrderStatus(
			gomock.Any(), orderID, domain.StatusPending, domain.StatusProcessing, gomock.Any(),
		).Return(false, nil)

		paymentRepo.EXPECT().UpsertPending(gomock.Any(), gomock.Any()).Times(0)
		gateway.EXPECT().Charge(gomock.Any(), gomock.Any(), gomock.Any(), gomock.Any()).Times(0)
		publisher.EXPECT().PublishPaymentSucceeded(gomock.Any(), gomock.Any()).Times(0)
		publisher.EXPECT().PublishPaymentFailed(gomock.Any(), gomock.Any()).Times(0)

		err := svc.Process(t.Context(), orderID)
		require.ErrorIs(t, err, domain.ErrOrderAlreadyProcessing)
	})

	t.Run("should propagate error from TransitionOrderStatus", func(t *testing.T) {
		svc, orderRepo, paymentRepo, gateway, publisher := setupPaymentServiceTest(t)

		orderRepo.EXPECT().GetOrderByID(gomock.Any(), orderID).Return(domain.Order{
			ID: orderID, Status: domain.StatusPending, TotalCents: totalCents,
		}, nil)

		orderRepo.EXPECT().TransitionOrderStatus(
			gomock.Any(), orderID, domain.StatusPending, domain.StatusProcessing, gomock.Any(),
		).Return(false, errors.New("db connection lost"))

		paymentRepo.EXPECT().UpsertPending(gomock.Any(), gomock.Any()).Times(0)
		gateway.EXPECT().Charge(gomock.Any(), gomock.Any(), gomock.Any(), gomock.Any()).Times(0)
		publisher.EXPECT().PublishPaymentFailed(gomock.Any(), gomock.Any()).Times(0)

		err := svc.Process(t.Context(), orderID)
		require.ErrorContains(t, err, "db connection lost")
	})

	t.Run("should skip transition when order is already processing (retry)", func(t *testing.T) {
		svc, orderRepo, paymentRepo, gateway, publisher := setupPaymentServiceTest(t)

		orderRepo.EXPECT().GetOrderByID(gomock.Any(), orderID).Return(domain.Order{
			ID: orderID, Status: domain.StatusProcessing, TotalCents: totalCents,
		}, nil)
		orderRepo.EXPECT().TransitionOrderStatus(gomock.Any(), gomock.Any(), gomock.Any(), gomock.Any(), gomock.Any()).Times(0)

		paymentRepo.EXPECT().UpsertPending(gomock.Any(), gomock.Any()).DoAndReturn(
			func(_ context.Context, a domain.PaymentAttempt) (domain.PaymentAttempt, error) {
				return a, nil
			},
		)

		gateway.EXPECT().Charge(gomock.Any(), orderID, totalCents, gomock.Any()).Return("ch_retry", nil)
		paymentRepo.EXPECT().MarkSucceeded(gomock.Any(), gomock.Any(), "ch_retry", gomock.Any()).Return(true, nil)
		publisher.EXPECT().PublishPaymentSucceeded(gomock.Any(), gomock.Any()).Return(nil)

		err := svc.Process(t.Context(), orderID)
		require.NoError(t, err)
	})

	t.Run("should republish succeeded when existing attempt is Succeeded and skip gateway", func(t *testing.T) {
		svc, orderRepo, paymentRepo, gateway, publisher := setupPaymentServiceTest(t)

		orderRepo.EXPECT().GetOrderByID(gomock.Any(), orderID).Return(domain.Order{
			ID: orderID, Status: domain.StatusProcessing, TotalCents: totalCents,
		}, nil)

		paymentRepo.EXPECT().UpsertPending(gomock.Any(), gomock.Any()).DoAndReturn(
			func(_ context.Context, a domain.PaymentAttempt) (domain.PaymentAttempt, error) {
				a.Status = domain.PaymentAttemptSucceeded
				a.GatewayChargeID = "ch_existing"
				return a, nil
			},
		)

		gateway.EXPECT().Charge(gomock.Any(), gomock.Any(), gomock.Any(), gomock.Any()).Times(0)
		paymentRepo.EXPECT().MarkSucceeded(gomock.Any(), gomock.Any(), gomock.Any(), gomock.Any()).Times(0)
		paymentRepo.EXPECT().MarkFailed(gomock.Any(), gomock.Any(), gomock.Any(), gomock.Any()).Times(0)

		publisher.EXPECT().PublishPaymentSucceeded(gomock.Any(), gomock.Any()).DoAndReturn(
			func(_ context.Context, evt domain.PaymentSucceeded) error {
				require.Equal(t, orderID, evt.OrderID)
				require.Equal(t, "ch_existing", evt.ChargeID)
				return nil
			},
		)

		err := svc.Process(t.Context(), orderID)
		require.NoError(t, err)
	})

	t.Run("should republish failed when existing attempt is Failed and skip gateway", func(t *testing.T) {
		svc, orderRepo, paymentRepo, gateway, publisher := setupPaymentServiceTest(t)

		orderRepo.EXPECT().GetOrderByID(gomock.Any(), orderID).Return(domain.Order{
			ID: orderID, Status: domain.StatusProcessing, TotalCents: totalCents,
		}, nil)

		paymentRepo.EXPECT().UpsertPending(gomock.Any(), gomock.Any()).DoAndReturn(
			func(_ context.Context, a domain.PaymentAttempt) (domain.PaymentAttempt, error) {
				a.Status = domain.PaymentAttemptFailed
				a.FailureReason = "prior failure"
				return a, nil
			},
		)

		gateway.EXPECT().Charge(gomock.Any(), gomock.Any(), gomock.Any(), gomock.Any()).Times(0)
		paymentRepo.EXPECT().MarkSucceeded(gomock.Any(), gomock.Any(), gomock.Any(), gomock.Any()).Times(0)
		paymentRepo.EXPECT().MarkFailed(gomock.Any(), gomock.Any(), gomock.Any(), gomock.Any()).Times(0)

		publisher.EXPECT().PublishPaymentFailed(gomock.Any(), gomock.Any()).DoAndReturn(
			func(_ context.Context, evt domain.PaymentFailed) error {
				require.Equal(t, orderID, evt.OrderID)
				require.Equal(t, "prior failure", evt.Reason)
				return nil
			},
		)

		err := svc.Process(t.Context(), orderID)
		require.NoError(t, err)
	})

	t.Run("should propagate UpsertPending error", func(t *testing.T) {
		svc, orderRepo, paymentRepo, gateway, publisher := setupPaymentServiceTest(t)

		orderRepo.EXPECT().GetOrderByID(gomock.Any(), orderID).Return(domain.Order{
			ID: orderID, Status: domain.StatusProcessing, TotalCents: totalCents,
		}, nil)

		paymentRepo.EXPECT().UpsertPending(gomock.Any(), gomock.Any()).Return(domain.PaymentAttempt{}, errors.New("db error"))
		gateway.EXPECT().Charge(gomock.Any(), gomock.Any(), gomock.Any(), gomock.Any()).Times(0)
		publisher.EXPECT().PublishPaymentFailed(gomock.Any(), gomock.Any()).Times(0)

		err := svc.Process(t.Context(), orderID)
		require.ErrorContains(t, err, "db error")
	})

	t.Run("should mark failed and publish when gateway returns error", func(t *testing.T) {
		svc, orderRepo, paymentRepo, gateway, publisher := setupPaymentServiceTest(t)

		orderRepo.EXPECT().GetOrderByID(gomock.Any(), orderID).Return(domain.Order{
			ID: orderID, Status: domain.StatusProcessing, TotalCents: totalCents,
		}, nil)

		paymentRepo.EXPECT().UpsertPending(gomock.Any(), gomock.Any()).DoAndReturn(
			func(_ context.Context, a domain.PaymentAttempt) (domain.PaymentAttempt, error) {
				return a, nil
			},
		)

		gateway.EXPECT().Charge(gomock.Any(), orderID, totalCents, gomock.Any()).Return("", errors.New("card declined"))
		paymentRepo.EXPECT().MarkFailed(gomock.Any(), gomock.Any(), "card declined", gomock.Any()).Return(true, nil)
		paymentRepo.EXPECT().MarkSucceeded(gomock.Any(), gomock.Any(), gomock.Any(), gomock.Any()).Times(0)

		publisher.EXPECT().PublishPaymentFailed(gomock.Any(), gomock.Any()).DoAndReturn(
			func(_ context.Context, evt domain.PaymentFailed) error {
				require.Equal(t, orderID, evt.OrderID)
				require.Equal(t, "card declined", evt.Reason)
				return nil
			},
		)

		err := svc.Process(t.Context(), orderID)
		require.NoError(t, err)
	})

	t.Run("gateway error should not be lost when MarkFailed also fails", func(t *testing.T) {
		svc, orderRepo, paymentRepo, gateway, publisher := setupPaymentServiceTest(t)

		orderRepo.EXPECT().GetOrderByID(gomock.Any(), orderID).Return(domain.Order{
			ID: orderID, Status: domain.StatusProcessing, TotalCents: totalCents,
		}, nil)

		paymentRepo.EXPECT().UpsertPending(gomock.Any(), gomock.Any()).DoAndReturn(
			func(_ context.Context, a domain.PaymentAttempt) (domain.PaymentAttempt, error) {
				return a, nil
			},
		)

		gateway.EXPECT().Charge(gomock.Any(), orderID, totalCents, gomock.Any()).Return("", errors.New("card declined"))
		paymentRepo.EXPECT().MarkFailed(gomock.Any(), gomock.Any(), "card declined", gomock.Any()).Return(false, errors.New("db down"))
		paymentRepo.EXPECT().MarkSucceeded(gomock.Any(), gomock.Any(), gomock.Any(), gomock.Any()).Times(0)
		publisher.EXPECT().PublishPaymentSucceeded(gomock.Any(), gomock.Any()).Times(0)
		publisher.EXPECT().PublishPaymentFailed(gomock.Any(), gomock.Any()).Times(0)

		err := svc.Process(t.Context(), orderID)
		require.Error(t, err)
		require.ErrorContains(t, err, "card declined",
			"original gateway error must not be lost when MarkFailed also fails")
	})

	t.Run("should propagate MarkSucceeded error and not publish", func(t *testing.T) {
		svc, orderRepo, paymentRepo, gateway, publisher := setupPaymentServiceTest(t)

		orderRepo.EXPECT().GetOrderByID(gomock.Any(), orderID).Return(domain.Order{
			ID: orderID, Status: domain.StatusProcessing, TotalCents: totalCents,
		}, nil)

		paymentRepo.EXPECT().UpsertPending(gomock.Any(), gomock.Any()).DoAndReturn(
			func(_ context.Context, a domain.PaymentAttempt) (domain.PaymentAttempt, error) {
				return a, nil
			},
		)

		gateway.EXPECT().Charge(gomock.Any(), orderID, totalCents, gomock.Any()).Return("ch_ok", nil)
		paymentRepo.EXPECT().MarkSucceeded(gomock.Any(), gomock.Any(), "ch_ok", gomock.Any()).Return(false, errors.New("db write error"))
		paymentRepo.EXPECT().MarkFailed(gomock.Any(), gomock.Any(), gomock.Any(), gomock.Any()).Times(0)
		publisher.EXPECT().PublishPaymentSucceeded(gomock.Any(), gomock.Any()).Times(0)
		publisher.EXPECT().PublishPaymentFailed(gomock.Any(), gomock.Any()).Times(0)

		err := svc.Process(t.Context(), orderID)
		require.ErrorContains(t, err, "db write error")
	})

	t.Run("should propagate PublishPaymentSucceeded error after MarkSucceeded", func(t *testing.T) {
		svc, orderRepo, paymentRepo, gateway, publisher := setupPaymentServiceTest(t)

		orderRepo.EXPECT().GetOrderByID(gomock.Any(), orderID).Return(domain.Order{
			ID: orderID, Status: domain.StatusProcessing, TotalCents: totalCents,
		}, nil)

		paymentRepo.EXPECT().UpsertPending(gomock.Any(), gomock.Any()).DoAndReturn(
			func(_ context.Context, a domain.PaymentAttempt) (domain.PaymentAttempt, error) {
				return a, nil
			},
		)

		gateway.EXPECT().Charge(gomock.Any(), orderID, totalCents, gomock.Any()).Return("ch_ok", nil)
		paymentRepo.EXPECT().MarkSucceeded(gomock.Any(), gomock.Any(), "ch_ok", gomock.Any()).Return(true, nil)
		publisher.EXPECT().PublishPaymentSucceeded(gomock.Any(), gomock.Any()).Return(errors.New("nats down"))

		err := svc.Process(t.Context(), orderID)
		require.ErrorContains(t, err, "nats down")
	})

	t.Run("should propagate PublishPaymentFailed error after MarkFailed", func(t *testing.T) {
		svc, orderRepo, paymentRepo, gateway, publisher := setupPaymentServiceTest(t)

		orderRepo.EXPECT().GetOrderByID(gomock.Any(), orderID).Return(domain.Order{
			ID: orderID, Status: domain.StatusProcessing, TotalCents: totalCents,
		}, nil)

		paymentRepo.EXPECT().UpsertPending(gomock.Any(), gomock.Any()).DoAndReturn(
			func(_ context.Context, a domain.PaymentAttempt) (domain.PaymentAttempt, error) {
				return a, nil
			},
		)

		gateway.EXPECT().Charge(gomock.Any(), orderID, totalCents, gomock.Any()).Return("", errors.New("gateway timeout"))
		paymentRepo.EXPECT().MarkFailed(gomock.Any(), gomock.Any(), "gateway timeout", gomock.Any()).Return(true, nil)
		publisher.EXPECT().PublishPaymentFailed(gomock.Any(), gomock.Any()).Return(errors.New("nats down"))

		err := svc.Process(t.Context(), orderID)
		require.ErrorContains(t, err, "nats down")
	})

	t.Run("should propagate context with span values through all calls", func(t *testing.T) {
		svc, orderRepo, paymentRepo, gateway, publisher := setupPaymentServiceTest(t)
		type ctxKey string
		traceKey := ctxKey("trace_id")
		ctx := context.WithValue(context.Background(), traceKey, "payment-trace-1")

		hasTrace := gomock.Cond(func(x any) bool {
			c, ok := x.(context.Context)
			return ok && c.Value(traceKey) == "payment-trace-1"
		})

		orderRepo.EXPECT().GetOrderByID(hasTrace, orderID).Return(domain.Order{
			ID: orderID, Status: domain.StatusProcessing, TotalCents: totalCents,
		}, nil)
		paymentRepo.EXPECT().UpsertPending(hasTrace, gomock.Any()).DoAndReturn(
			func(_ context.Context, a domain.PaymentAttempt) (domain.PaymentAttempt, error) {
				return a, nil
			},
		)
		gateway.EXPECT().Charge(hasTrace, orderID, totalCents, gomock.Any()).Return("ch_ctx", nil)
		paymentRepo.EXPECT().MarkSucceeded(hasTrace, gomock.Any(), "ch_ctx", gomock.Any()).Return(true, nil)
		publisher.EXPECT().PublishPaymentSucceeded(hasTrace, gomock.Any()).Return(nil)

		err := svc.Process(ctx, orderID)
		require.NoError(t, err)
	})

	t.Run("should pass a recent UTC time to MarkSucceeded", func(t *testing.T) {
		svc, orderRepo, paymentRepo, gateway, publisher := setupPaymentServiceTest(t)

		orderRepo.EXPECT().GetOrderByID(gomock.Any(), orderID).Return(domain.Order{
			ID: orderID, Status: domain.StatusProcessing, TotalCents: totalCents,
		}, nil)

		paymentRepo.EXPECT().UpsertPending(gomock.Any(), gomock.Any()).DoAndReturn(
			func(_ context.Context, a domain.PaymentAttempt) (domain.PaymentAttempt, error) {
				return a, nil
			},
		)

		before := time.Now().UTC()
		gateway.EXPECT().Charge(gomock.Any(), orderID, totalCents, gomock.Any()).Return("ch_t", nil)

		paymentRepo.EXPECT().MarkSucceeded(gomock.Any(), gomock.Any(), "ch_t", gomock.Any()).DoAndReturn(
			func(_ context.Context, _ uuid.UUID, _ string, updatedAt time.Time) (bool, error) {
				after := time.Now().UTC()
				require.False(t, updatedAt.Before(before.Add(-time.Second)), "updatedAt should not be in the past")
				require.False(t, updatedAt.After(after.Add(time.Second)), "updatedAt should not be in the future")
				require.Equal(t, time.UTC, updatedAt.Location())
				return true, nil
			},
		)
		publisher.EXPECT().PublishPaymentSucceeded(gomock.Any(), gomock.Any()).Return(nil)

		err := svc.Process(t.Context(), orderID)
		require.NoError(t, err)
	})

	t.Run("should pass a recent UTC time to MarkFailed", func(t *testing.T) {
		svc, orderRepo, paymentRepo, gateway, publisher := setupPaymentServiceTest(t)

		orderRepo.EXPECT().GetOrderByID(gomock.Any(), orderID).Return(domain.Order{
			ID: orderID, Status: domain.StatusProcessing, TotalCents: totalCents,
		}, nil)

		paymentRepo.EXPECT().UpsertPending(gomock.Any(), gomock.Any()).DoAndReturn(
			func(_ context.Context, a domain.PaymentAttempt) (domain.PaymentAttempt, error) {
				return a, nil
			},
		)

		before := time.Now().UTC()
		gateway.EXPECT().Charge(gomock.Any(), orderID, totalCents, gomock.Any()).Return("", errors.New("declined"))

		paymentRepo.EXPECT().MarkFailed(gomock.Any(), gomock.Any(), "declined", gomock.Any()).DoAndReturn(
			func(_ context.Context, _ uuid.UUID, _ string, updatedAt time.Time) (bool, error) {
				after := time.Now().UTC()
				require.False(t, updatedAt.Before(before.Add(-time.Second)))
				require.False(t, updatedAt.After(after.Add(time.Second)))
				require.Equal(t, time.UTC, updatedAt.Location())
				return true, nil
			},
		)
		publisher.EXPECT().PublishPaymentFailed(gomock.Any(), gomock.Any()).Return(nil)

		err := svc.Process(t.Context(), orderID)
		require.NoError(t, err)
	})

	t.Run("should accept zero totalCents and pass it to gateway", func(t *testing.T) {
		svc, orderRepo, paymentRepo, gateway, publisher := setupPaymentServiceTest(t)

		orderRepo.EXPECT().GetOrderByID(gomock.Any(), orderID).Return(domain.Order{
			ID: orderID, Status: domain.StatusProcessing, TotalCents: 0,
		}, nil)

		paymentRepo.EXPECT().UpsertPending(gomock.Any(), gomock.Any()).DoAndReturn(
			func(_ context.Context, a domain.PaymentAttempt) (domain.PaymentAttempt, error) {
				require.Equal(t, int64(0), a.AmountCents)
				return a, nil
			},
		)

		gateway.EXPECT().Charge(gomock.Any(), orderID, int64(0), gomock.Any()).Return("ch_zero", nil)
		paymentRepo.EXPECT().MarkSucceeded(gomock.Any(), gomock.Any(), "ch_zero", gomock.Any()).Return(true, nil)
		publisher.EXPECT().PublishPaymentSucceeded(gomock.Any(), gomock.Any()).Return(nil)

		err := svc.Process(t.Context(), orderID)
		require.NoError(t, err)
	})
}
