package postgres_test

import (
	"context"
	"sync"
	"testing"
	"time"
	"uuid"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/stretchr/testify/require"

	"github.com/alvarolucio2007/vendora/internal/adapters/outbound/postgres"
	"github.com/alvarolucio2007/vendora/internal/domain"
)

func cleanupPayments(t *testing.T, pool *pgxpool.Pool) {
	t.Helper()
	t.Cleanup(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_, err := pool.Exec(ctx, "TRUNCATE TABLE payment_attempts, order_items, orders, users RESTART IDENTITY CASCADE")
		require.NoError(t, err)
	})
}

func mustPaymentStatus(t *testing.T, s string) domain.PaymentAttemptStatus {
	t.Helper()
	st, err := domain.ToPaymentAttemptStatus(s)
	require.NoError(t, err, "unexpected invalid payment status: %q", s)
	return st
}

func newPaymentAttempt(t *testing.T, orderID uuid.UUID) domain.PaymentAttempt {
	now := time.Now().UTC().Truncate(time.Microsecond)
	return domain.PaymentAttempt{
		ID:             uuid.New(),
		OrderID:        orderID,
		IdempotencyKey: uuid.New(),
		AmountCents:    1000,
		Status:         mustPaymentStatus(t, "pending"),
		CreatedAt:      now,
		UpdatedAt:      &now,
	}
}

func seedPaymentAttempt(t *testing.T, pool *pgxpool.Pool) domain.PaymentAttempt {
	t.Helper()
	user := seedOrderUser(t, pool)
	order := newTestOrder(user.ID, domain.StatusPending, 1000, time.Now().UTC())
	createOrderTest(t, pool, order)

	att := newPaymentAttempt(t, order.ID)
	r := postgres.NewPaymentRepo(pool)
	result, err := r.UpsertPending(t.Context(), att)
	require.NoError(t, err)
	return result
}

func assertPaymentAttemptEqual(t *testing.T, want, got domain.PaymentAttempt) {
	t.Helper()
	require.Equal(t, want.ID, got.ID)
	require.Equal(t, want.OrderID, got.OrderID)
	require.Equal(t, want.IdempotencyKey, got.IdempotencyKey)
	require.Equal(t, want.AmountCents, got.AmountCents)
	require.Equal(t, want.Status, got.Status)
	require.Equal(t, want.GatewayChargeID, got.GatewayChargeID)
	require.Equal(t, want.FailureReason, got.FailureReason)
	require.True(t, want.CreatedAt.Equal(got.CreatedAt))
	if want.UpdatedAt == nil {
		require.Nil(t, got.UpdatedAt)
	} else {
		require.NotNil(t, got.UpdatedAt)
		require.True(t, want.UpdatedAt.Equal(*got.UpdatedAt))
	}
}

func TestPaymentRepo_UpsertPending(t *testing.T) {
	t.Run("should persist a valid pending attempt", func(t *testing.T) {
		cleanupPayments(t, testDB)
		user := seedOrderUser(t, testDB)
		order := newTestOrder(user.ID, domain.StatusPending, 1000, time.Now().UTC())
		createOrderTest(t, testDB, order)

		att := newPaymentAttempt(t, order.ID)
		r := postgres.NewPaymentRepo(testDB)

		got, err := r.UpsertPending(t.Context(), att)
		require.NoError(t, err)
		assertPaymentAttemptEqual(t, att, got)
	})

	t.Run("should return the same attempt on duplicate idempotency key", func(t *testing.T) {
		cleanupPayments(t, testDB)
		user := seedOrderUser(t, testDB)
		order := newTestOrder(user.ID, domain.StatusPending, 1000, time.Now().UTC())
		createOrderTest(t, testDB, order)

		att := newPaymentAttempt(t, order.ID)
		r := postgres.NewPaymentRepo(testDB)

		first, err := r.UpsertPending(t.Context(), att)
		require.NoError(t, err)

		second, err := r.UpsertPending(t.Context(), att)
		require.NoError(t, err)

		require.Equal(t, first.ID, second.ID, "duplicate upsert must return the existing row")
		require.Equal(t, first.IdempotencyKey, second.IdempotencyKey)
		require.Equal(t, first.OrderID, second.OrderID)
	})

	t.Run("should accept zero amount", func(t *testing.T) {
		cleanupPayments(t, testDB)
		user := seedOrderUser(t, testDB)
		order := newTestOrder(user.ID, domain.StatusPending, 0, time.Now().UTC())
		createOrderTest(t, testDB, order)

		att := newPaymentAttempt(t, order.ID)
		att.AmountCents = 0
		r := postgres.NewPaymentRepo(testDB)

		got, err := r.UpsertPending(t.Context(), att)
		require.NoError(t, err)
		require.Equal(t, int64(0), got.AmountCents)
	})

	t.Run("should accept empty gateway_charge_id and failure_reason", func(t *testing.T) {
		cleanupPayments(t, testDB)
		user := seedOrderUser(t, testDB)
		order := newTestOrder(user.ID, domain.StatusPending, 1000, time.Now().UTC())
		createOrderTest(t, testDB, order)

		att := newPaymentAttempt(t, order.ID)
		r := postgres.NewPaymentRepo(testDB)

		got, err := r.UpsertPending(t.Context(), att)
		require.NoError(t, err)
		require.Equal(t, "", got.GatewayChargeID)
		require.Equal(t, "", got.FailureReason)
	})

	t.Run("should fail with canceled context", func(t *testing.T) {
		cleanupPayments(t, testDB)
		user := seedOrderUser(t, testDB)
		order := newTestOrder(user.ID, domain.StatusPending, 1000, time.Now().UTC())
		createOrderTest(t, testDB, order)

		att := newPaymentAttempt(t, order.ID)
		ctx, cancel := context.WithCancel(context.Background())
		cancel()

		r := postgres.NewPaymentRepo(testDB)
		_, err := r.UpsertPending(ctx, att)
		require.ErrorIs(t, err, context.Canceled)
	})

	t.Run("BUG: should not panic when UpdatedAt is nil", func(t *testing.T) {
		cleanupPayments(t, testDB)
		user := seedOrderUser(t, testDB)
		order := newTestOrder(user.ID, domain.StatusPending, 1000, time.Now().UTC())
		createOrderTest(t, testDB, order)

		att := newPaymentAttempt(t, order.ID)
		att.UpdatedAt = nil
		r := postgres.NewPaymentRepo(testDB)

		require.NotPanics(t, func() {
			_, _ = r.UpsertPending(t.Context(), att)
		}, "UpsertPending must handle nil UpdatedAt gracefully - currently derefs *payAtt.UpdatedAt")
	})

	t.Run("should create distinct rows for distinct idempotency keys", func(t *testing.T) {
		cleanupPayments(t, testDB)
		user := seedOrderUser(t, testDB)
		order1 := newTestOrder(user.ID, domain.StatusPending, 1000, time.Now().UTC())
		order2 := newTestOrder(user.ID, domain.StatusPending, 2000, time.Now().UTC())
		createOrderTest(t, testDB, order1)
		createOrderTest(t, testDB, order2)

		att1 := newPaymentAttempt(t, order1.ID)
		att2 := newPaymentAttempt(t, order2.ID)
		r := postgres.NewPaymentRepo(testDB)

		_, err := r.UpsertPending(t.Context(), att1)
		require.NoError(t, err)
		_, err = r.UpsertPending(t.Context(), att2)
		require.NoError(t, err)

		var count int
		err = testDB.QueryRow(t.Context(), "SELECT COUNT(*) FROM payment_attempts").Scan(&count)
		require.NoError(t, err)
		require.Equal(t, 2, count)
	})
}

func TestPaymentRepo_GetByIdempotencyKey(t *testing.T) {
	t.Run("should return existing attempt", func(t *testing.T) {
		cleanupPayments(t, testDB)
		seeded := seedPaymentAttempt(t, testDB)
		r := postgres.NewPaymentRepo(testDB)

		got, err := r.GetByIdempotencyKey(t.Context(), seeded.IdempotencyKey)
		require.NoError(t, err)
		assertPaymentAttemptEqual(t, seeded, got)
	})

	t.Run("should return ErrPaymentAttemptNotFound when key does not exist", func(t *testing.T) {
		cleanupPayments(t, testDB)
		r := postgres.NewPaymentRepo(testDB)

		_, err := r.GetByIdempotencyKey(t.Context(), uuid.New())
		require.ErrorIs(t, err, domain.ErrPaymentAttemptNotFound)
	})

	t.Run("should return ErrPaymentAttemptNotFound for uuid.Nil", func(t *testing.T) {
		cleanupPayments(t, testDB)
		r := postgres.NewPaymentRepo(testDB)

		_, err := r.GetByIdempotencyKey(t.Context(), uuid.Nil())
		require.ErrorIs(t, err, domain.ErrPaymentAttemptNotFound)
	})

	t.Run("should fail with canceled context", func(t *testing.T) {
		cleanupPayments(t, testDB)
		seeded := seedPaymentAttempt(t, testDB)
		ctx, cancel := context.WithCancel(context.Background())
		cancel()

		r := postgres.NewPaymentRepo(testDB)
		_, err := r.GetByIdempotencyKey(ctx, seeded.IdempotencyKey)
		require.ErrorIs(t, err, context.Canceled)
	})

	t.Run("should map NULL gateway_charge_id and failure_reason to empty string", func(t *testing.T) {
		cleanupPayments(t, testDB)
		seeded := seedPaymentAttempt(t, testDB)
		r := postgres.NewPaymentRepo(testDB)

		got, err := r.GetByIdempotencyKey(t.Context(), seeded.IdempotencyKey)
		require.NoError(t, err)
		require.Equal(t, "", got.GatewayChargeID, "NULL gateway_charge_id must map to empty string")
		require.Equal(t, "", got.FailureReason, "NULL failure_reason must map to empty string")
	})
}

func TestPaymentRepo_GetByOrderID(t *testing.T) {
	t.Run("should return existing attempt", func(t *testing.T) {
		cleanupPayments(t, testDB)
		seeded := seedPaymentAttempt(t, testDB)
		r := postgres.NewPaymentRepo(testDB)

		got, err := r.GetByOrderID(t.Context(), seeded.OrderID)
		require.NoError(t, err)
		assertPaymentAttemptEqual(t, seeded, got)
	})

	t.Run("should return ErrPaymentAttemptNotFound when order has no attempt", func(t *testing.T) {
		cleanupPayments(t, testDB)
		r := postgres.NewPaymentRepo(testDB)

		_, err := r.GetByOrderID(t.Context(), uuid.New())
		require.ErrorIs(t, err, domain.ErrPaymentAttemptNotFound)
	})

	t.Run("should fail with canceled context", func(t *testing.T) {
		cleanupPayments(t, testDB)
		seeded := seedPaymentAttempt(t, testDB)
		ctx, cancel := context.WithCancel(context.Background())
		cancel()

		r := postgres.NewPaymentRepo(testDB)
		_, err := r.GetByOrderID(ctx, seeded.OrderID)
		require.ErrorIs(t, err, context.Canceled)
	})

	t.Run("should return ErrPaymentAttemptNotFound for uuid.Nil", func(t *testing.T) {
		cleanupPayments(t, testDB)
		r := postgres.NewPaymentRepo(testDB)

		_, err := r.GetByOrderID(t.Context(), uuid.Nil())
		require.ErrorIs(t, err, domain.ErrPaymentAttemptNotFound)
	})
}

func TestPaymentRepo_MarkFailed(t *testing.T) {
	t.Run("should mark a pending attempt as failed and return true", func(t *testing.T) {
		cleanupPayments(t, testDB)
		seeded := seedPaymentAttempt(t, testDB)
		r := postgres.NewPaymentRepo(testDB)

		updatedAt := time.Now().UTC().Truncate(time.Microsecond)
		marked, err := r.MarkFailed(t.Context(), seeded.ID, "card declined", updatedAt)
		require.NoError(t, err)
		require.True(t, marked)

		got, err := r.GetByOrderID(t.Context(), seeded.OrderID)
		require.NoError(t, err)
		require.Equal(t, mustPaymentStatus(t, "failed"), got.Status)
		require.Equal(t, "card declined", got.FailureReason)
		require.NotNil(t, got.UpdatedAt)
		require.True(t, got.UpdatedAt.Equal(updatedAt))
	})

	t.Run("should return false for non-existent attempt ID", func(t *testing.T) {
		cleanupPayments(t, testDB)
		r := postgres.NewPaymentRepo(testDB)

		marked, err := r.MarkFailed(t.Context(), uuid.New(), "reason", time.Now().UTC())
		require.NoError(t, err)
		require.False(t, marked)
	})

	t.Run("should accept empty failure reason", func(t *testing.T) {
		cleanupPayments(t, testDB)
		seeded := seedPaymentAttempt(t, testDB)
		r := postgres.NewPaymentRepo(testDB)

		marked, err := r.MarkFailed(t.Context(), seeded.ID, "", time.Now().UTC())
		require.NoError(t, err)
		require.True(t, marked)

		got, err := r.GetByOrderID(t.Context(), seeded.OrderID)
		require.NoError(t, err)
		require.Equal(t, mustPaymentStatus(t, "failed"), got.Status)
		require.Equal(t, "", got.FailureReason)
	})

	t.Run("should fail with canceled context", func(t *testing.T) {
		cleanupPayments(t, testDB)
		seeded := seedPaymentAttempt(t, testDB)
		ctx, cancel := context.WithCancel(context.Background())
		cancel()

		r := postgres.NewPaymentRepo(testDB)
		_, err := r.MarkFailed(ctx, seeded.ID, "reason", time.Now().UTC())
		require.ErrorIs(t, err, context.Canceled)
	})
}

func TestPaymentRepo_MarkSucceeded(t *testing.T) {
	t.Run("should mark a pending attempt as succeeded and return true", func(t *testing.T) {
		cleanupPayments(t, testDB)
		seeded := seedPaymentAttempt(t, testDB)
		r := postgres.NewPaymentRepo(testDB)

		updatedAt := time.Now().UTC().Truncate(time.Microsecond)
		marked, err := r.MarkSucceeded(t.Context(), seeded.ID, "ch_abc123", updatedAt)
		require.NoError(t, err)
		require.True(t, marked)

		got, err := r.GetByOrderID(t.Context(), seeded.OrderID)
		require.NoError(t, err)
		require.Equal(t, mustPaymentStatus(t, "succeeded"), got.Status)
		require.Equal(t, "ch_abc123", got.GatewayChargeID)
		require.NotNil(t, got.UpdatedAt)
		require.True(t, got.UpdatedAt.Equal(updatedAt))
	})

	t.Run("should return false for non-existent attempt ID", func(t *testing.T) {
		cleanupPayments(t, testDB)
		r := postgres.NewPaymentRepo(testDB)

		marked, err := r.MarkSucceeded(t.Context(), uuid.New(), "ch_x", time.Now().UTC())
		require.NoError(t, err)
		require.False(t, marked)
	})

	t.Run("should accept empty charge ID", func(t *testing.T) {
		cleanupPayments(t, testDB)
		seeded := seedPaymentAttempt(t, testDB)
		r := postgres.NewPaymentRepo(testDB)

		marked, err := r.MarkSucceeded(t.Context(), seeded.ID, "", time.Now().UTC())
		require.NoError(t, err)
		require.True(t, marked)

		got, err := r.GetByOrderID(t.Context(), seeded.OrderID)
		require.NoError(t, err)
		require.Equal(t, mustPaymentStatus(t, "succeeded"), got.Status)
		require.Equal(t, "", got.GatewayChargeID)
	})

	t.Run("should fail with canceled context", func(t *testing.T) {
		cleanupPayments(t, testDB)
		seeded := seedPaymentAttempt(t, testDB)
		ctx, cancel := context.WithCancel(context.Background())
		cancel()

		r := postgres.NewPaymentRepo(testDB)
		_, err := r.MarkSucceeded(ctx, seeded.ID, "ch_x", time.Now().UTC())
		require.ErrorIs(t, err, context.Canceled)
	})
}

func TestPaymentRepo_FullFlow(t *testing.T) {
	cleanupPayments(t, testDB)
	user := seedOrderUser(t, testDB)
	order := newTestOrder(user.ID, domain.StatusPending, 1000, time.Now().UTC())
	createOrderTest(t, testDB, order)

	att := newPaymentAttempt(t, order.ID)
	r := postgres.NewPaymentRepo(testDB)

	upserted, err := r.UpsertPending(t.Context(), att)
	require.NoError(t, err)
	require.Equal(t, mustPaymentStatus(t, "pending"), upserted.Status)

	fetched, err := r.GetByIdempotencyKey(t.Context(), att.IdempotencyKey)
	require.NoError(t, err)
	require.Equal(t, upserted.ID, fetched.ID)

	updatedAt := time.Now().UTC().Truncate(time.Microsecond)
	marked, err := r.MarkSucceeded(t.Context(), upserted.ID, "ch_full_flow", updatedAt)
	require.NoError(t, err)
	require.True(t, marked)

	final, err := r.GetByOrderID(t.Context(), order.ID)
	require.NoError(t, err)
	require.Equal(t, mustPaymentStatus(t, "succeeded"), final.Status)
	require.Equal(t, "ch_full_flow", final.GatewayChargeID)
	require.NotNil(t, final.UpdatedAt)
	require.True(t, final.UpdatedAt.Equal(updatedAt))
}

func TestPaymentRepo_ConcurrentUpsert(t *testing.T) {
	cleanupPayments(t, testDB)
	user := seedOrderUser(t, testDB)
	order := newTestOrder(user.ID, domain.StatusPending, 1000, time.Now().UTC())
	createOrderTest(t, testDB, order)

	att := newPaymentAttempt(t, order.ID)
	r := postgres.NewPaymentRepo(testDB)

	const n = 10
	var wg sync.WaitGroup
	errs := make([]error, n)

	for i := 0; i < n; i++ {
		wg.Add(1)
		go func(idx int) {
			defer wg.Done()
			_, errs[idx] = r.UpsertPending(t.Context(), att)
		}(i)
	}
	wg.Wait()

	for i, err := range errs {
		require.NoError(t, err, "goroutine %d failed", i)
	}

	var count int
	err := testDB.QueryRow(t.Context(), "SELECT COUNT(*) FROM payment_attempts WHERE idempotency_key = $1", att.IdempotencyKey).Scan(&count)
	require.NoError(t, err)
	require.Equal(t, 1, count, "concurrent upserts with same idempotency key must produce one row")
}
