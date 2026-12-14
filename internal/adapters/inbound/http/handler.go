package api

import (
	"context"
	"errors"
	"uuid"

	"github.com/alvarolucio2007/vendora/internal/domain"
	"github.com/alvarolucio2007/vendora/internal/service"
)

var _ StrictServerInterface = (*ServerHandler)(nil)

// ServerHandler implements the generated strict HTTP API by delegating user
// operations to the application services.
type ServerHandler struct {
	userService  service.UserService
	orderService service.OrderService
}

// NewServerHandler creates a handler backed by the supplied user and order
// services.
func NewServerHandler(userService service.UserService,orderService service.OrderService)*ServerHandler{
	return &ServerHandler{userService: userService,orderService: orderService}
}

// DeleteUser implements [StrictServerInterface] by deleting the user
// identified by the request ID.
//
// Returns a 400 response for an invalid UUID, a 404 response when the user
// does not exist, a 500 response for other service errors, and a 204 response
// on success. Service errors are represented by response objects rather than
// returned as Go errors.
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

// EditUser implements [StrictServerInterface] by applying the supplied
// partial update to the user identified by the request ID.
//
// Returns a 400 response for an invalid UUID or invalid CPF/email, a 404
// response when the user does not exist, a 409 response for duplicate CPF or
// email, a 500 response for other service errors, and a 204 response on
// success. Service errors are represented by response objects rather than
// returned as Go errors.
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

// GetUserByID implements [StrictServerInterface] by returning the user
// identified by the request ID.
//
// Returns a 400 response for an invalid UUID, a 404 response when the user
// does not exist, a 500 response for other service errors, and a 200 response
// with the user on success. Service errors are represented by response
// objects rather than returned as Go errors.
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

// GetUserEmailEmail implements [StrictServerInterface] by returning the user
// matching the request email address.
//
// Returns a 400 response for an invalid email, a 404 response when no user
// matches, a 500 response for other service errors, and a 200 response with
// the user on success. Service errors are represented by response objects
// rather than returned as Go errors.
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

// RegisterUser implements [StrictServerInterface] by creating a user from the
// request body.
//
// Returns a 400 response for invalid CPF or email, a 409 response when the
// email or CPF is already registered, a 500 response for other service
// errors, and a 201 response on success. Service errors are represented by
// response objects rather than returned as Go errors.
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
