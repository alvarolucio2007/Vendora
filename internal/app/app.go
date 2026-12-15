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
type App struct{
	Handler *api.ServerHandler
}
func New(db *pgxpool.Pool,symmetricKey []byte)(*App,error){
	pasetoAuth,err:=paseto.NewPasetoAuthenticator(symmetricKey)
	if err!=nil{
		return nil,err
	}
	hasher:=argon2.NewArgon2Hasher(64*1024,3,2)
	userRepo:=postgres.NewUserRepo(db)
	userService:=service.NewUserService(userRepo,hasher,pasetoAuth)

	orderRepo:=postgres.NewOrderRepo(db)
	orderService:=service.NewOrderService(orderRepo)

	handler:=api.NewServerHandler(*userService,*orderService,pasetoAuth)
	return &App{Handler: handler},nil
}
func GenerateSymmetricKey() ([]byte, error) {
	key := make([]byte, 32)
	_, err := rand.Read(key)
	return key, err
}
