package platform

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	_ "github.com/jackc/pgx/v5/stdlib"
)

const PostgresQueryTimeout time.Duration = 3 * time.Second

// NewConn creates a new postgres connection pool with [*pgxpool.Pool].
//
// Returns an error if parsing the configuration or creating the pool fails, or cannot connect to the database by the addr.
// Returns an error if the [pgxpool.Pool] health ping fails.
func NewConn(addr string, maxOpenConns, maxIdleConns int32, maxIdleTime time.Duration) (*pgxpool.Pool, error) {
	cfg, err := pgxpool.ParseConfig(addr)
	if err != nil {
		return nil, err
	}
	cfg.MaxConns = maxOpenConns
	cfg.MinConns = maxIdleConns
	cfg.MaxConnIdleTime = maxIdleTime

	ctx, cancel := context.WithTimeout(context.Background(), 7*time.Second)
	defer cancel()

	pool, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		return nil, err
	}

	if err := pool.Ping(ctx); err != nil {
		pool.Close()
		return nil, err
	}

	return pool, nil
}
