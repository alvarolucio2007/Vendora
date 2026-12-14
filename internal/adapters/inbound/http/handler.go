package api

import (
	"context"
	"errors"
	"uuid"

	"github.com/alvarolucio2007/vendora/internal/domain"
	"github.com/alvarolucio2007/vendora/internal/service"
)

var _ StrictServerInterface = (*ServerHandler)(nil)

type ServerHandler struct {
	userService  service.UserService
	orderService service.OrderService
}
func NewServerHandler(userService service.UserService,orderService service.OrderService)*ServerHandler{
	return &ServerHandler{userService: userService,orderService: orderService}
}
// DeleteUser implements [StrictServerInterface].
func (s *ServerHandler) DeleteUser(ctx context.Context, request DeleteUserRequestObject) (DeleteUserResponseObject, error) {
	id:=request.Id
	idUUID,err:=uuid.Parse(id)
	if err!=nil{
		return DeleteUser400JSONResponse{},nil
	}
	if err:=s.userService.DeleteUser(ctx,idUUID);err!=nil{
		if errors.Is(err,domain.ErrNotFound){
			return DeleteUser404JSONResponse{err.Error()},nil
		}
		return DeleteUser500JSONResponse{},nil
	}
	return DeleteUser204Response{},nil
}

// EditUser implements [StrictServerInterface].
func (s *ServerHandler) EditUser(ctx context.Context, request EditUserRequestObject) (EditUserResponseObject, error) {
	userIDUUID,err:=uuid.Parse(request.Id)
	if err!=nil{
		return EditUser400JSONResponse{Error: err.Error()},nil
	}
	payload:=service.UpdateUserPayload{
		ID:userIDUUID,
		Name: request.Body.Name,
		CPF: request.Body.Cpf,
		Email: (*string)(request.Body.Email),
		Password: request.Body.Password,
	}
	if err:=s.userService.UpdateUser(ctx,payload);err!=nil{
		if errors.Is(err,domain.ErrNotFound){
			return EditUser404JSONResponse{err.Error()},nil
		}
		if errors.Is(err,domain.ErrEmailAlreadyExists)||errors.Is(err,domain.ErrCPFAlreadyExists){
			return EditUser409JSONResponse{err.Error()},nil
		}
		if errors.Is(err,domain.ErrInvalidCPF)||errors.Is(err,domain.ErrInvalidEmail){
			return EditUser400JSONResponse{Error: err.Error()},nil
		}
		return EditUser500JSONResponse{},nil
	}
	return EditUser204Response{},nil
}

// GetUserByID implements [StrictServerInterface].
func (s *ServerHandler) GetUserByID(ctx context.Context, request GetUserByIDRequestObject) (GetUserByIDResponseObject, error) {
	idUUID,err:=uuid.Parse(request.Id)
	if err!=nil{
		return GetUserByID400JSONResponse{Error: err.Error()},nil
	}
	user,err:=s.userService.GetByID(ctx,idUUID)
	if err!=nil{
		if errors.Is(err,domain.ErrNotFound){
			return GetUserByID404JSONResponse{err.Error()},nil
		}
		return GetUserByID500JSONResponse{},nil
	}
	return GetUserByID200JSONResponse{Id: user.ID.String(),Email: user.Email,Cpf: user.CPF,Name: user.Name},nil
}

// GetUserEmailEmail implements [StrictServerInterface].
func (s *ServerHandler) GetUserEmailEmail(ctx context.Context, request GetUserEmailEmailRequestObject) (GetUserEmailEmailResponseObject, error) {
	user,err:=s.userService.GetByEmail(ctx,request.Email)
	if err!=nil{
		if errors.Is(err,domain.ErrNotFound){
			return GetUserEmailEmail404JSONResponse{err.Error()},nil
		}
		if errors.Is(err,domain.ErrInvalidEmail){
			return GetUserEmailEmail400JSONResponse{err.Error()},nil
		}
		return GetUserEmailEmail500JSONResponse{},nil
	}
	return GetUserEmailEmail200JSONResponse{Id: user.ID.String(),Email: user.Email,Cpf: user.CPF,Name: user.Name},nil
}

// RegisterUser implements [StrictServerInterface].
func (s *ServerHandler) RegisterUser(ctx context.Context, request RegisterUserRequestObject) (RegisterUserResponseObject, error) {
	payload:=service.CreateUserPayload{
		Name: request.Body.Name,
		Email: string(request.Body.Email),
		CPF: request.Body.Cpf,
		Password: request.Body.Password,
	}
	if err:=s.userService.CreateNewUser(ctx,payload);err!=nil{
		if errors.Is(err,domain.ErrEmailAlreadyExists)|| errors.Is(err,domain.ErrCPFAlreadyExists){
			return RegisterUser409JSONResponse{Error: err.Error()},nil
		}
		if errors.Is(err,domain.ErrInvalidCPF)||errors.Is(err,domain.ErrInvalidEmail){
			return RegisterUser400JSONResponse{Error: err.Error()},nil
		}
		return RegisterUser500JSONResponse{},nil
	}
	return RegisterUser201JSONResponse("created"),nil
}
