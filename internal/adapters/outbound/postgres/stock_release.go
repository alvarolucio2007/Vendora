package postgres

import (
	"context"
	"time"
	"uuid"

	"github.com/alvarolucio2007/vendora/internal/adapters/outbound/postgres/postgresdb"
	"github.com/alvarolucio2007/vendora/internal/platform"
	ports "github.com/alvarolucio2007/vendora/internal/ports/outbound"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"
)

var _ ports.StockReleaseRepository = (*StockReleaseRepo)(nil)

// StockReleaseRepo is the PostgreSQL outbound adapter implementing
// [ports.StockReleaseRepository].
type StockReleaseRepo struct {
	pool    *pgxpool.Pool
	queries *postgresdb.Queries
}

// NewStockReleaseRepo constructs a [StockReleaseRepo] backed by pool and an
// initialized sqlc query runner.
func NewStockReleaseRepo(pool *pgxpool.Pool) *StockReleaseRepo {
	return &StockReleaseRepo{
		pool:    pool,
		queries: postgresdb.New(pool),
	}
}

// InsertIfAbsent implements [ports.StockReleaseRepository].
//
// InsertIfAbsent records a stock release marker for (orderID, productID) in
// PostgreSQL within [platform.PostgresQueryTimeout].
//
// Returns true, nil if a row was inserted, false, nil if a marker already
// exists, or the underlying database error.
func (s *StockReleaseRepo) InsertIfAbsent(ctx context.Context, orderID uuid.UUID, productID uuid.UUID, createdAt time.Time) (bool, error) {
	ctx, cancel := context.WithTimeout(ctx, platform.PostgresQueryTimeout)
	defer cancel()
	params := postgresdb.InsertStockReleaseParams{
		OrderID:   orderID,
		ProductID: productID,
		CreatedAt: pgtype.Timestamptz{
			Time:             createdAt,
			InfinityModifier: 0,
			Valid:            true,
		},
	}
	res, err := s.queries.InsertStockRelease(ctx, params)
	if err != nil {
		return false, err
	}
	return res > 0, nil
}
