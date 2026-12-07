package service

import (
	"context"
	"time"
	"uuid"

	"github.com/alvarolucio2007/vendora/internal/domain"
	ports "github.com/alvarolucio2007/vendora/internal/ports/outbound"
)

type UserService struct{
	repo ports.UserRepository
	hasher ports.Hasher
}
type CreateUserPayload struct{
	Name string
	CPF string
	Email string
	Password string
}
func (s *UserService) CreateNewUser(ctx context.Context, payload CreateUserPayload)error{
	cpf,err:=domain.ParseCPF(payload.CPF)
	if err!=nil{
		return err
	}
	email,err:=domain.ParseEmail(payload.Email)
	if err!=nil{
		return err
	}
	user:=domain.User{
		ID: uuid.NewV7(),
		Name: payload.Name,
		CPF:cpf,
		Email: email,
		CreatedAt: time.Now(),
	}
	hash,err:=s.hasher.Hash(payload.Password)
	if err!=nil{
		return err
	}
	user.PasswordHash=[]byte(hash)
	if err:=s.repo.Create(ctx,user);err!=nil{
		return err
	}
	return nil
}

func (s *UserService) GetByEmail(ctx context.Context,email string)(domain.User,error){
	verifiedEmail,err:=domain.ParseEmail(email)
	if err!=nil{
		return domain.User{},err
	}
	user,err:=s.repo.GetByEmail(ctx,verifiedEmail.String())
	if err!=nil{
		return domain.User{},err
	}
	return user,nil
}

func (s *UserService) GetByID(ctx context.Context,id uuid.UUID)(domain.User,error){
	user,err:=s.repo.GetByID(ctx,id)
	if err != nil {
		return domain.User{}, err
	}
	return user,nil
}
