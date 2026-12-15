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
// and order operations to the application services.
type ServerHandler struct {
	userService  service.UserService
	orderService service.OrderService
}

// NewServerHandler creates a handler backed by the supplied user and order
// services.
func NewServerHandler(userService service.UserService, orderService service.OrderService) *ServerHandler {
	return &ServerHandler{userService: userService, orderService: orderService}
}

// AddOrder implements [StrictServerInterface] by creating an order and its
// items from the request body.
//
// Returns a 400 response for an invalid UUID, input, or status, a 409
// response for a conflict, and a 201 response containing the new order ID on
// success. Other service errors produce a 500 response and are also returned
// as Go errors.
func (s *ServerHandler) AddOrder(ctx context.Context, request AddOrderRequestObject) (AddOrderResponseObject, error) {
	orderItems:=make([]service.CreateOrderItemPayload,0,len(request.Body.Items))
	for _,item:=range request.Body.Items{
		productIdUUID,err:=uuid.Parse(item.ProductId)
		if err!=nil{
			return AddOrder400JSONResponse{err.Error()},nil
		}
		orderItem:=service.CreateOrderItemPayload{ProductID: productIdUUID,ProductName: item.ProductName,SKU:item.Sku,Quantity: int32(item.Quantity),UnitPriceCents: int64(item.UnitPriceCents)}
		orderItems = append(orderItems, orderItem)
	}
	userID,err:=uuid.Parse(request.Body.UserId)
	if err!=nil{
			return AddOrder400JSONResponse{err.Error()},nil
	}
	payload:=service.CreateOrderPayload{UserID: userID,Status:request.Body.Status,TotalCents: int64(request.Body.TotalCents),Items:orderItems}
	id,err:=s.orderService.CreateOrder(ctx,payload)
	if err!=nil{
		if errors.Is(err,domain.ErrInvalidInput){
			return AddOrder400JSONResponse{err.Error()},nil
		}
		if errors.Is(err,domain.ErrInvalidStatus){
			return AddOrder400JSONResponse{err.Error()},nil
		}
		if errors.Is(err,domain.ErrConflict){
			return AddOrder409JSONResponse{err.Error()},nil
		}
		return AddOrder500JSONResponse{err.Error()},err
	}
	return AddOrder201JSONResponse(id.String()),nil
}

// DeleteOrder implements [StrictServerInterface] by deleting the order
// identified by the request ID.
//
// Returns a 400 response for an invalid UUID, a 404 response if the service
// returns [domain.ErrNotFound], and a 204 response when deletion succeeds.
// Other service errors, including [domain.ErrOrderNotFound], produce a 500
// response. Errors are represented by response objects rather than returned
// as Go errors.
func (s *ServerHandler) DeleteOrder(ctx context.Context, request DeleteOrderRequestObject) (DeleteOrderResponseObject, error) {
	orderUUID,err:=uuid.Parse(request.Id)
	if err!=nil{
		return DeleteOrder400JSONResponse{err.Error()},nil
	}
	if err:=s.orderService.DeleteOrder(ctx,orderUUID);err!=nil{
		if errors.Is(err,domain.ErrNotFound){
			return DeleteOrder404JSONResponse{err.Error()},nil
		}
		return DeleteOrder500JSONResponse{err.Error()},nil
	}
	return DeleteOrder204Response{},nil
}

// EditOrder implements [StrictServerInterface] by applying the request fields
// to the order identified by its ID.
//
// Returns a 400 response for an invalid UUID or status, a 404 response if
// the service returns [domain.ErrNotFound], and a 204 response on success.
// Other service errors, including [domain.ErrOrderNotFound], produce a 500
// response. Errors are represented by response objects rather than returned
// as Go errors.
func (s *ServerHandler) EditOrder(ctx context.Context, request EditOrderRequestObject) (EditOrderResponseObject, error) {
	orderUUID,err:=uuid.Parse(request.Id)
	if err!=nil{
		return EditOrder400JSONResponse{err.Error()},nil
	}
	cents:=int64(request.Body.TotalCents)
	payload:=service.UpdateOrderPayload{
		ID:orderUUID,
		TotalCents: &cents,
	}
	if request.Body.Status!=""{
		payload.Status=&request.Body.Status
	}
	if request.Body.UserId!=""{
		userID,err:=uuid.Parse(request.Body.UserId)
		if err!=nil{
			return EditOrder400JSONResponse{err.Error()},nil
		}
		payload.UserID=&userID
	}
	if err:=s.orderService.UpdateOrder(ctx,payload);err!=nil{
		if errors.Is(err,domain.ErrNotFound){
			return EditOrder404JSONResponse{err.Error()},nil
		}
		if errors.Is(err,domain.ErrInvalidStatus){
			return EditOrder400JSONResponse{err.Error()},nil
		}
		return EditOrder500JSONResponse{err.Error()},nil
	}
	return EditOrder204Response{},nil
}

// GetOrderByID implements [StrictServerInterface] by returning the order
// identified by the request ID, including its items.
//
// Returns a 400 response for an invalid UUID, a 404 response if the service
// returns [domain.ErrNotFound], and a 200 response containing the order on
// success. Other service errors, including [domain.ErrOrderNotFound], produce
// a 500 response. Errors are represented by response objects rather than
// returned as Go errors.
func (s *ServerHandler) GetOrderByID(ctx context.Context, request GetOrderByIDRequestObject) (GetOrderByIDResponseObject, error) {
	idUUID,err:=uuid.Parse(request.Id)
	if err!=nil{
		return GetOrderByID400JSONResponse{err.Error()},nil
	}
	order,err:=s.orderService.GetOrderByID(ctx,idUUID)
	if err!=nil{
		if errors.Is(err,domain.ErrNotFound){
			return GetOrderByID404JSONResponse{err.Error()},nil
		}
		return GetOrderByID500JSONResponse{err.Error()},nil
	}
	orderItems:=make([]OrderItem,0,len(order.Items))
	for _,item:=range order.Items{
		orderItem:=OrderItem{
			ProductId: item.ProductID.String(),
			ProductName: item.ProductName,
			Quantity: int(item.Quantity),
			Sku: item.SKU,
			UnitPriceCents: int(item.UnitPriceCents),
		}
		orderItems = append(orderItems, orderItem)
	}
	return GetOrderByID200JSONResponse{
		Id:         order.ID.String(),
		CreatedAt:  order.CreatedAt,
		Items:      orderItems,
		Status:     order.Status.String(),
		TotalCents: int(order.TotalCents),
		UserId:     order.UserID.String(),
	},nil
}

// GetOrdersUserId implements [StrictServerInterface] by returning the orders
// associated with the request user ID.
//
// Returns a 400 response for an invalid UUID, a 500 response if the service
// cannot load the orders, and a 200 response containing the orders on
// success. The PostgreSQL service does not load order items in this query, so
// each returned order has an empty item list. Errors are represented by
// response objects rather than returned as Go errors.
func (s *ServerHandler) GetOrdersUserId(ctx context.Context, request GetOrdersUserIdRequestObject) (GetOrdersUserIdResponseObject, error) {
	idUUID, err := uuid.Parse(request.Id)
	if err != nil {
		return GetOrdersUserId400JSONResponse{err.Error()}, nil
	}
	orders, err := s.orderService.GetOrderByUserID(ctx, idUUID)
	if err != nil {
		return GetOrdersUserId500JSONResponse{err.Error()}, nil
	}

	responses := make([]OrderResponse, 0, len(orders))
	for _, order := range orders {
		items := make([]OrderItem, 0, len(order.Items))
		for _, item := range order.Items {
			items = append(items, OrderItem{
				ProductId:      item.ProductID.String(),
				ProductName:    item.ProductName,
				Quantity:       int(item.Quantity),
				Sku:            item.SKU,
				UnitPriceCents: int(item.UnitPriceCents),
			})
		}
		responses = append(responses, OrderResponse{
			Id:         order.ID.String(),
			CreatedAt:  order.CreatedAt,
			Items:      items,
			Status:     order.Status.String(),
			TotalCents: int(order.TotalCents),
			UserId:     order.UserID.String(),
		})
	}
	return GetOrdersUserId200JSONResponse(responses), nil
}


// DeleteUser implements [StrictServerInterface] by deleting the user
// identified by the request ID.
//
// Returns a 400 response for an invalid UUID, a 404 response if the service
// returns [domain.ErrNotFound], a 204 response when deletion succeeds, and a
// 500 response for other service errors. The PostgreSQL repository treats a
// missing user as a successful no-op, so deleting one returns 204. Errors are
// represented by response objects rather than returned as Go errors.
func (s *ServerHandler) DeleteUser(ctx context.Context, request DeleteUserRequestObject) (DeleteUserResponseObject, error) {
	id := request.Id
	idUUID, err := uuid.Parse(id)
	if err != nil {
		return DeleteUser400JSONResponse{}, nil
	}
	if err := s.userService.DeleteUser(ctx, idUUID); err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			return DeleteUser404JSONResponse{err.Error()}, nil
		}
		return DeleteUser500JSONResponse{}, nil
	}
	return DeleteUser204Response{}, nil
}

// EditUser implements [StrictServerInterface] by applying the supplied
// partial update to the user identified by the request ID.
//
// Returns a 400 response for an invalid UUID or invalid CPF/email, a 404
// response if the service returns [domain.ErrNotFound], a 409 response for
// duplicate CPF or email, and a 204 response on success. Other service errors
// produce a 500 response. The PostgreSQL repository does not report a missing
// row from its update query, so an update to a missing user may return 204.
// Errors are represented by response objects rather than returned as Go
// errors.
func (s *ServerHandler) EditUser(ctx context.Context, request EditUserRequestObject) (EditUserResponseObject, error) {
	userIDUUID, err := uuid.Parse(request.Id)
	if err != nil {
		return EditUser400JSONResponse{Error: err.Error()}, nil
	}
	payload := service.UpdateUserPayload{
		ID:       userIDUUID,
		Name:     request.Body.Name,
		CPF:      request.Body.Cpf,
		Email:    (*string)(request.Body.Email),
		Password: request.Body.Password,
	}
	if err := s.userService.UpdateUser(ctx, payload); err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			return EditUser404JSONResponse{err.Error()}, nil
		}
		if errors.Is(err, domain.ErrEmailAlreadyExists) || errors.Is(err, domain.ErrCPFAlreadyExists) {
			return EditUser409JSONResponse{err.Error()}, nil
		}
		if errors.Is(err, domain.ErrInvalidCPF) || errors.Is(err, domain.ErrInvalidEmail) {
			return EditUser400JSONResponse{Error: err.Error()}, nil
		}
		return EditUser500JSONResponse{}, nil
	}
	return EditUser204Response{}, nil
}

// GetUserByID implements [StrictServerInterface] by returning the user
// identified by the request ID.
//
// Returns a 400 response for an invalid UUID, a 404 response if the service
// returns [domain.ErrNotFound], a 500 response for other service errors, and
// a 200 response with the user on success. Errors are represented by response
// objects rather than returned as Go errors.
func (s *ServerHandler) GetUserByID(ctx context.Context, request GetUserByIDRequestObject) (GetUserByIDResponseObject, error) {
	idUUID, err := uuid.Parse(request.Id)
	if err != nil {
		return GetUserByID400JSONResponse{Error: err.Error()}, nil
	}
	user, err := s.userService.GetByID(ctx, idUUID)
	if err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			return GetUserByID404JSONResponse{err.Error()}, nil
		}
		return GetUserByID500JSONResponse{}, nil
	}
	return GetUserByID200JSONResponse{Id: user.ID.String(), Email: user.Email, Cpf: user.CPF, Name: user.Name}, nil
}

// GetUserEmailEmail implements [StrictServerInterface] by returning the user
// matching the request email address.
//
// Returns a 400 response for an invalid email, a 404 response if the service
// returns [domain.ErrNotFound], a 500 response for other service errors, and
// a 200 response with the user on success. Errors are represented by response
// objects rather than returned as Go errors.
func (s *ServerHandler) GetUserEmailEmail(ctx context.Context, request GetUserEmailEmailRequestObject) (GetUserEmailEmailResponseObject, error) {
	user, err := s.userService.GetByEmail(ctx, request.Email)
	if err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			return GetUserEmailEmail404JSONResponse{err.Error()}, nil
		}
		if errors.Is(err, domain.ErrInvalidEmail) {
			return GetUserEmailEmail400JSONResponse{err.Error()}, nil
		}
		return GetUserEmailEmail500JSONResponse{}, nil
	}
	return GetUserEmailEmail200JSONResponse{Id: user.ID.String(), Email: user.Email, Cpf: user.CPF, Name: user.Name}, nil
}

// RegisterUser implements [StrictServerInterface] by creating a user from the
// request body.
//
// Returns a 400 response for invalid CPF or email, a 409 response when the
// email or CPF is already registered, a 500 response for other service
// errors, and a 201 response on success. Service errors are represented by
// response objects rather than returned as Go errors.
func (s *ServerHandler) RegisterUser(ctx context.Context, request RegisterUserRequestObject) (RegisterUserResponseObject, error) {
	payload := service.CreateUserPayload{
		Name:     request.Body.Name,
		Email:    string(request.Body.Email),
		CPF:      request.Body.Cpf,
		Password: request.Body.Password,
	}
	if err := s.userService.CreateNewUser(ctx, payload); err != nil {
		if errors.Is(err, domain.ErrEmailAlreadyExists) || errors.Is(err, domain.ErrCPFAlreadyExists) {
			return RegisterUser409JSONResponse{Error: err.Error()}, nil
		}
		if errors.Is(err, domain.ErrInvalidCPF) || errors.Is(err, domain.ErrInvalidEmail) {
			return RegisterUser400JSONResponse{Error: err.Error()}, nil
		}
		return RegisterUser500JSONResponse{}, nil
	}
	return RegisterUser201JSONResponse("created"), nil
}
