package api

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"uuid"

	"github.com/alvarolucio2007/vendora/internal/adapters/inbound/http/oapi"
	"github.com/alvarolucio2007/vendora/internal/domain"
	ports "github.com/alvarolucio2007/vendora/internal/ports/outbound"
	"github.com/alvarolucio2007/vendora/internal/service"
	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/codes"
)

var _ oapi.StrictServerInterface = (*ServerHandler)(nil)
var tracer = otel.Tracer("vendora/internal/inbound/http")

// ServerHandler implements the generated strict HTTP API by delegating user
// and order operations to the application services.
type ServerHandler struct {
	userService    service.UserService
	orderService   service.OrderService
	productService service.ProductService
	authenticator  ports.Authenticator
}

// NewServerHandler creates a handler backed by the supplied user service,
// order service, and authenticator.
func NewServerHandler(userService service.UserService, orderService service.OrderService, productService service.ProductService, authenticator ports.Authenticator) *ServerHandler {
	return &ServerHandler{userService: userService, orderService: orderService, authenticator: authenticator, productService: productService}
}

// AddProduct implements [oapi.StrictServerInterface].
func (s *ServerHandler) AddProduct(ctx context.Context, request oapi.AddProductRequestObject) (oapi.AddProductResponseObject, error) {
	ctx, span := tracer.Start(ctx, "ServerHandler.AddProduct")
	defer span.End()
	payload := service.CreateProductPayload{
		Name:         request.Body.Name,
		Description:  request.Body.Description,
		PriceInCents: int64(request.Body.PriceInCents),
		Category:     request.Body.Category,
		Stock:        int64(request.Body.Stock),
	}
	if request.Body.Specs != nil {
		payload.Specs = *request.Body.Specs
	}
	uuid, err := s.productService.CreateProduct(ctx, payload)
	if err != nil {
		if errors.Is(err, domain.ErrInvalidProduct) {
			return oapi.AddProduct400JSONResponse{Error: err.Error()}, nil
		}
		if errors.Is(err, domain.ErrProductAlreadyExists) {
			return oapi.AddProduct409JSONResponse{Error: err.Error()}, nil
		}
		span.RecordError(err)
		span.SetStatus(codes.Error, err.Error())
		return oapi.AddProduct500JSONResponse{Error: err.Error()}, nil
	}
	return oapi.AddProduct201JSONResponse(uuid.String()), nil
}

// DeleteProduct implements [oapi.StrictServerInterface].
func (s *ServerHandler) DeleteProduct(ctx context.Context, request oapi.DeleteProductRequestObject) (oapi.DeleteProductResponseObject, error) {
	ctx, span := tracer.Start(ctx, "ServerHandler.DeleteProduct")
	defer span.End()
	uuid, err := uuid.Parse(request.Id)
	if err != nil {
		return oapi.DeleteProduct400JSONResponse{Error: err.Error()}, nil
	}
	if err := s.productService.Delete(ctx, uuid); err != nil {
		if errors.Is(err, domain.ErrProductNotFound) {
			return oapi.DeleteProduct404JSONResponse{Error: err.Error()}, nil
		}
		span.RecordError(err)
		span.SetStatus(codes.Error, err.Error())
		return oapi.DeleteProduct500JSONResponse{Error: err.Error()}, nil
	}
	return oapi.DeleteProduct204Response{}, nil
}

// EditProduct implements [oapi.StrictServerInterface].
func (s *ServerHandler) EditProduct(ctx context.Context, request oapi.EditProductRequestObject) (oapi.EditProductResponseObject, error) {
	ctx, span := tracer.Start(ctx, "ServerHandler.EditProduct")
	defer span.End()
	uuid, err := uuid.Parse(request.Id)
	if err != nil {
		return oapi.EditProduct400JSONResponse{Error: err.Error()}, nil
	}
	payload := service.UpdateProductPayload{
		ID:          uuid,
		Name:        request.Body.Name,
		Description: request.Body.Description,
		Category:    request.Body.Category,
		Specs:       request.Body.Specs,
		Version:     int64(request.Body.Version),
	}
	if request.Body.PriceInCents != nil {
		price := int64(*request.Body.PriceInCents)
		payload.PriceInCents = &price
	}
	if request.Body.Stock != nil {
		stock := int64(*request.Body.Stock)
		payload.Stock = &stock
	}
	product, err := s.productService.Update(ctx, payload)
	if err != nil {
		if errors.Is(err, domain.ErrInvalidProduct) {
			return oapi.EditProduct400JSONResponse{Error: err.Error()}, nil
		}
		if errors.Is(err, domain.ErrProductNotFound) {
			return oapi.EditProduct404JSONResponse{Error: err.Error()}, nil
		}
		if errors.Is(err, domain.ErrProductVersionConflict) {
			return oapi.EditProduct409JSONResponse{Error: err.Error()}, nil
		}
		span.RecordError(err)
		span.SetStatus(codes.Error, err.Error())
		return oapi.EditProduct500JSONResponse{Error: err.Error()}, nil
	}
	return oapi.EditProduct200JSONResponse{
		Category:     product.Category,
		CreatedAt:    product.CreatedAt,
		Description:  product.Description,
		Id:           product.ID.String(),
		Name:         product.Name,
		PriceInCents: int(product.PriceInCents),
		Specs:        product.Specs,
		Stock:        int(product.Stock),
		UpdatedAt:    product.UpdatedAt,
		Version:      int(product.Version),
	}, nil
}

func (s *ServerHandler) ListProducts(ctx context.Context, request oapi.ListProductsRequestObject) (oapi.ListProductsResponseObject, error) {
	ctx, span := tracer.Start(ctx, "ServerHandler.ListProducts")
	defer span.End()
	limit := int64(10)
	if request.Params.Limit != nil {
		limit = int64(*request.Params.Limit)
	}
	offset := int64(0)
	if request.Params.Offset != nil {
		offset = int64(*request.Params.Offset)
	}
	products, err := s.productService.ListAll(ctx, limit, offset)
	if err != nil {
		if errors.Is(err, domain.ErrInvalidInput) {
			return oapi.ListProducts400JSONResponse{Error: err.Error()}, nil
		}
		span.RecordError(err)
		span.SetStatus(codes.Error, err.Error())
		return oapi.ListProducts500JSONResponse{Error: err.Error()}, nil
	}
	resp := make(oapi.ListProducts200JSONResponse, 0, len(products))
	for _, p := range products {
		response := oapi.Product{
			Category:     p.Category,
			CreatedAt:    p.CreatedAt,
			Description:  p.Description,
			Id:           p.ID.String(),
			Name:         p.Name,
			PriceInCents: int(p.PriceInCents),
			Specs:        p.Specs,
			Stock:        int(p.Stock),
			UpdatedAt:    p.UpdatedAt,
			Version:      int(p.Version),
		}
		resp = append(resp, response)
	}
	return resp, nil
}

func (s *ServerHandler) ListProductsByName(ctx context.Context, request oapi.ListProductsByNameRequestObject) (oapi.ListProductsByNameResponseObject, error) {
	ctx, span := tracer.Start(ctx, "ServerHandler.ListProductsByName")
	defer span.End()
	products, err := s.productService.ListByName(ctx, request.Params.Name)
	if err != nil {
		if errors.Is(err, domain.ErrInvalidInput) {
			return oapi.ListProductsByName400JSONResponse{Error: err.Error()}, nil
		}
		span.RecordError(err)
		span.SetStatus(codes.Error, err.Error())
		return oapi.ListProductsByName500JSONResponse{Error: err.Error()}, nil
	}
	resp := make(oapi.ListProductsByName200JSONResponse, 0, len(products))
	for _, p := range products {
		response := oapi.Product{
			Category:     p.Category,
			CreatedAt:    p.CreatedAt,
			Description:  p.Description,
			Id:           p.ID.String(),
			Name:         p.Name,
			PriceInCents: int(p.PriceInCents),
			Specs:        p.Specs,
			Stock:        int(p.Stock),
			UpdatedAt:    p.UpdatedAt,
			Version:      int(p.Version),
		}
		resp = append(resp, response)
	}
	return resp, nil
}

func (s *ServerHandler) GetProductByID(ctx context.Context, request oapi.GetProductByIDRequestObject) (oapi.GetProductByIDResponseObject, error) {
	ctx, span := tracer.Start(ctx, "ServerHandler.GetProductByID")
	defer span.End()
	id, err := uuid.Parse(request.Id)
	if err != nil {
		return oapi.GetProductByID400JSONResponse{Error: err.Error()}, nil
	}
	product, err := s.productService.ReadByID(ctx, id)
	if err != nil {
		if errors.Is(err, domain.ErrProductNotFound) {
			return oapi.GetProductByID404JSONResponse{Error: err.Error()}, nil
		}
		span.RecordError(err)
		span.SetStatus(codes.Error, err.Error())
		return oapi.GetProductByID500JSONResponse{Error: err.Error()}, nil
	}
	response := oapi.Product{
		Category:     product.Category,
		CreatedAt:    product.CreatedAt,
		Description:  product.Description,
		Id:           product.ID.String(),
		Name:         product.Name,
		PriceInCents: int(product.PriceInCents),
		Specs:        product.Specs,
		Stock:        int(product.Stock),
		UpdatedAt:    product.UpdatedAt,
		Version:      int(product.Version),
	}
	return oapi.GetProductByID200JSONResponse(response), nil
}

// AddOrder implements [StrictServerInterface] by creating an order and its
// items from the request body.
//
// Returns a 400 response for an invalid UUID, input, or status, a 409
// response for a conflict, and a 201 response containing the new order ID on
// success. Other service errors produce a 500 response and are also returned
// as Go errors.
func (s *ServerHandler) AddOrder(ctx context.Context, request oapi.AddOrderRequestObject) (oapi.AddOrderResponseObject, error) {
	ctx, span := tracer.Start(ctx, "ServerHandler.AddOrder")
	defer span.End()
	orderItems := make([]service.CreateOrderItemPayload, 0, len(request.Body.Items))
	for _, item := range request.Body.Items {
		productIdUUID, err := uuid.Parse(item.ProductId)
		if err != nil {
			return oapi.AddOrder400JSONResponse{Error: err.Error()}, nil
		}
		orderItem := service.CreateOrderItemPayload{
			ProductID:      productIdUUID,
			ProductName:    item.ProductName,
			SKU:            item.Sku,
			Quantity:       int32(item.Quantity),
			UnitPriceCents: int64(item.UnitPriceCents),
		}
		orderItems = append(orderItems, orderItem)
	}
	userID, err := uuid.Parse(request.Body.UserId)
	if err != nil {
		return oapi.AddOrder400JSONResponse{Error: err.Error()}, nil
	}
	payload := service.CreateOrderPayload{
		UserID:     userID,
		Status:     request.Body.Status,
		TotalCents: int64(request.Body.TotalCents),
		Items:      orderItems,
	}
	id, err := s.orderService.CreateOrder(ctx, payload)
	if err != nil {
		if errors.Is(err, domain.ErrInvalidInput) {
			return oapi.AddOrder400JSONResponse{Error: err.Error()}, nil
		}
		if errors.Is(err, domain.ErrInvalidStatus) {
			return oapi.AddOrder400JSONResponse{Error: err.Error()}, nil
		}
		if errors.Is(err, domain.ErrConflict) {
			return oapi.AddOrder409JSONResponse{Error: err.Error()}, nil
		}
		span.RecordError(err)
		span.SetStatus(codes.Error, err.Error())
		return oapi.AddOrder500JSONResponse{Error: err.Error()}, err
	}
	return oapi.AddOrder202JSONResponse{OrderId: id.String(), Status: "pending"}, nil
}

// DeleteOrder implements [StrictServerInterface] by deleting the order
// identified by the request ID.
//
// Returns a 400 response for an invalid UUID, a 404 response if the service
// returns [domain.ErrNotFound], and a 204 response when deletion succeeds.
// Other service errors, including [domain.ErrOrderNotFound], produce a 500
// response. Errors are represented by response objects rather than returned
// as Go errors.
func (s *ServerHandler) DeleteOrder(ctx context.Context, request oapi.DeleteOrderRequestObject) (oapi.DeleteOrderResponseObject, error) {
	ctx, span := tracer.Start(ctx, "ServerHandler.DeleteOrder")
	defer span.End()
	orderUUID, err := uuid.Parse(request.Id)
	if err != nil {
		return oapi.DeleteOrder400JSONResponse{Error: err.Error()}, nil
	}
	if err := s.orderService.DeleteOrder(ctx, orderUUID); err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			return oapi.DeleteOrder404JSONResponse{Error: err.Error()}, nil
		}
		span.RecordError(err)
		span.SetStatus(codes.Error, err.Error())
		return oapi.DeleteOrder500JSONResponse{Error: err.Error()}, nil
	}
	return oapi.DeleteOrder204Response{}, nil
}

// EditOrder implements [StrictServerInterface] by applying the request fields
// to the order identified by its ID.
//
// Returns a 400 response for an invalid UUID or status, a 404 response if
// the service returns [domain.ErrNotFound], and a 204 response on success.
// Other service errors, including [domain.ErrOrderNotFound], produce a 500
// response. Errors are represented by response objects rather than returned
// as Go errors.
func (s *ServerHandler) EditOrder(ctx context.Context, request oapi.EditOrderRequestObject) (oapi.EditOrderResponseObject, error) {
	ctx, span := tracer.Start(ctx, "ServerHandler.EditOrder")
	defer span.End()
	orderUUID, err := uuid.Parse(request.Id)
	if err != nil {
		return oapi.EditOrder400JSONResponse{Error: err.Error()}, nil
	}

	payload := service.UpdateOrderPayload{ID: orderUUID}

	if request.Body.TotalCents != nil {
		cents := int64(*request.Body.TotalCents)
		payload.TotalCents = &cents
	}

	if request.Body.Status != nil && *request.Body.Status != "" {
		payload.Status = request.Body.Status
	}

	if request.Body.UserId != nil && *request.Body.UserId != "" {
		userID, err := uuid.Parse(*request.Body.UserId)
		if err != nil {
			return oapi.EditOrder400JSONResponse{Error: err.Error()}, nil
		}
		payload.UserID = &userID
	}

	if err := s.orderService.UpdateOrder(ctx, payload); err != nil {
		if errors.Is(err, domain.ErrInvalidStatus) {
			return oapi.EditOrder400JSONResponse{Error: err.Error()}, nil
		}
		if errors.Is(err, domain.ErrOrderNotFound) || errors.Is(err, domain.ErrNotFound) {
			return oapi.EditOrder404JSONResponse{Error: err.Error()}, nil
		}
		span.RecordError(err)
		span.SetStatus(codes.Error, err.Error())
		return oapi.EditOrder500JSONResponse{Error: err.Error()}, nil
	}
	return oapi.EditOrder204Response{}, nil
}

// GetOrderByID implements [StrictServerInterface] by returning the order
// identified by the request ID, including its items.
//
// Returns a 400 response for an invalid UUID, a 404 response if the service
// returns [domain.ErrNotFound], and a 200 response containing the order on
// success. Other service errors, including [domain.ErrOrderNotFound], produce
// a 500 response. Errors are represented by response objects rather than
// returned as Go errors.
func (s *ServerHandler) GetOrderByID(ctx context.Context, request oapi.GetOrderByIDRequestObject) (oapi.GetOrderByIDResponseObject, error) {
	ctx, span := tracer.Start(ctx, "ServerHandler.GetOrderByID")
	defer span.End()
	idUUID, err := uuid.Parse(request.Id)
	if err != nil {
		return oapi.GetOrderByID400JSONResponse{Error: err.Error()}, nil
	}
	order, err := s.orderService.GetOrderByID(ctx, idUUID)
	if err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			return oapi.GetOrderByID404JSONResponse{Error: err.Error()}, nil
		}
		span.RecordError(err)
		span.SetStatus(codes.Error, err.Error())
		return oapi.GetOrderByID500JSONResponse{Error: err.Error()}, nil
	}
	orderItems := make([]oapi.OrderItem, 0, len(order.Items))
	for _, item := range order.Items {
		orderItem := oapi.OrderItem{
			ProductId:      item.ProductID.String(),
			ProductName:    item.ProductName,
			Quantity:       int(item.Quantity),
			Sku:            item.SKU,
			UnitPriceCents: int(item.UnitPriceCents),
		}
		orderItems = append(orderItems, orderItem)
	}
	return oapi.GetOrderByID200JSONResponse{
		Id:         order.ID.String(),
		CreatedAt:  order.CreatedAt,
		Items:      orderItems,
		Status:     order.Status.String(),
		TotalCents: int(order.TotalCents),
		UserId:     order.UserID.String(),
	}, nil
}

// GetOrdersUserId implements [StrictServerInterface] by returning the orders
// associated with the request user ID.
//
// Returns a 400 response for an invalid UUID, a 500 response if the service
// cannot load the orders, and a 200 response containing the orders on
// success. The PostgreSQL service does not load order items in this query, so
// each returned order has an empty item list. Errors are represented by
// response objects rather than returned as Go errors.
func (s *ServerHandler) GetOrdersUserId(ctx context.Context, request oapi.GetOrdersUserIdRequestObject) (oapi.GetOrdersUserIdResponseObject, error) {
	ctx, span := tracer.Start(ctx, "ServerHandler.GetOrdersUserId")
	defer span.End()
	idUUID, err := uuid.Parse(request.Id)
	if err != nil {
		return oapi.GetOrdersUserId400JSONResponse{Error: err.Error()}, nil
	}
	orders, err := s.orderService.GetOrderByUserID(ctx, idUUID)
	if err != nil {
		span.RecordError(err)
		span.SetStatus(codes.Error, err.Error())
		return oapi.GetOrdersUserId500JSONResponse{Error: err.Error()}, nil
	}

	responses := make([]oapi.OrderResponse, 0, len(orders))
	for _, order := range orders {
		items := make([]oapi.OrderItem, 0, len(order.Items))
		for _, item := range order.Items {
			items = append(items, oapi.OrderItem{
				ProductId:      item.ProductID.String(),
				ProductName:    item.ProductName,
				Quantity:       int(item.Quantity),
				Sku:            item.SKU,
				UnitPriceCents: int(item.UnitPriceCents),
			})
		}
		responses = append(responses, oapi.OrderResponse{
			Id:         order.ID.String(),
			CreatedAt:  order.CreatedAt,
			Items:      items,
			Status:     order.Status.String(),
			TotalCents: int(order.TotalCents),
			UserId:     order.UserID.String(),
		})
	}
	return oapi.GetOrdersUserId200JSONResponse(responses), nil
}

// DeleteUser implements [oapi.StrictServerInterface] by deleting the user
// identified by the request ID.
//
// Returns a 400 response for an invalid UUID, a 404 response if the service
// returns [domain.ErrNotFound], a 204 response when deletion succeeds, and a
// 500 response for other service errors. The PostgreSQL repository treats a
// missing user as a successful no-op, so deleting one returns 204. Errors are
// represented by response objects rather than returned as Go errors.
func (s *ServerHandler) DeleteUser(ctx context.Context, request oapi.DeleteUserRequestObject) (oapi.DeleteUserResponseObject, error) {
	ctx, span := tracer.Start(ctx, "ServerHandler.DeleteUser")
	defer span.End()
	id := request.Id
	idUUID, err := uuid.Parse(id)
	if err != nil {
		return oapi.DeleteUser400JSONResponse{}, nil
	}
	if err := s.userService.DeleteUser(ctx, idUUID); err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			return oapi.DeleteUser404JSONResponse{Error: err.Error()}, nil
		}
		span.RecordError(err)
		span.SetStatus(codes.Error, err.Error())
		return oapi.DeleteUser500JSONResponse{}, nil
	}
	return oapi.DeleteUser204Response{}, nil
}

// EditUser implements [oapi.StrictServerInterface] by applying the supplied
// partial update to the user identified by the request ID.
//
// Returns a 400 response for an invalid UUID or invalid CPF/email, a 404
// response if the service returns [domain.ErrNotFound], a 409 response for
// duplicate CPF or email, and a 204 response on success. Other service errors
// produce a 500 response. The PostgreSQL repository does not report a missing
// row from its update query, so an update to a missing user may return 204.
// Errors are represented by response objects rather than returned as Go
// errors.
func (s *ServerHandler) EditUser(ctx context.Context, request oapi.EditUserRequestObject) (oapi.EditUserResponseObject, error) {
	ctx, span := tracer.Start(ctx, "ServerHandler.EditUser")
	defer span.End()
	userIDUUID, err := uuid.Parse(request.Id)
	if err != nil {
		return oapi.EditUser400JSONResponse{Error: err.Error()}, nil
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
			return oapi.EditUser404JSONResponse{Error: err.Error()}, nil
		}
		if errors.Is(err, domain.ErrEmailAlreadyExists) || errors.Is(err, domain.ErrCPFAlreadyExists) {
			return oapi.EditUser409JSONResponse{Error: err.Error()}, nil
		}
		if errors.Is(err, domain.ErrInvalidCPF) || errors.Is(err, domain.ErrInvalidEmail) {
			return oapi.EditUser400JSONResponse{Error: err.Error()}, nil
		}
		span.RecordError(err)
		span.SetStatus(codes.Error, err.Error())
		return oapi.EditUser500JSONResponse{}, nil
	}
	return oapi.EditUser204Response{}, nil
}

// GetUserByID implements [oapi.StrictServerInterface] by returning the user
// identified by the request ID.
//
// Returns a 400 response for an invalid UUID, a 404 response if the service
// returns [domain.ErrNotFound], a 500 response for other service errors, and
// a 200 response with the user on success. Errors are represented by response
// objects rather than returned as Go errors.
func (s *ServerHandler) GetUserByID(ctx context.Context, request oapi.GetUserByIDRequestObject) (oapi.GetUserByIDResponseObject, error) {
	ctx, span := tracer.Start(ctx, "ServerHandler.GetUserByID")
	defer span.End()
	idUUID, err := uuid.Parse(request.Id)
	if err != nil {
		return oapi.GetUserByID400JSONResponse{Error: err.Error()}, nil
	}
	user, err := s.userService.GetByID(ctx, idUUID)
	if err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			return oapi.GetUserByID404JSONResponse{Error: err.Error()}, nil
		}
		span.RecordError(err)
		span.SetStatus(codes.Error, err.Error())
		return oapi.GetUserByID500JSONResponse{}, nil
	}
	return oapi.GetUserByID200JSONResponse{Id: user.ID.String(), Email: user.Email, Cpf: user.CPF, Name: user.Name}, nil
}

// GetUserEmailEmail implements [oapi.StrictServerInterface] by returning the user
// matching the request email address.
//
// Returns a 400 response for an invalid email, a 404 response if the service
// returns [domain.ErrNotFound], a 500 response for other service errors, and
// a 200 response with the user on success. Errors are represented by response
// objects rather than returned as Go errors.
func (s *ServerHandler) GetUserEmailEmail(ctx context.Context, request oapi.GetUserEmailEmailRequestObject) (oapi.GetUserEmailEmailResponseObject, error) {
	ctx, span := tracer.Start(ctx, "ServerHandler.GetUserEmailEmail")
	defer span.End()
	user, err := s.userService.GetByEmail(ctx, request.Email)
	if err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			return oapi.GetUserEmailEmail404JSONResponse{Error: err.Error()}, nil
		}
		if errors.Is(err, domain.ErrInvalidEmail) {
			return oapi.GetUserEmailEmail400JSONResponse{Error: err.Error()}, nil
		}
		span.RecordError(err)
		span.SetStatus(codes.Error, err.Error())
		return oapi.GetUserEmailEmail500JSONResponse{}, nil
	}
	return oapi.GetUserEmailEmail200JSONResponse{Id: user.ID.String(), Email: user.Email, Cpf: user.CPF, Name: user.Name}, nil
}

// RegisterUser implements [oapi.StrictServerInterface] by creating a user from the
// request body.
//
// Returns a 400 response for invalid CPF or email, a 409 response when the
// email or CPF is already registered, a 500 response for other service
// errors, and a 201 response on success. Service errors are represented by
// response objects rather than returned as Go errors.
func (s *ServerHandler) RegisterUser(ctx context.Context, request oapi.RegisterUserRequestObject) (oapi.RegisterUserResponseObject, error) {
	ctx, span := tracer.Start(ctx, "ServerHandler.RegisterUser")
	defer span.End()
	payload := service.CreateUserPayload{
		Name:     request.Body.Name,
		Email:    string(request.Body.Email),
		CPF:      request.Body.Cpf,
		Password: request.Body.Password,
	}
	id, err := s.userService.CreateNewUser(ctx, payload)
	if err != nil {
		if errors.Is(err, domain.ErrEmailAlreadyExists) || errors.Is(err, domain.ErrCPFAlreadyExists) {
			return oapi.RegisterUser409JSONResponse{Error: err.Error()}, nil
		}
		if errors.Is(err, domain.ErrInvalidCPF) || errors.Is(err, domain.ErrInvalidEmail) {
			return oapi.RegisterUser400JSONResponse{Error: err.Error()}, nil
		}
		span.RecordError(err)
		span.SetStatus(codes.Error, err.Error())
		return oapi.RegisterUser500JSONResponse{Error: err.Error()}, nil
	}
	return oapi.RegisterUser201JSONResponse(id), nil
}

// Login implements [oapi.StrictServerInterface] by verifying the user's
// credentials and issuing an authentication token.
//
// Returns a 400 response if the service reports [domain.ErrInvalidEmail], a
// 401 response if it reports [domain.ErrInvalidCredentials], a 500 response
// for other service errors, and a 201 response containing the token on
// success. Service errors are represented by response objects rather than
// returned as Go errors.
func (s *ServerHandler) Login(ctx context.Context, request oapi.LoginRequestObject) (oapi.LoginResponseObject, error) {
	ctx, span := tracer.Start(ctx, "ServerHandler.Login")
	defer span.End()
	token, err := s.userService.VerifyUser(ctx, string(request.Body.Email), request.Body.Password)
	if err != nil {
		if errors.Is(err, domain.ErrInvalidEmail) {
			return oapi.Login400JSONResponse{Error: err.Error()}, nil
		}
		if errors.Is(err, domain.ErrInvalidCredentials) {
			return oapi.Login401JSONResponse{Error: err.Error()}, nil
		}
		span.RecordError(err)
		span.SetStatus(codes.Error, err.Error())
		return oapi.Login500JSONResponse{Error: err.Error()}, nil
	}
	return oapi.Login201JSONResponse{Token: token}, nil
}

// StrictErrorHandler writes a JSON error response for errors returned by the
// generated strict server wrapper.
//
// It responds with HTTP 401 when err matches [domain.ErrUnauthorized] and
// HTTP 500 for all other errors.
func StrictErrorHandler(w http.ResponseWriter, r *http.Request, err error) {
	w.Header().Set("Content-Type", "application/json")

	if errors.Is(err, domain.ErrUnauthorized) {
		w.WriteHeader(http.StatusUnauthorized)
		_ = json.NewEncoder(w).Encode(map[string]string{"error": "Unauthorized"})
		return
	}

	w.WriteHeader(http.StatusInternalServerError)
	_ = json.NewEncoder(w).Encode(map[string]string{"error": "Internal Server Error"})
}
