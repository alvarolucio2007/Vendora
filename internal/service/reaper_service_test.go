package service_test

import (
	"bytes"
	"context"
	"errors"
	"log"
	"os"
	"strconv"
	"testing"
	"time"
	"uuid"

	"github.com/stretchr/testify/require"
	"go.uber.org/mock/gomock"

	"github.com/alvarolucio2007/vendora/internal/domain"
	"github.com/alvarolucio2007/vendora/internal/mocks"
	"github.com/alvarolucio2007/vendora/internal/service"
)

func setupReaperTest(t *testing.T, staleAfter time.Duration, batchSize int) (
	*service.ReaperService,
	*mocks.MockOrderRepository,
	*mocks.MockPaymentRepository,
	*mocks.MockEventPublisher,
) {
	t.Helper()
	ctrl := gomock.NewController(t)
	orderRepo := mocks.NewMockOrderRepository(ctrl)
	paymentRepo := mocks.NewMockPaymentRepository(ctrl)
	publisher := mocks.NewMockEventPublisher(ctrl)
	svc := service.NewReaperService(orderRepo, paymentRepo, publisher, staleAfter, batchSize)
	return svc, orderRepo, paymentRepo, publisher
}

func staleOrder(orderID uuid.UUID) domain.Order {
	now := time.Now().UTC().Truncate(time.Microsecond)
	return domain.Order{
		ID:         orderID,
		Status:     domain.StatusProcessing,
		TotalCents: 1000,
		CreatedAt:  now.Add(-2 * time.Hour),
		UpdatedAt:  &now,
	}
}

func succeededAttempt(orderID uuid.UUID) domain.PaymentAttempt {
	return domain.PaymentAttempt{
		ID:              uuid.New(),
		OrderID:         orderID,
		IdempotencyKey:  uuid.New(),
		AmountCents:     1000,
		Status:          domain.PaymentAttemptSucceeded,
		GatewayChargeID: "ch_x",
	}
}

func failedAttempt(orderID uuid.UUID, reason string) domain.PaymentAttempt {
	return domain.PaymentAttempt{
		ID:             uuid.New(),
		OrderID:        orderID,
		IdempotencyKey: uuid.New(),
		AmountCents:    1000,
		Status:         domain.PaymentAttemptFailed,
		FailureReason:  reason,
	}
}

func pendingAttempt(orderID uuid.UUID) domain.PaymentAttempt {
	return domain.PaymentAttempt{
		ID:             uuid.New(),
		OrderID:        orderID,
		IdempotencyKey: uuid.New(),
		AmountCents:    1000,
		Status:         domain.PaymentAttemptPending,
	}
}

func TestReaperService_Sweep(t *testing.T) {
	t.Run("should return error from FindStaleProcessingOrders", func(t *testing.T) {
		svc, orderRepo, _, _ := setupReaperTest(t, time.Hour, 10)

		orderRepo.EXPECT().FindStaleProcessingOrders(gomock.Any(), gomock.Any(), 10).
			Return(nil, errors.New("db down"))

		err := svc.Sweep(t.Context())
		require.ErrorContains(t, err, "db down")
	})

	t.Run("should return nil on empty order list", func(t *testing.T) {
		svc, orderRepo, paymentRepo, publisher := setupReaperTest(t, time.Hour, 10)

		orderRepo.EXPECT().FindStaleProcessingOrders(gomock.Any(), gomock.Any(), 10).
			Return([]domain.Order{}, nil)
		paymentRepo.EXPECT().GetByOrderID(gomock.Any(), gomock.Any()).Times(0)
		publisher.EXPECT().PublishOrderPaid(gomock.Any(), gomock.Any()).Times(0)
		publisher.EXPECT().PublishOrderFailed(gomock.Any(), gomock.Any()).Times(0)
		publisher.EXPECT().PublishOrderCreated(gomock.Any(), gomock.Any()).Times(0)
		orderRepo.EXPECT().FindStalePendingOrders(gomock.Any(), gomock.Any(), 10).
			Return([]domain.Order{}, nil)

		err := svc.Sweep(t.Context())
		require.NoError(t, err)
	})

	t.Run("should pass cutoff = now - staleAfter in UTC", func(t *testing.T) {
		svc, orderRepo, _, _ := setupReaperTest(t, 30*time.Minute, 10)
		before := time.Now().UTC().Add(-30 * time.Minute)

		orderRepo.EXPECT().FindStaleProcessingOrders(gomock.Any(), gomock.Any(), 10).
			DoAndReturn(func(_ context.Context, cutoff time.Time, _ int) ([]domain.Order, error) {
				after := time.Now().UTC().Add(-30 * time.Minute)
				require.Equal(t, time.UTC, cutoff.Location())
				require.False(t, cutoff.Before(before.Add(-time.Second)), "cutoff too far in past")
				require.False(t, cutoff.After(after.Add(time.Second)), "cutoff too far in future")
				return []domain.Order{}, nil
			})
		orderRepo.EXPECT().FindStalePendingOrders(gomock.Any(), gomock.Any(), 10).
			DoAndReturn(func(_ context.Context, cutoff time.Time, _ int) ([]domain.Order, error) {
				after := time.Now().UTC().Add(-30 * time.Minute)
				require.Equal(t, time.UTC, cutoff.Location())
				require.False(t, cutoff.Before(before.Add(-time.Second)), "cutoff too far in past")
				require.False(t, cutoff.After(after.Add(time.Second)), "cutoff too far in future")
				return []domain.Order{}, nil
			})

		require.NoError(t, svc.Sweep(t.Context()))
	})

	t.Run("should pass batchSize to repo", func(t *testing.T) {
		svc, orderRepo, _, _ := setupReaperTest(t, time.Hour, 42)

		orderRepo.EXPECT().FindStaleProcessingOrders(gomock.Any(), gomock.Any(), 42).
			Return([]domain.Order{}, nil)
		orderRepo.EXPECT().FindStalePendingOrders(gomock.Any(), gomock.Any(), 42).
			Return([]domain.Order{}, nil)

		require.NoError(t, svc.Sweep(t.Context()))
	})

	t.Run("should reconcile each order in a batch", func(t *testing.T) {
		svc, orderRepo, paymentRepo, publisher := setupReaperTest(t, time.Hour, 10)
		o1, o2, o3 := uuid.New(), uuid.New(), uuid.New()

		orderRepo.EXPECT().FindStaleProcessingOrders(gomock.Any(), gomock.Any(), 10).
			Return([]domain.Order{staleOrder(o1), staleOrder(o2), staleOrder(o3)}, nil)
		paymentRepo.EXPECT().GetByOrderID(gomock.Any(), o1).Return(succeededAttempt(o1), nil)
		paymentRepo.EXPECT().GetByOrderID(gomock.Any(), o2).Return(succeededAttempt(o2), nil)
		paymentRepo.EXPECT().GetByOrderID(gomock.Any(), o3).Return(succeededAttempt(o3), nil)
		orderRepo.EXPECT().TransitionOrderStatus(gomock.Any(), o1,
			domain.StatusProcessing, domain.StatusPaid, gomock.Any()).Return(true, nil)
		orderRepo.EXPECT().TransitionOrderStatus(gomock.Any(), o2,
			domain.StatusProcessing, domain.StatusPaid, gomock.Any()).Return(true, nil)
		orderRepo.EXPECT().TransitionOrderStatus(gomock.Any(), o3,
			domain.StatusProcessing, domain.StatusPaid, gomock.Any()).Return(true, nil)
		publisher.EXPECT().PublishOrderPaid(gomock.Any(), gomock.Any()).Return(nil).Times(3)
		orderRepo.EXPECT().FindStalePendingOrders(gomock.Any(), gomock.Any(), 10).
			Return([]domain.Order{}, nil)

		require.NoError(t, svc.Sweep(t.Context()))
	})

	t.Run("should continue batch on reconcile failure and log the failing order", func(t *testing.T) {
		var buf bytes.Buffer
		log.SetOutput(&buf)
		defer log.SetOutput(os.Stderr)

		svc, orderRepo, paymentRepo, publisher := setupReaperTest(t, time.Hour, 10)
		o1, o2 := uuid.New(), uuid.New()

		orderRepo.EXPECT().FindStaleProcessingOrders(gomock.Any(), gomock.Any(), 10).
			Return([]domain.Order{staleOrder(o1), staleOrder(o2)}, nil)
		paymentRepo.EXPECT().GetByOrderID(gomock.Any(), o1).Return(domain.PaymentAttempt{}, errors.New("boom"))
		paymentRepo.EXPECT().GetByOrderID(gomock.Any(), o2).Return(succeededAttempt(o2), nil)
		orderRepo.EXPECT().TransitionOrderStatus(gomock.Any(), o2,
			domain.StatusProcessing, domain.StatusPaid, gomock.Any()).Return(true, nil)
		publisher.EXPECT().PublishOrderPaid(gomock.Any(), gomock.Any()).Return(nil)
		orderRepo.EXPECT().FindStalePendingOrders(gomock.Any(), gomock.Any(), 10).
			Return([]domain.Order{}, nil)

		require.NoError(t, svc.Sweep(t.Context()), "Sweep must return nil even when one reconcile fails")
		require.Contains(t, buf.String(), "boom")
		require.Contains(t, buf.String(), o1.String(), "log must include failing order ID")
	})

	t.Run("should return nil even when all reconciles fail", func(t *testing.T) {
		var buf bytes.Buffer
		log.SetOutput(&buf)
		defer log.SetOutput(os.Stderr)

		svc, orderRepo, paymentRepo, _ := setupReaperTest(t, time.Hour, 10)
		o1, o2 := uuid.New(), uuid.New()

		orderRepo.EXPECT().FindStaleProcessingOrders(gomock.Any(), gomock.Any(), 10).
			Return([]domain.Order{staleOrder(o1), staleOrder(o2)}, nil)
		paymentRepo.EXPECT().GetByOrderID(gomock.Any(), o1).Return(domain.PaymentAttempt{}, errors.New("err1"))
		paymentRepo.EXPECT().GetByOrderID(gomock.Any(), o2).Return(domain.PaymentAttempt{}, errors.New("err2"))
		orderRepo.EXPECT().FindStalePendingOrders(gomock.Any(), gomock.Any(), 10).
			Return([]domain.Order{}, nil)

		require.NoError(t, svc.Sweep(t.Context()))
		require.Contains(t, buf.String(), "err1")
		require.Contains(t, buf.String(), "err2")
	})
}

func TestReaperService_Sweep_StalePending(t *testing.T) {
	t.Run("should return error from FindStalePendingOrders", func(t *testing.T) {
		svc, orderRepo, _, _ := setupReaperTest(t, time.Hour, 10)

		orderRepo.EXPECT().FindStaleProcessingOrders(gomock.Any(), gomock.Any(), 10).
			Return([]domain.Order{}, nil)
		orderRepo.EXPECT().FindStalePendingOrders(gomock.Any(), gomock.Any(), 10).
			Return(nil, errors.New("db down on pending"))

		err := svc.Sweep(t.Context())
		require.ErrorContains(t, err, "db down on pending")
	})

	t.Run("should republish OrderCreated for each stale pending order", func(t *testing.T) {
		svc, orderRepo, _, publisher := setupReaperTest(t, time.Hour, 10)
		p1, p2 := uuid.New(), uuid.New()

		orderRepo.EXPECT().FindStaleProcessingOrders(gomock.Any(), gomock.Any(), 10).
			Return([]domain.Order{}, nil)
		orderRepo.EXPECT().FindStalePendingOrders(gomock.Any(), gomock.Any(), 10).
			Return([]domain.Order{staleOrder(p1), staleOrder(p2)}, nil)
		publisher.EXPECT().PublishOrderCreated(gomock.Any(), domain.OrderCreated{OrderID: p1}).Return(nil)
		publisher.EXPECT().PublishOrderCreated(gomock.Any(), domain.OrderCreated{OrderID: p2}).Return(nil)

		require.NoError(t, svc.Sweep(t.Context()))
	})

	t.Run("should continue batch and log when PublishOrderCreated fails", func(t *testing.T) {
		var buf bytes.Buffer
		log.SetOutput(&buf)
		defer log.SetOutput(os.Stderr)

		svc, orderRepo, _, publisher := setupReaperTest(t, time.Hour, 10)
		p1, p2 := uuid.New(), uuid.New()

		orderRepo.EXPECT().FindStaleProcessingOrders(gomock.Any(), gomock.Any(), 10).
			Return([]domain.Order{}, nil)
		orderRepo.EXPECT().FindStalePendingOrders(gomock.Any(), gomock.Any(), 10).
			Return([]domain.Order{staleOrder(p1), staleOrder(p2)}, nil)
		publisher.EXPECT().PublishOrderCreated(gomock.Any(), domain.OrderCreated{OrderID: p1}).
			Return(errors.New("nats down"))
		publisher.EXPECT().PublishOrderCreated(gomock.Any(), domain.OrderCreated{OrderID: p2}).
			Return(nil)

		require.NoError(t, svc.Sweep(t.Context()))
		require.Contains(t, buf.String(), "nats down")
		require.Contains(t, buf.String(), p1.String())
	})
}

func TestReaperService_Reconcile_AttemptNotFound(t *testing.T) {
	t.Run("should revert processing to pending and publish OrderCreated", func(t *testing.T) {
		svc, orderRepo, paymentRepo, publisher := setupReaperTest(t, time.Hour, 10)
		orderID := uuid.New()

		orderRepo.EXPECT().FindStaleProcessingOrders(gomock.Any(), gomock.Any(), gomock.Any()).
			Return([]domain.Order{staleOrder(orderID)}, nil)
		paymentRepo.EXPECT().GetByOrderID(gomock.Any(), orderID).
			Return(domain.PaymentAttempt{}, domain.ErrPaymentAttemptNotFound)
		orderRepo.EXPECT().TransitionOrderStatus(gomock.Any(), orderID,
			domain.StatusProcessing, domain.StatusPending, gomock.Any()).Return(true, nil)
		publisher.EXPECT().PublishOrderCreated(gomock.Any(), gomock.Any()).DoAndReturn(
			func(_ context.Context, evt domain.OrderCreated) error {
				require.Equal(t, orderID, evt.OrderID)
				return nil
			})
		orderRepo.EXPECT().FindStalePendingOrders(gomock.Any(), gomock.Any(), gomock.Any()).
			Return([]domain.Order{}, nil)

		require.NoError(t, svc.Sweep(t.Context()))
	})

	t.Run("should not publish when revert loses CAS race", func(t *testing.T) {
		svc, orderRepo, paymentRepo, publisher := setupReaperTest(t, time.Hour, 10)
		orderID := uuid.New()

		orderRepo.EXPECT().FindStaleProcessingOrders(gomock.Any(), gomock.Any(), gomock.Any()).
			Return([]domain.Order{staleOrder(orderID)}, nil)
		paymentRepo.EXPECT().GetByOrderID(gomock.Any(), orderID).
			Return(domain.PaymentAttempt{}, domain.ErrPaymentAttemptNotFound)
		orderRepo.EXPECT().TransitionOrderStatus(gomock.Any(), orderID,
			domain.StatusProcessing, domain.StatusPending, gomock.Any()).Return(false, nil)
		publisher.EXPECT().PublishOrderCreated(gomock.Any(), gomock.Any()).Times(0)
		orderRepo.EXPECT().FindStalePendingOrders(gomock.Any(), gomock.Any(), gomock.Any()).
			Return([]domain.Order{}, nil)

		require.NoError(t, svc.Sweep(t.Context()))
	})

	t.Run("should log and continue when revert transition errors", func(t *testing.T) {
		var buf bytes.Buffer
		log.SetOutput(&buf)
		defer log.SetOutput(os.Stderr)

		svc, orderRepo, paymentRepo, publisher := setupReaperTest(t, time.Hour, 10)
		orderID := uuid.New()

		orderRepo.EXPECT().FindStaleProcessingOrders(gomock.Any(), gomock.Any(), gomock.Any()).
			Return([]domain.Order{staleOrder(orderID)}, nil)
		paymentRepo.EXPECT().GetByOrderID(gomock.Any(), orderID).
			Return(domain.PaymentAttempt{}, domain.ErrPaymentAttemptNotFound)
		orderRepo.EXPECT().TransitionOrderStatus(gomock.Any(), orderID,
			domain.StatusProcessing, domain.StatusPending, gomock.Any()).
			Return(false, errors.New("db deadlock"))
		publisher.EXPECT().PublishOrderCreated(gomock.Any(), gomock.Any()).Times(0)
		orderRepo.EXPECT().FindStalePendingOrders(gomock.Any(), gomock.Any(), gomock.Any()).
			Return([]domain.Order{}, nil)

		require.NoError(t, svc.Sweep(t.Context()))
		require.Contains(t, buf.String(), "db deadlock")
	})

	t.Run("should log and continue when publish fails", func(t *testing.T) {
		var buf bytes.Buffer
		log.SetOutput(&buf)
		defer log.SetOutput(os.Stderr)

		svc, orderRepo, paymentRepo, publisher := setupReaperTest(t, time.Hour, 10)
		orderID := uuid.New()

		orderRepo.EXPECT().FindStaleProcessingOrders(gomock.Any(), gomock.Any(), gomock.Any()).
			Return([]domain.Order{staleOrder(orderID)}, nil)
		paymentRepo.EXPECT().GetByOrderID(gomock.Any(), orderID).
			Return(domain.PaymentAttempt{}, domain.ErrPaymentAttemptNotFound)
		orderRepo.EXPECT().TransitionOrderStatus(gomock.Any(), orderID,
			domain.StatusProcessing, domain.StatusPending, gomock.Any()).Return(true, nil)
		publisher.EXPECT().PublishOrderCreated(gomock.Any(), gomock.Any()).
			Return(errors.New("nats down"))
		orderRepo.EXPECT().FindStalePendingOrders(gomock.Any(), gomock.Any(), gomock.Any()).
			Return([]domain.Order{}, nil)

		require.NoError(t, svc.Sweep(t.Context()))
		require.Contains(t, buf.String(), "nats down")
	})
}

func TestReaperService_Reconcile_AttemptSucceeded(t *testing.T) {
	t.Run("should transition processing to paid and publish OrderPaid", func(t *testing.T) {
		svc, orderRepo, paymentRepo, publisher := setupReaperTest(t, time.Hour, 10)
		orderID := uuid.New()

		orderRepo.EXPECT().FindStaleProcessingOrders(gomock.Any(), gomock.Any(), gomock.Any()).
			Return([]domain.Order{staleOrder(orderID)}, nil)
		paymentRepo.EXPECT().GetByOrderID(gomock.Any(), orderID).
			Return(succeededAttempt(orderID), nil)
		orderRepo.EXPECT().TransitionOrderStatus(gomock.Any(), orderID,
			domain.StatusProcessing, domain.StatusPaid, gomock.Any()).Return(true, nil)
		publisher.EXPECT().PublishOrderPaid(gomock.Any(), gomock.Any()).DoAndReturn(
			func(_ context.Context, evt domain.OrderPaid) error {
				require.Equal(t, orderID, evt.OrderID)
				return nil
			})
		orderRepo.EXPECT().FindStalePendingOrders(gomock.Any(), gomock.Any(), gomock.Any()).
			Return([]domain.Order{}, nil)

		require.NoError(t, svc.Sweep(t.Context()))
	})

	t.Run("should not publish when transition loses CAS race", func(t *testing.T) {
		svc, orderRepo, paymentRepo, publisher := setupReaperTest(t, time.Hour, 10)
		orderID := uuid.New()

		orderRepo.EXPECT().FindStaleProcessingOrders(gomock.Any(), gomock.Any(), gomock.Any()).
			Return([]domain.Order{staleOrder(orderID)}, nil)
		paymentRepo.EXPECT().GetByOrderID(gomock.Any(), orderID).
			Return(succeededAttempt(orderID), nil)
		orderRepo.EXPECT().TransitionOrderStatus(gomock.Any(), orderID,
			domain.StatusProcessing, domain.StatusPaid, gomock.Any()).Return(false, nil)
		publisher.EXPECT().PublishOrderPaid(gomock.Any(), gomock.Any()).Times(0)
		orderRepo.EXPECT().FindStalePendingOrders(gomock.Any(), gomock.Any(), gomock.Any()).
			Return([]domain.Order{}, nil)

		require.NoError(t, svc.Sweep(t.Context()))
	})

	t.Run("BUG: publish failure after transition leaves order Paid with no event and no retry", func(t *testing.T) {
		var buf bytes.Buffer
		log.SetOutput(&buf)
		defer log.SetOutput(os.Stderr)

		svc, orderRepo, paymentRepo, publisher := setupReaperTest(t, time.Hour, 10)
		orderID := uuid.New()

		orderRepo.EXPECT().FindStaleProcessingOrders(gomock.Any(), gomock.Any(), gomock.Any()).
			Return([]domain.Order{staleOrder(orderID)}, nil)
		paymentRepo.EXPECT().GetByOrderID(gomock.Any(), orderID).
			Return(succeededAttempt(orderID), nil)
		orderRepo.EXPECT().TransitionOrderStatus(gomock.Any(), orderID,
			domain.StatusProcessing, domain.StatusPaid, gomock.Any()).Return(true, nil)
		publisher.EXPECT().PublishOrderPaid(gomock.Any(), gomock.Any()).
			Return(errors.New("nats down"))
		orderRepo.EXPECT().FindStalePendingOrders(gomock.Any(), gomock.Any(), gomock.Any()).
			Return([]domain.Order{}, nil)

		require.NoError(t, svc.Sweep(t.Context()))
		require.Contains(t, buf.String(), "nats down")

		t.Log("BUG: Transition succeeded (order is now Paid), then PublishOrderPaid failed. Order is no longer Processing, so the next sweep won't pick it up. OrderPaid is LOST unless the payment.succeeded event is still in NATS for the saga to re-consume. Fix options: (1) outbox pattern (transition + outbox row in same tx); (2) revert transition on publish failure; (3) rely on saga retry - only works if payment.succeeded was published.")
	})
}

func TestReaperService_Reconcile_AttemptFailed(t *testing.T) {
	t.Run("should transition processing to failed and publish OrderFailed with reason", func(t *testing.T) {
		svc, orderRepo, paymentRepo, publisher := setupReaperTest(t, time.Hour, 10)
		orderID := uuid.New()
		reason := "card declined"

		orderRepo.EXPECT().FindStaleProcessingOrders(gomock.Any(), gomock.Any(), gomock.Any()).
			Return([]domain.Order{staleOrder(orderID)}, nil)
		paymentRepo.EXPECT().GetByOrderID(gomock.Any(), orderID).
			Return(failedAttempt(orderID, reason), nil)
		orderRepo.EXPECT().TransitionOrderStatus(gomock.Any(), orderID,
			domain.StatusProcessing, domain.StatusFailed, gomock.Any()).Return(true, nil)
		publisher.EXPECT().PublishOrderFailed(gomock.Any(), gomock.Any()).DoAndReturn(
			func(_ context.Context, evt domain.OrderFailed) error {
				require.Equal(t, orderID, evt.OrderID)
				require.Equal(t, reason, evt.Reason)
				return nil
			})
		orderRepo.EXPECT().FindStalePendingOrders(gomock.Any(), gomock.Any(), gomock.Any()).
			Return([]domain.Order{}, nil)

		require.NoError(t, svc.Sweep(t.Context()))
	})

	t.Run("should publish OrderFailed with empty reason when attempt has none", func(t *testing.T) {
		svc, orderRepo, paymentRepo, publisher := setupReaperTest(t, time.Hour, 10)
		orderID := uuid.New()

		orderRepo.EXPECT().FindStaleProcessingOrders(gomock.Any(), gomock.Any(), gomock.Any()).
			Return([]domain.Order{staleOrder(orderID)}, nil)
		paymentRepo.EXPECT().GetByOrderID(gomock.Any(), orderID).
			Return(failedAttempt(orderID, ""), nil)
		orderRepo.EXPECT().TransitionOrderStatus(gomock.Any(), orderID,
			domain.StatusProcessing, domain.StatusFailed, gomock.Any()).Return(true, nil)
		publisher.EXPECT().PublishOrderFailed(gomock.Any(), gomock.Any()).DoAndReturn(
			func(_ context.Context, evt domain.OrderFailed) error {
				require.Equal(t, "", evt.Reason)
				return nil
			})
		orderRepo.EXPECT().FindStalePendingOrders(gomock.Any(), gomock.Any(), gomock.Any()).
			Return([]domain.Order{}, nil)

		require.NoError(t, svc.Sweep(t.Context()))
	})

	t.Run("should not publish when transition loses CAS race", func(t *testing.T) {
		svc, orderRepo, paymentRepo, publisher := setupReaperTest(t, time.Hour, 10)
		orderID := uuid.New()

		orderRepo.EXPECT().FindStaleProcessingOrders(gomock.Any(), gomock.Any(), gomock.Any()).
			Return([]domain.Order{staleOrder(orderID)}, nil)
		paymentRepo.EXPECT().GetByOrderID(gomock.Any(), orderID).
			Return(failedAttempt(orderID, "declined"), nil)
		orderRepo.EXPECT().TransitionOrderStatus(gomock.Any(), orderID,
			domain.StatusProcessing, domain.StatusFailed, gomock.Any()).Return(false, nil)
		publisher.EXPECT().PublishOrderFailed(gomock.Any(), gomock.Any()).Times(0)
		orderRepo.EXPECT().FindStalePendingOrders(gomock.Any(), gomock.Any(), gomock.Any()).
			Return([]domain.Order{}, nil)

		require.NoError(t, svc.Sweep(t.Context()))
	})

	t.Run("should log and continue when publish fails", func(t *testing.T) {
		var buf bytes.Buffer
		log.SetOutput(&buf)
		defer log.SetOutput(os.Stderr)

		svc, orderRepo, paymentRepo, publisher := setupReaperTest(t, time.Hour, 10)
		orderID := uuid.New()

		orderRepo.EXPECT().FindStaleProcessingOrders(gomock.Any(), gomock.Any(), gomock.Any()).
			Return([]domain.Order{staleOrder(orderID)}, nil)
		paymentRepo.EXPECT().GetByOrderID(gomock.Any(), orderID).
			Return(failedAttempt(orderID, "declined"), nil)
		orderRepo.EXPECT().TransitionOrderStatus(gomock.Any(), orderID,
			domain.StatusProcessing, domain.StatusFailed, gomock.Any()).Return(true, nil)
		publisher.EXPECT().PublishOrderFailed(gomock.Any(), gomock.Any()).
			Return(errors.New("nats down"))
		orderRepo.EXPECT().FindStalePendingOrders(gomock.Any(), gomock.Any(), gomock.Any()).
			Return([]domain.Order{}, nil)

		require.NoError(t, svc.Sweep(t.Context()))
		require.Contains(t, buf.String(), "nats down")
	})
}

func TestReaperService_Reconcile_AttemptPending(t *testing.T) {
	t.Run("should revert processing to pending and publish OrderCreated", func(t *testing.T) {
		svc, orderRepo, paymentRepo, publisher := setupReaperTest(t, time.Hour, 10)
		orderID := uuid.New()

		orderRepo.EXPECT().FindStaleProcessingOrders(gomock.Any(), gomock.Any(), gomock.Any()).
			Return([]domain.Order{staleOrder(orderID)}, nil)
		paymentRepo.EXPECT().GetByOrderID(gomock.Any(), orderID).
			Return(pendingAttempt(orderID), nil)
		orderRepo.EXPECT().TransitionOrderStatus(gomock.Any(), orderID,
			domain.StatusProcessing, domain.StatusPending, gomock.Any()).Return(true, nil)
		publisher.EXPECT().PublishOrderCreated(gomock.Any(), gomock.Any()).DoAndReturn(
			func(_ context.Context, evt domain.OrderCreated) error {
				require.Equal(t, orderID, evt.OrderID)
				return nil
			})
		orderRepo.EXPECT().FindStalePendingOrders(gomock.Any(), gomock.Any(), gomock.Any()).
			Return([]domain.Order{}, nil)

		require.NoError(t, svc.Sweep(t.Context()))

		t.Log("DESIGN: reaper calls TransitionOrderStatus(Processing, Pending) which CanTransitionTo rejects. Reaper bypasses the state machine by calling the repo directly. If service-level TransitionOrderStatus becomes the sole path, this recovery breaks. Either update CanTransitionTo to allow Processing -> Pending for recovery, or document the repo-level bypass as intentional.")
	})

	t.Run("should not publish when revert loses CAS race", func(t *testing.T) {
		svc, orderRepo, paymentRepo, publisher := setupReaperTest(t, time.Hour, 10)
		orderID := uuid.New()

		orderRepo.EXPECT().FindStaleProcessingOrders(gomock.Any(), gomock.Any(), gomock.Any()).
			Return([]domain.Order{staleOrder(orderID)}, nil)
		paymentRepo.EXPECT().GetByOrderID(gomock.Any(), orderID).
			Return(pendingAttempt(orderID), nil)
		orderRepo.EXPECT().TransitionOrderStatus(gomock.Any(), orderID,
			domain.StatusProcessing, domain.StatusPending, gomock.Any()).Return(false, nil)
		publisher.EXPECT().PublishOrderCreated(gomock.Any(), gomock.Any()).Times(0)
		orderRepo.EXPECT().FindStalePendingOrders(gomock.Any(), gomock.Any(), gomock.Any()).
			Return([]domain.Order{}, nil)

		require.NoError(t, svc.Sweep(t.Context()))
	})
}

func TestReaperService_Reconcile_UnknownAttemptStatus(t *testing.T) {
	t.Run("invalid attempt status shouldn't be silently ignored", func(t *testing.T) {
		var buf bytes.Buffer
		log.SetOutput(&buf)
		defer log.SetOutput(os.Stderr)

		svc, orderRepo, paymentRepo, publisher := setupReaperTest(t, time.Hour, 10)
		orderID := uuid.New()

		code := 99
		status := domain.PaymentAttemptStatus(strconv.Itoa(code))
		unknownAttempt := domain.PaymentAttempt{
			ID:      uuid.New(),
			OrderID: orderID,
			Status:  status,
		}

		orderRepo.EXPECT().FindStaleProcessingOrders(gomock.Any(), gomock.Any(), gomock.Any()).
			Return([]domain.Order{staleOrder(orderID)}, nil)
		paymentRepo.EXPECT().GetByOrderID(gomock.Any(), orderID).Return(unknownAttempt, nil)
		orderRepo.EXPECT().TransitionOrderStatus(gomock.Any(), gomock.Any(), gomock.Any(), gomock.Any(), gomock.Any()).Times(0)
		publisher.EXPECT().PublishOrderCreated(gomock.Any(), gomock.Any()).Times(0)
		publisher.EXPECT().PublishOrderPaid(gomock.Any(), gomock.Any()).Times(0)
		publisher.EXPECT().PublishOrderFailed(gomock.Any(), gomock.Any()).Times(0)
		orderRepo.EXPECT().FindStalePendingOrders(gomock.Any(), gomock.Any(), gomock.Any()).
			Return([]domain.Order{}, nil)

		require.NoError(t, svc.Sweep(t.Context()))

		require.Contains(t, buf.String(), "invalid",
			"unknown attempt status must be logged at minimum; reaper silently returns nil otherwise. Fix: add default: log.Printf(\"reaper: unknown attempt status %q order=%s\", attempt.Status, orderID); return nil (or return an error so Sweep logs it)")
	})
}

func TestReaperService_Reconcile_GetByOrderIDError(t *testing.T) {
	t.Run("should log and continue when GetByOrderID returns generic error", func(t *testing.T) {
		var buf bytes.Buffer
		log.SetOutput(&buf)
		defer log.SetOutput(os.Stderr)

		svc, orderRepo, paymentRepo, _ := setupReaperTest(t, time.Hour, 10)
		orderID := uuid.New()

		orderRepo.EXPECT().FindStaleProcessingOrders(gomock.Any(), gomock.Any(), gomock.Any()).
			Return([]domain.Order{staleOrder(orderID)}, nil)
		paymentRepo.EXPECT().GetByOrderID(gomock.Any(), orderID).
			Return(domain.PaymentAttempt{}, errors.New("mongo timeout"))
		orderRepo.EXPECT().FindStalePendingOrders(gomock.Any(), gomock.Any(), gomock.Any()).
			Return([]domain.Order{}, nil)

		require.NoError(t, svc.Sweep(t.Context()))
		require.Contains(t, buf.String(), "mongo timeout")
	})
}

func TestReaperService_Sweep_EdgeCases(t *testing.T) {
	t.Run("staleAfter = 0 passes cutoff approximately now", func(t *testing.T) {
		svc, orderRepo, _, _ := setupReaperTest(t, 0, 10)

		before := time.Now().UTC()
		orderRepo.EXPECT().FindStaleProcessingOrders(gomock.Any(), gomock.Any(), 10).
			DoAndReturn(func(_ context.Context, cutoff time.Time, _ int) ([]domain.Order, error) {
				after := time.Now().UTC()
				require.False(t, cutoff.Before(before.Add(-time.Second)), "cutoff too far in past")
				require.False(t, cutoff.After(after.Add(time.Second)), "cutoff too far in future")
				return []domain.Order{}, nil
			})
		orderRepo.EXPECT().FindStalePendingOrders(gomock.Any(), gomock.Any(), 10).
			Return([]domain.Order{}, nil)

		require.NoError(t, svc.Sweep(t.Context()))
	})

	t.Run("batchSize = 0 passes 0 through", func(t *testing.T) {
		svc, orderRepo, _, _ := setupReaperTest(t, time.Hour, 0)

		orderRepo.EXPECT().FindStaleProcessingOrders(gomock.Any(), gomock.Any(), 0).
			Return([]domain.Order{}, nil)
		orderRepo.EXPECT().FindStalePendingOrders(gomock.Any(), gomock.Any(), 0).
			Return([]domain.Order{}, nil)

		require.NoError(t, svc.Sweep(t.Context()))
	})

	t.Run("canceled context propagates to FindStaleProcessingOrders", func(t *testing.T) {
		svc, orderRepo, _, _ := setupReaperTest(t, time.Hour, 10)
		ctx, cancel := context.WithCancel(context.Background())
		cancel()

		isCanceledCtx := gomock.Cond(func(x any) bool {
			c, ok := x.(context.Context)
			return ok && errors.Is(c.Err(), context.Canceled)
		})

		orderRepo.EXPECT().FindStaleProcessingOrders(isCanceledCtx, gomock.Any(), 10).
			Return(nil, context.Canceled)

		err := svc.Sweep(ctx)
		require.ErrorIs(t, err, context.Canceled)
	})

	t.Run("context values propagate to reconcile calls", func(t *testing.T) {
		svc, orderRepo, paymentRepo, publisher := setupReaperTest(t, time.Hour, 10)
		orderID := uuid.New()

		type ctxKey string
		traceKey := ctxKey("trace")
		ctx := context.WithValue(context.Background(), traceKey, "reaper-trace-1")

		hasTrace := gomock.Cond(func(x any) bool {
			c, ok := x.(context.Context)
			return ok && c.Value(traceKey) == "reaper-trace-1"
		})

		orderRepo.EXPECT().FindStaleProcessingOrders(hasTrace, gomock.Any(), 10).
			Return([]domain.Order{staleOrder(orderID)}, nil)
		paymentRepo.EXPECT().GetByOrderID(hasTrace, orderID).Return(succeededAttempt(orderID), nil)
		orderRepo.EXPECT().TransitionOrderStatus(hasTrace, orderID,
			domain.StatusProcessing, domain.StatusPaid, gomock.Any()).Return(true, nil)
		publisher.EXPECT().PublishOrderPaid(hasTrace, gomock.Any()).Return(nil)
		orderRepo.EXPECT().FindStalePendingOrders(hasTrace, gomock.Any(), 10).
			Return([]domain.Order{}, nil)

		require.NoError(t, svc.Sweep(ctx))
	})
}
