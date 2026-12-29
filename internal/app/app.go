package app

import (
	"crypto/rand"
	"errors"
	"fmt"
	"os"

	api "github.com/alvarolucio2007/vendora/internal/adapters/inbound/http"
	"github.com/alvarolucio2007/vendora/internal/adapters/outbound/argon2"
	"github.com/alvarolucio2007/vendora/internal/adapters/outbound/paseto"
	"github.com/alvarolucio2007/vendora/internal/adapters/outbound/postgres"
	"github.com/chenmingyong0423/go-mongox"
	"github.com/nats-io/nats.go/jetstream"

	IMongo "github.com/alvarolucio2007/vendora/internal/adapters/outbound/mongo"
	INats "github.com/alvarolucio2007/vendora/internal/adapters/outbound/nats"
	"github.com/alvarolucio2007/vendora/internal/service"
	"github.com/jackc/pgx/v5/pgxpool"
	"go.mongodb.org/mongo-driver/mongo"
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
func New(db *pgxpool.Pool, coll *mongo.Collection, js jetstream.JetStream, symmetricKey []byte) (*App, error) {
	pasetoAuth, err := paseto.NewPasetoAuthenticator(symmetricKey)
	if err != nil {
		return nil, err
	}
	hasher := argon2.NewArgon2Hasher(64*1024, 3, 2)
	userRepo := postgres.NewUserRepo(db)
	userService := service.NewUserService(userRepo, hasher, pasetoAuth)

	orderRepo := postgres.NewOrderRepo(db)
	orderJetStream := INats.NewPublisher(js)
	orderService := service.NewOrderService(orderRepo, orderJetStream)

	mongoxConn := mongox.NewCollection[IMongo.ProductDocument](coll)
	productRepo := IMongo.NewProductRepo(mongoxConn)
	productService := service.NewProductService(productRepo)
	handler := api.NewServerHandler(*userService, *orderService, *productService, pasetoAuth)
	return &App{Handler: handler}, nil
}

// GenerateSymmetricKey generates a random 32-byte symmetric key for
// token signing and verification.
func GenerateSymmetricKey() ([]byte, error) {
	key := make([]byte, 32)
	_, err := rand.Read(key)
	return key, err
}
func LoadEnvOptional(path string) error {
	if _, err := os.Stat(path); err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil
		}
		return fmt.Errorf("stat %s: %w", path, err)
	}
	if err := LoadEnv(path); err != nil && !errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("load %s: %w", path, err)
	}
	return nil
}
