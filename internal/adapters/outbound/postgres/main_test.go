package postgres_test

import (
	"context"
	"log"
	"os"
	"testing"
	"time"

	"github.com/golang-migrate/migrate/v4"
	_ "github.com/golang-migrate/migrate/v4/database/postgres"
	_ "github.com/golang-migrate/migrate/v4/source/file"
	"github.com/jackc/pgx/v5/pgxpool"
	_ "github.com/jackc/pgx/v5/stdlib"
	"github.com/testcontainers/testcontainers-go"
	"github.com/testcontainers/testcontainers-go/modules/postgres"
	"github.com/testcontainers/testcontainers-go/wait"
)

var (
	testDB *pgxpool.Pool
)

func TestMain(m *testing.M) {
	ctx := context.Background()
	var testContainer *postgres.PostgresContainer
	var err error
	testDB, testContainer, err = setupTestDB(ctx)
	if err != nil {
		log.Fatalf("unable to create DB and testcontainers %v", err)
	}
	if testDB == nil {
		log.Fatalf("testDB is nil")
	}
	if testContainer == nil {
		log.Fatalf("testDB is nil")
	}

	code := m.Run()
	if err := testContainer.Terminate(ctx); err != nil {
		log.Printf("failed to terminate container: %v", err)
	}
	testDB.Close()
	os.Exit(code)
}

func setupTestDB(ctx context.Context) (*pgxpool.Pool, *postgres.PostgresContainer, error) {
	pgContainer, err := postgres.Run(ctx,
		"postgres:19-alpine3.24",
		postgres.WithDatabase("vendora"),
		postgres.WithUsername("admin"),
		postgres.WithPassword("root"),
		testcontainers.WithWaitStrategy(
			wait.ForLog("database system is ready to accept connections").
				WithOccurrence(2).
				WithStartupTimeout(30*time.Second),
		),
	)
	if err != nil {
		return nil, nil, err
	}
	connStr, _ := pgContainer.ConnectionString(ctx, "sslmode=disable")
	db, err := pgxpool.New(ctx, connStr)
	if err != nil {
		return nil, nil, err
	}
	if err := runMigrations(connStr); err != nil {
		return nil, nil, err
	}
	return db, pgContainer, nil
}

func runMigrations(connStr string) error {
	m, err := migrate.New("file:./../../../../database/migrations/", connStr)
	if err != nil {
		return err
	}
	return m.Up()
}
