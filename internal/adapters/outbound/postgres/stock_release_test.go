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

func cleanupStockReleases(t *testing.T, pool *pgxpool.Pool) {
	t.Helper()
	t.Cleanup(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_, err := pool.Exec(ctx, "TRUNCATE TABLE stock_releases, payment_attempts, order_items, orders, users RESTART IDENTITY CASCADE")
		require.NoError(t, err)
	})
}

func seedOrderForStockRelease(t *testing.T, pool *pgxpool.Pool) uuid.UUID {
	t.Helper()
	user := seedOrderUser(t, pool)
	order := newTestOrder(user.ID, domain.StatusPending, 1000, time.Now().UTC())
	createOrderTest(t, pool, order)
	return order.ID
}

func TestStockReleaseRepo_InsertIfAbsent(t *testing.T) {
	t.Run("should insert a new release and return true", func(t *testing.T) {
		cleanupStockReleases(t, testDB)
		orderID := seedOrderForStockRelease(t, testDB)
		repo := postgres.NewStockReleaseRepo(testDB)
		productID := uuid.New()
		now := time.Now().UTC().Truncate(time.Microsecond)

		inserted, err := repo.InsertIfAbsent(t.Context(), orderID, productID, now)
		require.NoError(t, err)
		require.True(t, inserted)

		var count int
		err = testDB.QueryRow(t.Context(),
			"SELECT COUNT(*) FROM stock_releases WHERE order_id = $1 AND product_id = $2",
			orderID, productID).Scan(&count)
		require.NoError(t, err)
		require.Equal(t, 1, count)
	})

	t.Run("should return false on duplicate (order_id, product_id)", func(t *testing.T) {
		cleanupStockReleases(t, testDB)
		orderID := seedOrderForStockRelease(t, testDB)
		repo := postgres.NewStockReleaseRepo(testDB)
		productID := uuid.New()
		now := time.Now().UTC().Truncate(time.Microsecond)

		first, err := repo.InsertIfAbsent(t.Context(), orderID, productID, now)
		require.NoError(t, err)
		require.True(t, first)

		second, err := repo.InsertIfAbsent(t.Context(), orderID, productID, now)
		require.NoError(t, err, "ON CONFLICT DO NOTHING must not error on duplicate")
		require.False(t, second, "ON CONFLICT DO NOTHING means 0 rows affected -> false")

		var count int
		err = testDB.QueryRow(t.Context(),
			"SELECT COUNT(*) FROM stock_releases WHERE order_id = $1 AND product_id = $2",
			orderID, productID).Scan(&count)
		require.NoError(t, err)
		require.Equal(t, 1, count, "must still be exactly one row")
	})

	t.Run("should allow same order with different products", func(t *testing.T) {
		cleanupStockReleases(t, testDB)
		orderID := seedOrderForStockRelease(t, testDB)
		repo := postgres.NewStockReleaseRepo(testDB)
		now := time.Now().UTC().Truncate(time.Microsecond)
		p1, p2 := uuid.New(), uuid.New()

		inserted1, err := repo.InsertIfAbsent(t.Context(), orderID, p1, now)
		require.NoError(t, err)
		require.True(t, inserted1)

		inserted2, err := repo.InsertIfAbsent(t.Context(), orderID, p2, now)
		require.NoError(t, err)
		require.True(t, inserted2, "composite PK means different product must not conflict")

		var count int
		err = testDB.QueryRow(t.Context(),
			"SELECT COUNT(*) FROM stock_releases WHERE order_id = $1", orderID).Scan(&count)
		require.NoError(t, err)
		require.Equal(t, 2, count)
	})

	t.Run("should allow different orders with same product", func(t *testing.T) {
		cleanupStockReleases(t, testDB)
		user := seedOrderUser(t, testDB)
		order1 := newTestOrder(user.ID, domain.StatusPending, 1000, time.Now().UTC())
		order2 := newTestOrder(user.ID, domain.StatusPending, 2000, time.Now().UTC())
		createOrderTest(t, testDB, order1)
		createOrderTest(t, testDB, order2)

		repo := postgres.NewStockReleaseRepo(testDB)
		productID := uuid.New()
		now := time.Now().UTC().Truncate(time.Microsecond)

		inserted1, err := repo.InsertIfAbsent(t.Context(), order1.ID, productID, now)
		require.NoError(t, err)
		require.True(t, inserted1)

		inserted2, err := repo.InsertIfAbsent(t.Context(), order2.ID, productID, now)
		require.NoError(t, err)
		require.True(t, inserted2, "different order must not conflict")

		var count int
		err = testDB.QueryRow(t.Context(),
			"SELECT COUNT(*) FROM stock_releases WHERE product_id = $1", productID).Scan(&count)
		require.NoError(t, err)
		require.Equal(t, 2, count)
	})

	t.Run("should preserve created_at", func(t *testing.T) {
		cleanupStockReleases(t, testDB)
		orderID := seedOrderForStockRelease(t, testDB)
		repo := postgres.NewStockReleaseRepo(testDB)
		productID := uuid.New()
		customTime := time.Date(2024, 1, 15, 10, 30, 45, 123456000, time.UTC)

		inserted, err := repo.InsertIfAbsent(t.Context(), orderID, productID, customTime)
		require.NoError(t, err)
		require.True(t, inserted)

		var storedTime time.Time
		err = testDB.QueryRow(t.Context(),
			"SELECT created_at FROM stock_releases WHERE order_id = $1 AND product_id = $2",
			orderID, productID).Scan(&storedTime)
		require.NoError(t, err)
		require.True(t, customTime.Equal(storedTime), "created_at must be stored verbatim")
	})

	t.Run("duplicate with different created_at still returns false and preserves first", func(t *testing.T) {
		cleanupStockReleases(t, testDB)
		orderID := seedOrderForStockRelease(t, testDB)
		repo := postgres.NewStockReleaseRepo(testDB)
		productID := uuid.New()

		t1 := time.Date(2024, 1, 1, 0, 0, 0, 0, time.UTC)
		t2 := time.Date(2025, 6, 15, 12, 30, 0, 0, time.UTC)

		first, err := repo.InsertIfAbsent(t.Context(), orderID, productID, t1)
		require.NoError(t, err)
		require.True(t, first)

		second, err := repo.InsertIfAbsent(t.Context(), orderID, productID, t2)
		require.NoError(t, err)
		require.False(t, second, "PK is (order_id, product_id) - created_at change doesn't avoid conflict")

		var stored time.Time
		err = testDB.QueryRow(t.Context(),
			"SELECT created_at FROM stock_releases WHERE order_id = $1 AND product_id = $2",
			orderID, productID).Scan(&stored)
		require.NoError(t, err)
		require.True(t, t1.Equal(stored), "ON CONFLICT DO NOTHING does not update - first created_at persists")
	})

	t.Run("should fail with canceled context and not insert", func(t *testing.T) {
		cleanupStockReleases(t, testDB)
		orderID := seedOrderForStockRelease(t, testDB)
		repo := postgres.NewStockReleaseRepo(testDB)
		productID := uuid.New()

		ctx, cancel := context.WithCancel(context.Background())
		cancel()

		inserted, err := repo.InsertIfAbsent(ctx, orderID, productID, time.Now().UTC())
		require.ErrorIs(t, err, context.Canceled)
		require.False(t, inserted)

		var count int
		err = testDB.QueryRow(t.Context(),
			"SELECT COUNT(*) FROM stock_releases WHERE order_id = $1 AND product_id = $2",
			orderID, productID).Scan(&count)
		require.NoError(t, err)
		require.Equal(t, 0, count, "canceled context must not persist")
	})

	t.Run("should accept uuid.Nil product_id (no FK to products)", func(t *testing.T) {
		cleanupStockReleases(t, testDB)
		orderID := seedOrderForStockRelease(t, testDB)
		repo := postgres.NewStockReleaseRepo(testDB)

		inserted, err := repo.InsertIfAbsent(t.Context(), orderID, uuid.Nil(), time.Now().UTC())
		require.NoError(t, err, "products live in Mongo - no FK to products table exists")
		require.True(t, inserted)
	})

	t.Run("uuid.Nil order_id: documents FK behavior", func(t *testing.T) {
		cleanupStockReleases(t, testDB)
		_ = seedOrderForStockRelease(t, testDB)
		repo := postgres.NewStockReleaseRepo(testDB)

		inserted, err := repo.InsertIfAbsent(t.Context(), uuid.Nil(), uuid.New(), time.Now().UTC())
		if err != nil {
			require.False(t, inserted)
			t.Logf("FK to orders is active: uuid.Nil order_id rejected (%v)", err)
		} else {
			require.True(t, inserted)
			t.Logf("No FK to orders: uuid.Nil order_id accepted")
		}
	})

	t.Run("zero time.Time: documents driver behavior", func(t *testing.T) {
		cleanupStockReleases(t, testDB)
		orderID := seedOrderForStockRelease(t, testDB)
		repo := postgres.NewStockReleaseRepo(testDB)
		productID := uuid.New()
		var zero time.Time

		inserted, err := repo.InsertIfAbsent(t.Context(), orderID, productID, zero)
		if err != nil {
			t.Logf("zero time.Time rejected by driver: %v", err)
			require.False(t, inserted)
		} else {
			require.True(t, inserted)
			var stored time.Time
			qErr := testDB.QueryRow(t.Context(),
				"SELECT created_at FROM stock_releases WHERE order_id = $1 AND product_id = $2",
				orderID, productID).Scan(&stored)
			require.NoError(t, qErr)
			t.Logf("zero time.Time accepted, stored as %v (year %d)", stored, stored.Year())
		}
	})
}

func TestStockReleaseRepo_InsertIfAbsent_Concurrency(t *testing.T) {
	t.Run("N goroutines same key: exactly one wins", func(t *testing.T) {
		cleanupStockReleases(t, testDB)
		orderID := seedOrderForStockRelease(t, testDB)
		repo := postgres.NewStockReleaseRepo(testDB)
		productID := uuid.New()
		now := time.Now().UTC().Truncate(time.Microsecond)

		const n = 20
		var wg sync.WaitGroup
		results := make([]bool, n)
		errs := make([]error, n)

		for i := range n {
			wg.Add(1)
			go func(idx int) {
				defer wg.Done()
				results[idx], errs[idx] = repo.InsertIfAbsent(t.Context(), orderID, productID, now)
			}(i)
		}
		wg.Wait()

		winners := 0
		for i := range n {
			require.NoError(t, errs[i], "goroutine %d got unexpected error - ON CONFLICT DO NOTHING should prevent unique violation", i)
			if results[i] {
				winners++
			}
		}
		require.Equal(t, 1, winners, "exactly one goroutine must win the insert; rest hit ON CONFLICT DO NOTHING")

		var count int
		err := testDB.QueryRow(t.Context(),
			"SELECT COUNT(*) FROM stock_releases WHERE order_id = $1 AND product_id = $2",
			orderID, productID).Scan(&count)
		require.NoError(t, err)
		require.Equal(t, 1, count)
	})

	t.Run("N goroutines distinct products same order: all succeed", func(t *testing.T) {
		cleanupStockReleases(t, testDB)
		orderID := seedOrderForStockRelease(t, testDB)
		repo := postgres.NewStockReleaseRepo(testDB)
		now := time.Now().UTC().Truncate(time.Microsecond)

		const n = 20
		products := make([]uuid.UUID, n)
		for i := range products {
			products[i] = uuid.New()
		}

		var wg sync.WaitGroup
		results := make([]bool, n)
		errs := make([]error, n)

		for i := range n {
			wg.Add(1)
			go func(idx int) {
				defer wg.Done()
				results[idx], errs[idx] = repo.InsertIfAbsent(t.Context(), orderID, products[idx], now)
			}(i)
		}
		wg.Wait()

		for i := range n {
			require.NoError(t, errs[i], "goroutine %d failed", i)
			require.True(t, results[i], "goroutine %d with unique product should insert", i)
		}

		var count int
		err := testDB.QueryRow(t.Context(),
			"SELECT COUNT(*) FROM stock_releases WHERE order_id = $1", orderID).Scan(&count)
		require.NoError(t, err)
		require.Equal(t, n, count, "all N rows must persist")
	})

	t.Run("N goroutines same product different orders: all succeed", func(t *testing.T) {
		cleanupStockReleases(t, testDB)
		user := seedOrderUser(t, testDB)

		const n = 20
		orderIDs := make([]uuid.UUID, n)
		for i := range n {
			o := newTestOrder(user.ID, domain.StatusPending, int64(1000+i), time.Now().UTC())
			createOrderTest(t, testDB, o)
			orderIDs[i] = o.ID
		}

		repo := postgres.NewStockReleaseRepo(testDB)
		productID := uuid.New()
		now := time.Now().UTC().Truncate(time.Microsecond)

		var wg sync.WaitGroup
		results := make([]bool, n)
		errs := make([]error, n)

		for i := range n {
			wg.Add(1)
			go func(idx int) {
				defer wg.Done()
				results[idx], errs[idx] = repo.InsertIfAbsent(t.Context(), orderIDs[idx], productID, now)
			}(i)
		}
		wg.Wait()

		for i := range n {
			require.NoError(t, errs[i], "goroutine %d failed", i)
			require.True(t, results[i], "goroutine %d with unique order should insert", i)
		}

		var count int
		err := testDB.QueryRow(t.Context(),
			"SELECT COUNT(*) FROM stock_releases WHERE product_id = $1", productID).Scan(&count)
		require.NoError(t, err)
		require.Equal(t, n, count)
	})

	t.Run("mixed: half fight over same key, half over unique keys", func(t *testing.T) {
		cleanupStockReleases(t, testDB)
		orderID := seedOrderForStockRelease(t, testDB)
		repo := postgres.NewStockReleaseRepo(testDB)
		contestedProduct := uuid.New()
		now := time.Now().UTC().Truncate(time.Microsecond)

		const contested = 10
		const unique = 10

		uniqueProducts := make([]uuid.UUID, unique)
		for i := range uniqueProducts {
			uniqueProducts[i] = uuid.New()
		}

		var wg sync.WaitGroup
		contestedResults := make([]bool, contested)
		contestedErrs := make([]error, contested)
		uniqueResults := make([]bool, unique)
		uniqueErrs := make([]error, unique)

		for i := range contested {
			wg.Add(1)
			go func(idx int) {
				defer wg.Done()
				contestedResults[idx], contestedErrs[idx] = repo.InsertIfAbsent(t.Context(), orderID, contestedProduct, now)
			}(i)
		}
		for i := range unique {
			wg.Add(1)
			go func(idx int) {
				defer wg.Done()
				uniqueResults[idx], uniqueErrs[idx] = repo.InsertIfAbsent(t.Context(), orderID, uniqueProducts[idx], now)
			}(i)
		}
		wg.Wait()

		contestedWinners := 0
		for i := range contested {
			require.NoError(t, contestedErrs[i])
			if contestedResults[i] {
				contestedWinners++
			}
		}
		require.Equal(t, 1, contestedWinners, "exactly one winner on contested key")

		for i := range unique {
			require.NoError(t, uniqueErrs[i])
			require.True(t, uniqueResults[i], "unique key %d should insert", i)
		}

		var count int
		err := testDB.QueryRow(t.Context(),
			"SELECT COUNT(*) FROM stock_releases WHERE order_id = $1", orderID).Scan(&count)
		require.NoError(t, err)
		require.Equal(t, 1+unique, count, "1 contested winner + N unique rows")
	})

	t.Run("sequential duplicates: second and third return false", func(t *testing.T) {
		cleanupStockReleases(t, testDB)
		orderID := seedOrderForStockRelease(t, testDB)
		repo := postgres.NewStockReleaseRepo(testDB)
		productID := uuid.New()
		now := time.Now().UTC().Truncate(time.Microsecond)

		first, err := repo.InsertIfAbsent(t.Context(), orderID, productID, now)
		require.NoError(t, err)
		require.True(t, first)

		second, err := repo.InsertIfAbsent(t.Context(), orderID, productID, now)
		require.NoError(t, err)
		require.False(t, second)

		third, err := repo.InsertIfAbsent(t.Context(), orderID, productID, now)
		require.NoError(t, err)
		require.False(t, third, "repeated attempts stay false - idempotent forever")
	})
}
