// Package platform contains infrastructure helpers shared by application
// adapters.
package platform

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	_ "github.com/jackc/pgx/v5/stdlib"
)

// PostgresQueryTimeout is the maximum duration allowed for a PostgreSQL query
// issued through the repository adapters.
const PostgresQueryTimeout time.Duration = 3 * time.Second

// NewConn creates and health-checks a PostgreSQL connection pool.
//
// addr is a PostgreSQL connection string. maxOpenConns, maxIdleConns, and
// maxIdleTime configure the pool's maximum connections, minimum connections,
// and maximum idle connection lifetime.
//
// Returns an error if the configuration is invalid, the pool cannot be
// created, or the database health check fails. The pool is closed if the
// health check fails.
func NewPostgresConn(addr string, maxOpenConns, maxIdleConns int32, maxIdleTime time.Duration) (*pgxpool.Pool, error) {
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
