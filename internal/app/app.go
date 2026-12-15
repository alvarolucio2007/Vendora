package app

import (
	"crypto/rand"

	api "github.com/alvarolucio2007/vendora/internal/adapters/inbound/http"
	"github.com/alvarolucio2007/vendora/internal/adapters/outbound/argon2"
	"github.com/alvarolucio2007/vendora/internal/adapters/outbound/paseto"
	"github.com/alvarolucio2007/vendora/internal/adapters/outbound/postgres"
	"github.com/alvarolucio2007/vendora/internal/service"
	"github.com/jackc/pgx/v5/pgxpool"
)

// App wires together the application dependencies and exposes the configured HTTP
// server handler.
type App struct {
	Handler *api.ServerHandler
}

// New initializes the authenticator, password hasher, repositories,
// services, and HTTP handler backed by db and symmetricKey.
//
// It returns an error if initializing the PASETO authenticator fails.
func New(db *pgxpool.Pool, symmetricKey []byte) (*App, error) {
	pasetoAuth, err := paseto.NewPasetoAuthenticator(symmetricKey)
	if err != nil {
		return nil, err
	}
	hasher := argon2.NewArgon2Hasher(64*1024, 3, 2)
	userRepo := postgres.NewUserRepo(db)
	userService := service.NewUserService(userRepo, hasher, pasetoAuth)

	orderRepo := postgres.NewOrderRepo(db)
	orderService := service.NewOrderService(orderRepo)

	handler := api.NewServerHandler(*userService, *orderService, pasetoAuth)
	return &App{Handler: handler}, nil
}

// GenerateSymmetricKey generates a random 32-byte symmetric key for
// token signing and verification.
func GenerateSymmetricKey() ([]byte, error) {
	key := make([]byte, 32)
	_, err := rand.Read(key)
	return key, err
}
