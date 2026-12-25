package api_test

import (
	"context"
	"errors"
	"testing"
	"time"
	"uuid"

	"github.com/oapi-codegen/runtime/types"
	"github.com/stretchr/testify/require"
	"go.uber.org/mock/gomock"

	api "github.com/alvarolucio2007/vendora/internal/adapters/inbound/http"
	oapi "github.com/alvarolucio2007/vendora/internal/adapters/inbound/http/oapi"
	"github.com/alvarolucio2007/vendora/internal/domain"
	"github.com/alvarolucio2007/vendora/internal/mocks"
	"github.com/alvarolucio2007/vendora/internal/service"
)

func setupHandlerTest(t *testing.T) (
	*api.ServerHandler,
	*mocks.MockUserRepository,
	*mocks.MockHasher,
	*mocks.MockAuthenticator,
) {
	t.Helper()
	ctrl := gomock.NewController(t)
	userRepo := mocks.NewMockUserRepository(ctrl)
	hasher := mocks.NewMockHasher(ctrl)
	auth := mocks.NewMockAuthenticator(ctrl)
	orderRepo := mocks.NewMockOrderRepository(ctrl)
	userSvc := service.NewUserService(userRepo, hasher, auth)
	natsJetStream := mocks.NewMockEventPublisher(ctrl)
	orderSvc := service.NewOrderService(orderRepo, natsJetStream)
	productRepo := mocks.NewMockProductRepository(ctrl)
	productSvc := service.NewProductService(productRepo)
	handler := api.NewServerHandler(*userSvc, *orderSvc, *productSvc, auth)
	return handler, userRepo, hasher, auth
}

func TestServerHandler_RegisterUser(t *testing.T) {
	t.Run("should return 201 on success", func(t *testing.T) {
		handler, repo, hasher, _ := setupHandlerTest(t)
		req := oapi.RegisterUserRequestObject{
			Body: &oapi.RegisterUserJSONRequestBody{
				Name: "John", Cpf: "52998224725", Email: "john@example.com", Password: "password",
			},
		}
		hasher.EXPECT().Hash("password").Return("hashed", nil)
		repo.EXPECT().Create(gomock.Any(), gomock.Any()).Return(nil)
		resp, err := handler.RegisterUser(t.Context(), req)
		require.NoError(t, err)
		require.IsType(t, oapi.RegisterUser201JSONResponse(""), resp)
	})

	t.Run("should return 400 on invalid email", func(t *testing.T) {
		handler, _, _, _ := setupHandlerTest(t)
		req := oapi.RegisterUserRequestObject{
			Body: &oapi.RegisterUserJSONRequestBody{
				Name: "John", Cpf: "52998224725", Email: "invalid-email", Password: "password",
			},
		}
		resp, err := handler.RegisterUser(t.Context(), req)
		require.NoError(t, err)
		require.IsType(t, oapi.RegisterUser400JSONResponse{}, resp)
	})

	t.Run("should return 400 on invalid cpf", func(t *testing.T) {
		handler, _, _, _ := setupHandlerTest(t)
		req := oapi.RegisterUserRequestObject{
			Body: &oapi.RegisterUserJSONRequestBody{
				Name: "John", Cpf: "123", Email: "john@example.com", Password: "password",
			},
		}
		resp, err := handler.RegisterUser(t.Context(), req)
		require.NoError(t, err)
		require.IsType(t, oapi.RegisterUser400JSONResponse{}, resp)
	})

	t.Run("should return 400 on empty payload fields", func(t *testing.T) {
		handler, _, _, _ := setupHandlerTest(t)
		req := oapi.RegisterUserRequestObject{
			Body: &oapi.RegisterUserJSONRequestBody{},
		}
		resp, err := handler.RegisterUser(t.Context(), req)
		require.NoError(t, err)
		require.IsType(t, oapi.RegisterUser400JSONResponse{}, resp)
	})

	t.Run("should return 409 on duplicate email", func(t *testing.T) {
		handler, repo, hasher, _ := setupHandlerTest(t)
		req := oapi.RegisterUserRequestObject{
			Body: &oapi.RegisterUserJSONRequestBody{
				Name: "John", Cpf: "52998224725", Email: "john@example.com", Password: "password",
			},
		}
		hasher.EXPECT().Hash("password").Return("hashed", nil)
		repo.EXPECT().Create(gomock.Any(), gomock.Any()).Return(domain.ErrEmailAlreadyExists)
		resp, err := handler.RegisterUser(t.Context(), req)
		require.NoError(t, err)
		require.IsType(t, oapi.RegisterUser409JSONResponse{}, resp)
	})

	t.Run("should return 409 on duplicate cpf", func(t *testing.T) {
		handler, repo, hasher, _ := setupHandlerTest(t)
		req := oapi.RegisterUserRequestObject{
			Body: &oapi.RegisterUserJSONRequestBody{
				Name: "John", Cpf: "52998224725", Email: "john@example.com", Password: "password",
			},
		}
		hasher.EXPECT().Hash("password").Return("hashed", nil)
		repo.EXPECT().Create(gomock.Any(), gomock.Any()).Return(domain.ErrCPFAlreadyExists)
		resp, err := handler.RegisterUser(t.Context(), req)
		require.NoError(t, err)
		require.IsType(t, oapi.RegisterUser409JSONResponse{}, resp)
	})

	t.Run("should return 500 on db failure", func(t *testing.T) {
		handler, repo, hasher, _ := setupHandlerTest(t)
		req := oapi.RegisterUserRequestObject{
			Body: &oapi.RegisterUserJSONRequestBody{
				Name: "John", Cpf: "52998224725", Email: "john@example.com", Password: "password",
			},
		}
		hasher.EXPECT().Hash("password").Return("hashed", nil)
		repo.EXPECT().Create(gomock.Any(), gomock.Any()).Return(errors.New("db connection lost"))
		resp, err := handler.RegisterUser(t.Context(), req)
		require.NoError(t, err)
		require.IsType(t, oapi.RegisterUser500JSONResponse{}, resp)
	})
}

func TestServerHandler_GetUserByID(t *testing.T) {
	t.Run("should return 400 on invalid UUID", func(t *testing.T) {
		handler, _, _, _ := setupHandlerTest(t)
		req := oapi.GetUserByIDRequestObject{Id: "invalid-uuid"}
		resp, err := handler.GetUserByID(t.Context(), req)
		require.NoError(t, err)
		require.IsType(t, oapi.GetUserByID400JSONResponse{}, resp)
	})

	t.Run("should return 200 with user data", func(t *testing.T) {
		handler, repo, _, _ := setupHandlerTest(t)
		id := uuid.New()
		req := oapi.GetUserByIDRequestObject{Id: id.String()}
		repo.EXPECT().GetByID(gomock.Any(), id).Return(domain.User{
			ID: id, Name: "John", Email: "john@example.com", CPF: "52998224725",
		}, nil)
		resp, err := handler.GetUserByID(t.Context(), req)
		require.NoError(t, err)
		require.IsType(t, oapi.GetUserByID200JSONResponse{}, resp)
		jsonResp := resp.(oapi.GetUserByID200JSONResponse)
		require.Equal(t, "John", jsonResp.Name)
		require.Equal(t, "john@example.com", jsonResp.Email)
	})

	t.Run("should return 404 on not found", func(t *testing.T) {
		handler, repo, _, _ := setupHandlerTest(t)
		id := uuid.New()
		req := oapi.GetUserByIDRequestObject{Id: id.String()}
		repo.EXPECT().GetByID(gomock.Any(), id).Return(domain.User{}, domain.ErrNotFound)
		resp, err := handler.GetUserByID(t.Context(), req)
		require.NoError(t, err)
		require.IsType(t, oapi.GetUserByID404JSONResponse{}, resp)
	})

	t.Run("should return 500 on db failure", func(t *testing.T) {
		handler, repo, _, _ := setupHandlerTest(t)
		id := uuid.New()
		req := oapi.GetUserByIDRequestObject{Id: id.String()}
		repo.EXPECT().GetByID(gomock.Any(), id).Return(domain.User{}, errors.New("db timeout"))
		resp, err := handler.GetUserByID(t.Context(), req)
		require.NoError(t, err)
		require.IsType(t, oapi.GetUserByID500JSONResponse{}, resp)
	})
}

func TestServerHandler_GetUserEmailEmail(t *testing.T) {
	t.Run("should return 200 with user data", func(t *testing.T) {
		handler, repo, _, _ := setupHandlerTest(t)
		req := oapi.GetUserEmailEmailRequestObject{Email: "john@example.com"}
		repo.EXPECT().GetByEmail(gomock.Any(), "john@example.com").Return(domain.User{
			ID: uuid.New(), Name: "John", Email: "john@example.com", CPF: "52998224725",
		}, nil)
		resp, err := handler.GetUserEmailEmail(t.Context(), req)
		require.NoError(t, err)
		require.IsType(t, oapi.GetUserEmailEmail200JSONResponse{}, resp)
	})

	t.Run("should return 400 on invalid email", func(t *testing.T) {
		handler, _, _, _ := setupHandlerTest(t)
		req := oapi.GetUserEmailEmailRequestObject{Email: "invalid-email"}
		resp, err := handler.GetUserEmailEmail(t.Context(), req)
		require.NoError(t, err)
		require.IsType(t, oapi.GetUserEmailEmail400JSONResponse{}, resp)
	})

	t.Run("should return 404 on not found", func(t *testing.T) {
		handler, repo, _, _ := setupHandlerTest(t)
		req := oapi.GetUserEmailEmailRequestObject{Email: "john@example.com"}
		repo.EXPECT().GetByEmail(gomock.Any(), "john@example.com").Return(domain.User{}, domain.ErrNotFound)
		resp, err := handler.GetUserEmailEmail(t.Context(), req)
		require.NoError(t, err)
		require.IsType(t, oapi.GetUserEmailEmail404JSONResponse{}, resp)
	})

	t.Run("should return 500 on db failure", func(t *testing.T) {
		handler, repo, _, _ := setupHandlerTest(t)
		req := oapi.GetUserEmailEmailRequestObject{Email: "john@example.com"}
		repo.EXPECT().GetByEmail(gomock.Any(), "john@example.com").Return(domain.User{}, errors.New("db panic"))
		resp, err := handler.GetUserEmailEmail(t.Context(), req)
		require.NoError(t, err)
		require.IsType(t, oapi.GetUserEmailEmail500JSONResponse{}, resp)
	})
}

func TestServerHandler_EditUser(t *testing.T) {
	t.Run("should return 400 on invalid UUID", func(t *testing.T) {
		handler, _, _, _ := setupHandlerTest(t)
		req := oapi.EditUserRequestObject{Id: "invalid-uuid", Body: &oapi.EditUserJSONRequestBody{}}
		resp, err := handler.EditUser(t.Context(), req)
		require.NoError(t, err)
		require.IsType(t, oapi.EditUser400JSONResponse{}, resp)
	})

	t.Run("should return 400 on invalid email payload", func(t *testing.T) {
		handler, _, _, _ := setupHandlerTest(t)
		invalidEmail := types.Email("invalid-email")
		req := oapi.EditUserRequestObject{
			Id: uuid.New().String(),
			Body: &oapi.EditUserJSONRequestBody{
				Email: &invalidEmail,
			},
		}
		resp, err := handler.EditUser(t.Context(), req)
		require.NoError(t, err)
		require.IsType(t, oapi.EditUser400JSONResponse{}, resp)
	})

	t.Run("should return 204 on success", func(t *testing.T) {
		handler, repo, hasher, _ := setupHandlerTest(t)
		id := uuid.New()
		name := "New Name"
		pass := "new-pass"
		req := oapi.EditUserRequestObject{
			Id: id.String(),
			Body: &oapi.EditUserJSONRequestBody{
				Name:     &name,
				Password: &pass,
			},
		}
		repo.EXPECT().Update(gomock.Any(), gomock.Any()).Return(nil)
		hasher.EXPECT().Hash(pass).Return("hashed", nil)
		resp, err := handler.EditUser(t.Context(), req)
		require.NoError(t, err)
		require.IsType(t, oapi.EditUser204Response{}, resp)
	})

	t.Run("should return 204 on empty body (no-op update)", func(t *testing.T) {
		handler, repo, _, _ := setupHandlerTest(t)
		id := uuid.New()
		req := oapi.EditUserRequestObject{
			Id:   id.String(),
			Body: &oapi.EditUserJSONRequestBody{},
		}
		repo.EXPECT().Update(gomock.Any(), gomock.Any()).Return(nil)
		resp, err := handler.EditUser(t.Context(), req)
		require.NoError(t, err)
		require.IsType(t, oapi.EditUser204Response{}, resp)
	})

	t.Run("should pass the correct payload to service", func(t *testing.T) {
		handler, repo, _, _ := setupHandlerTest(t)
		id := uuid.New()
		email := types.Email("new@example.com")
		req := oapi.EditUserRequestObject{
			Id: id.String(),
			Body: &oapi.EditUserJSONRequestBody{
				Email: &email,
			},
		}
		repo.EXPECT().Update(gomock.Any(), gomock.Any()).DoAndReturn(
			func(_ context.Context, u domain.User) error {
				require.Equal(t, "new@example.com", u.Email.String())
				return nil
			},
		)
		resp, err := handler.EditUser(t.Context(), req)
		require.NoError(t, err)
		require.IsType(t, oapi.EditUser204Response{}, resp)
	})

	t.Run("should return 404 on not found", func(t *testing.T) {
		handler, repo, _, _ := setupHandlerTest(t)
		id := uuid.New()
		name := "New Name"
		req := oapi.EditUserRequestObject{
			Id: id.String(),
			Body: &oapi.EditUserJSONRequestBody{
				Name: &name,
			},
		}
		repo.EXPECT().Update(gomock.Any(), gomock.Any()).Return(domain.ErrNotFound)
		resp, err := handler.EditUser(t.Context(), req)
		require.NoError(t, err)
		require.IsType(t, oapi.EditUser404JSONResponse{}, resp)
	})

	t.Run("should return 409 on duplicate email", func(t *testing.T) {
		handler, repo, _, _ := setupHandlerTest(t)
		email := types.Email("duplicate@example.com")
		req := oapi.EditUserRequestObject{
			Id: uuid.New().String(),
			Body: &oapi.EditUserJSONRequestBody{
				Email: &email,
			},
		}
		repo.EXPECT().Update(gomock.Any(), gomock.Any()).Return(domain.ErrEmailAlreadyExists)
		resp, err := handler.EditUser(t.Context(), req)
		require.NoError(t, err)
		require.IsType(t, oapi.EditUser409JSONResponse{}, resp)
	})

	t.Run("should return 500 on db failure", func(t *testing.T) {
		handler, repo, _, _ := setupHandlerTest(t)
		id := uuid.New()
		name := "New Name"
		req := oapi.EditUserRequestObject{
			Id: id.String(),
			Body: &oapi.EditUserJSONRequestBody{
				Name: &name,
			},
		}
		repo.EXPECT().Update(gomock.Any(), gomock.Any()).Return(errors.New("db deadlock"))
		resp, err := handler.EditUser(t.Context(), req)
		require.NoError(t, err)
		require.IsType(t, oapi.EditUser500JSONResponse{}, resp)
	})
}

func TestServerHandler_DeleteUser(t *testing.T) {
	t.Run("should return 400 on invalid UUID", func(t *testing.T) {
		handler, _, _, _ := setupHandlerTest(t)
		req := oapi.DeleteUserRequestObject{Id: "invalid"}
		resp, err := handler.DeleteUser(t.Context(), req)
		require.NoError(t, err)
		require.IsType(t, oapi.DeleteUser400JSONResponse{}, resp)
	})

	t.Run("should return 204 on success", func(t *testing.T) {
		handler, repo, _, _ := setupHandlerTest(t)
		id := uuid.New()
		req := oapi.DeleteUserRequestObject{Id: id.String()}
		repo.EXPECT().Delete(gomock.Any(), id).Return(nil)
		resp, err := handler.DeleteUser(t.Context(), req)
		require.NoError(t, err)
		require.IsType(t, oapi.DeleteUser204Response{}, resp)
	})

	t.Run("should return 404 on not found", func(t *testing.T) {
		handler, repo, _, _ := setupHandlerTest(t)
		id := uuid.New()
		req := oapi.DeleteUserRequestObject{Id: id.String()}
		repo.EXPECT().Delete(gomock.Any(), id).Return(domain.ErrNotFound)
		resp, err := handler.DeleteUser(t.Context(), req)
		require.NoError(t, err)
		require.IsType(t, oapi.DeleteUser404JSONResponse{}, resp)
	})

	t.Run("should return 500 on db failure", func(t *testing.T) {
		handler, repo, _, _ := setupHandlerTest(t)
		id := uuid.New()
		req := oapi.DeleteUserRequestObject{Id: id.String()}
		repo.EXPECT().Delete(gomock.Any(), id).Return(errors.New("fk constraint"))
		resp, err := handler.DeleteUser(t.Context(), req)
		require.NoError(t, err)
		require.IsType(t, oapi.DeleteUser500JSONResponse{}, resp)
	})
}

func setupOrderHandlerTest(t *testing.T) (
	*api.ServerHandler,
	*mocks.MockOrderRepository,
) {
	t.Helper()
	ctrl := gomock.NewController(t)
	userRepo := mocks.NewMockUserRepository(ctrl)
	hasher := mocks.NewMockHasher(ctrl)
	auth := mocks.NewMockAuthenticator(ctrl)
	orderRepo := mocks.NewMockOrderRepository(ctrl)
	userSvc := service.NewUserService(userRepo, hasher, auth)
	pub = mocks.NewMockEventPublisher(ctrl)
	orderSvc := service.NewOrderService(orderRepo, pub)
	productRepo := mocks.NewMockProductRepository(ctrl)
	productSvc := service.NewProductService(productRepo)
	handler := api.NewServerHandler(*userSvc, *orderSvc, *productSvc, auth)
	return handler, orderRepo
}

func TestServerHandler_AddOrder(t *testing.T) {
	validBody := &oapi.AddOrderJSONRequestBody{
		UserId:     uuid.New().String(),
		Status:     "pending",
		TotalCents: 5000,
		Items: []oapi.OrderItemRequest{
			{
				ProductId:      uuid.New().String(),
				ProductName:    "Item 1",
				Sku:            "SKU-1",
				Quantity:       2,
				UnitPriceCents: 2500,
			},
		},
	}

	t.Run("should return 201 on success", func(t *testing.T) {
		handler, repo := setupOrderHandlerTest(t)
		req := oapi.AddOrderRequestObject{Body: validBody}

		repo.EXPECT().CreateOrder(gomock.Any(), gomock.AssignableToTypeOf(domain.Order{})).Return(nil)
		pub.EXPECT().PublishOrderCreated(gomock.Any(), gomock.AssignableToTypeOf(domain.OrderCreated{})).MaxTimes(1)

		resp, err := handler.AddOrder(t.Context(), req)
		require.NoError(t, err)
		require.IsType(t, oapi.AddOrder202JSONResponse{OrderId: "", Status: "pending"}, resp)
	})

	t.Run("should return 400 on invalid user ID", func(t *testing.T) {
		handler, _ := setupOrderHandlerTest(t)
		invalidBody := *validBody
		invalidBody.UserId = "invalid-uuid"
		req := oapi.AddOrderRequestObject{Body: &invalidBody}

		resp, err := handler.AddOrder(t.Context(), req)
		require.NoError(t, err)
		require.IsType(t, oapi.AddOrder400JSONResponse{}, resp)
	})

	t.Run("should return 400 on invalid product ID", func(t *testing.T) {
		handler, _ := setupOrderHandlerTest(t)
		invalidBody := *validBody
		invalidBody.Items = []oapi.OrderItemRequest{
			{ProductId: "invalid-uuid", Quantity: 1, UnitPriceCents: 100},
		}
		req := oapi.AddOrderRequestObject{Body: &invalidBody}

		resp, err := handler.AddOrder(t.Context(), req)
		require.NoError(t, err)
		require.IsType(t, oapi.AddOrder400JSONResponse{}, resp)
	})

	t.Run("should return 400 on invalid status", func(t *testing.T) {
		handler, _ := setupOrderHandlerTest(t)
		invalidBody := *validBody
		invalidBody.Status = "invalid-status"
		req := oapi.AddOrderRequestObject{Body: &invalidBody}

		resp, err := handler.AddOrder(t.Context(), req)
		require.NoError(t, err)
		require.IsType(t, oapi.AddOrder400JSONResponse{}, resp)
	})

	t.Run("should return 201 with empty items list", func(t *testing.T) {
		handler, repo := setupOrderHandlerTest(t)
		emptyItemsBody := *validBody
		emptyItemsBody.Items = []oapi.OrderItemRequest{}
		req := oapi.AddOrderRequestObject{Body: &emptyItemsBody}

		repo.EXPECT().CreateOrder(gomock.Any(), gomock.Any()).Return(nil)
		pub.EXPECT().PublishOrderCreated(gomock.Any(), gomock.AssignableToTypeOf(domain.OrderCreated{})).MaxTimes(1)

		resp, err := handler.AddOrder(t.Context(), req)
		require.NoError(t, err)
		require.IsType(t, oapi.AddOrder202JSONResponse{OrderId: "", Status: "pending"}, resp)
	})

	t.Run("should return 400 on negative total_cents", func(t *testing.T) {
		handler, _ := setupOrderHandlerTest(t)
		negativeBody := *validBody
		negativeBody.TotalCents = -100
		req := oapi.AddOrderRequestObject{Body: &negativeBody}

		resp, err := handler.AddOrder(t.Context(), req)
		require.NoError(t, err)
		require.IsType(t, oapi.AddOrder400JSONResponse{}, resp)
	})

	t.Run("should return 500 on service failure", func(t *testing.T) {
		handler, repo := setupOrderHandlerTest(t)
		req := oapi.AddOrderRequestObject{Body: validBody}

		repo.EXPECT().CreateOrder(gomock.Any(), gomock.Any()).Return(errors.New("db connection lost"))

		resp, err := handler.AddOrder(t.Context(), req)
		require.Error(t, err)
		require.IsType(t, oapi.AddOrder500JSONResponse{}, resp)
	})
}

func TestServerHandler_DeleteOrder(t *testing.T) {
	t.Run("should return 400 on invalid UUID", func(t *testing.T) {
		handler, _ := setupOrderHandlerTest(t)
		req := oapi.DeleteOrderRequestObject{Id: "invalid-uuid"}

		resp, err := handler.DeleteOrder(t.Context(), req)
		require.NoError(t, err)
		require.IsType(t, oapi.DeleteOrder400JSONResponse{}, resp)
	})

	t.Run("should return 204 on success", func(t *testing.T) {
		handler, repo := setupOrderHandlerTest(t)
		id := uuid.New()
		req := oapi.DeleteOrderRequestObject{Id: id.String()}

		repo.EXPECT().DeleteOrder(gomock.Any(), id).Return(nil)

		resp, err := handler.DeleteOrder(t.Context(), req)
		require.NoError(t, err)
		require.IsType(t, oapi.DeleteOrder204Response{}, resp)
	})

	t.Run("should return 404 on not found", func(t *testing.T) {
		handler, repo := setupOrderHandlerTest(t)
		id := uuid.New()
		req := oapi.DeleteOrderRequestObject{Id: id.String()}

		repo.EXPECT().DeleteOrder(gomock.Any(), id).Return(domain.ErrNotFound)

		resp, err := handler.DeleteOrder(t.Context(), req)
		require.NoError(t, err)
		require.IsType(t, oapi.DeleteOrder404JSONResponse{}, resp)
	})

	t.Run("should return 500 on db failure", func(t *testing.T) {
		handler, repo := setupOrderHandlerTest(t)
		id := uuid.New()
		req := oapi.DeleteOrderRequestObject{Id: id.String()}

		repo.EXPECT().DeleteOrder(gomock.Any(), id).Return(errors.New("fk constraint"))

		resp, err := handler.DeleteOrder(t.Context(), req)
		require.NoError(t, err)
		require.IsType(t, oapi.DeleteOrder500JSONResponse{}, resp)
	})
}

func TestServerHandler_EditOrder(t *testing.T) {
	t.Run("should return 400 on invalid UUID", func(t *testing.T) {
		handler, _ := setupOrderHandlerTest(t)
		req := oapi.EditOrderRequestObject{Id: "invalid-uuid", Body: &oapi.EditOrderJSONRequestBody{}}

		resp, err := handler.EditOrder(t.Context(), req)
		require.NoError(t, err)
		require.IsType(t, oapi.EditOrder400JSONResponse{}, resp)
	})

	t.Run("should return 400 on invalid user ID", func(t *testing.T) {
		handler, _ := setupOrderHandlerTest(t)
		invalidUUID := "invalid-uuid"
		req := oapi.EditOrderRequestObject{
			Id: uuid.New().String(),
			Body: &oapi.EditOrderJSONRequestBody{
				UserId: &invalidUUID,
			},
		}

		resp, err := handler.EditOrder(t.Context(), req)
		require.NoError(t, err)
		require.IsType(t, oapi.EditOrder400JSONResponse{}, resp)
	})

	t.Run("should return 400 on invalid status", func(t *testing.T) {
		handler, _ := setupOrderHandlerTest(t)
		invalidStatus := "invalid-status"
		req := oapi.EditOrderRequestObject{
			Id: uuid.New().String(),
			Body: &oapi.EditOrderJSONRequestBody{
				Status: &invalidStatus,
			},
		}

		resp, err := handler.EditOrder(t.Context(), req)
		require.NoError(t, err)
		require.IsType(t, oapi.EditOrder400JSONResponse{}, resp)
	})

	t.Run("should return 204 on success", func(t *testing.T) {
		handler, repo := setupOrderHandlerTest(t)
		id := uuid.New()
		status := "paid"
		totalCents := 1500
		req := oapi.EditOrderRequestObject{
			Id: id.String(),
			Body: &oapi.EditOrderJSONRequestBody{
				Status:     &status,
				TotalCents: &totalCents,
			},
		}

		repo.EXPECT().UpdateOrder(gomock.Any(), gomock.AssignableToTypeOf(domain.Order{})).Return(nil)

		resp, err := handler.EditOrder(t.Context(), req)
		require.NoError(t, err)
		require.IsType(t, oapi.EditOrder204Response{}, resp)
	})

	t.Run("should return 204 on empty body (no-op update)", func(t *testing.T) {
		handler, repo := setupOrderHandlerTest(t)
		id := uuid.New()
		req := oapi.EditOrderRequestObject{
			Id:   id.String(),
			Body: &oapi.EditOrderJSONRequestBody{},
		}

		repo.EXPECT().UpdateOrder(gomock.Any(), gomock.Any()).Return(nil)

		resp, err := handler.EditOrder(t.Context(), req)
		require.NoError(t, err)
		require.IsType(t, oapi.EditOrder204Response{}, resp)
	})

	t.Run("should return 404 on not found", func(t *testing.T) {
		handler, repo := setupOrderHandlerTest(t)
		id := uuid.New()
		notFoundStatus := "cancelled"
		req := oapi.EditOrderRequestObject{
			Id: id.String(),
			Body: &oapi.EditOrderJSONRequestBody{
				Status: &notFoundStatus,
			},
		}

		repo.EXPECT().UpdateOrder(gomock.Any(), gomock.Any()).Return(domain.ErrNotFound)

		resp, err := handler.EditOrder(t.Context(), req)
		require.NoError(t, err)
		require.IsType(t, oapi.EditOrder404JSONResponse{}, resp)
	})

	t.Run("should return 500 on db failure", func(t *testing.T) {
		handler, repo := setupOrderHandlerTest(t)
		id := uuid.New()
		totalCents := 100
		req := oapi.EditOrderRequestObject{
			Id: id.String(),
			Body: &oapi.EditOrderJSONRequestBody{
				TotalCents: &totalCents,
			},
		}

		repo.EXPECT().UpdateOrder(gomock.Any(), gomock.Any()).Return(errors.New("db deadlock"))

		resp, err := handler.EditOrder(t.Context(), req)
		require.NoError(t, err)
		require.IsType(t, oapi.EditOrder500JSONResponse{}, resp)
	})
}

func TestServerHandler_GetOrderByID(t *testing.T) {
	t.Run("should return 400 on invalid UUID", func(t *testing.T) {
		handler, _ := setupOrderHandlerTest(t)
		req := oapi.GetOrderByIDRequestObject{Id: "invalid-uuid"}

		resp, err := handler.GetOrderByID(t.Context(), req)
		require.NoError(t, err)
		require.IsType(t, oapi.GetOrderByID400JSONResponse{}, resp)
	})

	t.Run("should return 200 with order data", func(t *testing.T) {
		handler, repo := setupOrderHandlerTest(t)
		id := uuid.New()
		userID := uuid.New()
		now := time.Now()

		req := oapi.GetOrderByIDRequestObject{Id: id.String()}

		repo.EXPECT().GetOrderByID(gomock.Any(), id).Return(domain.Order{
			ID:         id,
			UserID:     userID,
			Status:     domain.StatusPending,
			TotalCents: 5000,
			CreatedAt:  now,
			Items: []domain.OrderItem{
				{ID: uuid.New(), ProductID: uuid.New(), ProductName: "Item 1", Quantity: 1, UnitPriceCents: 5000},
			},
		}, nil)

		resp, err := handler.GetOrderByID(t.Context(), req)
		require.NoError(t, err)
		require.IsType(t, oapi.GetOrderByID200JSONResponse{}, resp)

		jsonResp := resp.(oapi.GetOrderByID200JSONResponse)
		require.Equal(t, id.String(), jsonResp.Id)
		require.Equal(t, userID.String(), jsonResp.UserId)
		require.Equal(t, "pending", jsonResp.Status)
		require.Len(t, jsonResp.Items, 1)
	})

	t.Run("should return 404 on not found", func(t *testing.T) {
		handler, repo := setupOrderHandlerTest(t)
		id := uuid.New()
		req := oapi.GetOrderByIDRequestObject{Id: id.String()}

		repo.EXPECT().GetOrderByID(gomock.Any(), id).Return(domain.Order{}, domain.ErrNotFound)

		resp, err := handler.GetOrderByID(t.Context(), req)
		require.NoError(t, err)
		require.IsType(t, oapi.GetOrderByID404JSONResponse{}, resp)
	})

	t.Run("should return 500 on db failure", func(t *testing.T) {
		handler, repo := setupOrderHandlerTest(t)
		id := uuid.New()
		req := oapi.GetOrderByIDRequestObject{Id: id.String()}

		repo.EXPECT().GetOrderByID(gomock.Any(), id).Return(domain.Order{}, errors.New("db timeout"))

		resp, err := handler.GetOrderByID(t.Context(), req)
		require.NoError(t, err)
		require.IsType(t, oapi.GetOrderByID500JSONResponse{}, resp)
	})
}

func TestServerHandler_GetOrdersUserId(t *testing.T) {
	t.Run("should return 400 on invalid UUID", func(t *testing.T) {
		handler, _ := setupOrderHandlerTest(t)
		req := oapi.GetOrdersUserIdRequestObject{Id: "invalid-uuid"}

		resp, err := handler.GetOrdersUserId(t.Context(), req)
		require.NoError(t, err)
		require.IsType(t, oapi.GetOrdersUserId400JSONResponse{}, resp)
	})

	t.Run("should return 200 with orders list", func(t *testing.T) {
		handler, repo := setupOrderHandlerTest(t)
		userID := uuid.New()
		req := oapi.GetOrdersUserIdRequestObject{Id: userID.String()}

		repo.EXPECT().GetOrdersByUserID(gomock.Any(), userID).Return([]domain.Order{
			{
				ID:         uuid.New(),
				UserID:     userID,
				Status:     domain.StatusPaid,
				TotalCents: 2000,
				CreatedAt:  time.Now(),
				Items: []domain.OrderItem{
					{ID: uuid.New(), ProductID: uuid.New(), ProductName: "Item 2", Quantity: 2, UnitPriceCents: 1000},
				},
			},
		}, nil)

		resp, err := handler.GetOrdersUserId(t.Context(), req)
		require.NoError(t, err)
		require.IsType(t, oapi.GetOrdersUserId200JSONResponse{}, resp)

		jsonResp := resp.(oapi.GetOrdersUserId200JSONResponse)
		require.Len(t, jsonResp, 1)
		require.Equal(t, "paid", jsonResp[0].Status)
	})

	t.Run("should return 200 with empty list on no orders", func(t *testing.T) {
		handler, repo := setupOrderHandlerTest(t)
		userID := uuid.New()
		req := oapi.GetOrdersUserIdRequestObject{Id: userID.String()}

		repo.EXPECT().GetOrdersByUserID(gomock.Any(), userID).Return([]domain.Order{}, nil)

		resp, err := handler.GetOrdersUserId(t.Context(), req)
		require.NoError(t, err)
		require.IsType(t, oapi.GetOrdersUserId200JSONResponse{}, resp)

		jsonResp := resp.(oapi.GetOrdersUserId200JSONResponse)
		require.NotNil(t, jsonResp)
		require.Empty(t, jsonResp)
	})

	t.Run("should return 500 on db failure", func(t *testing.T) {
		handler, repo := setupOrderHandlerTest(t)
		userID := uuid.New()
		req := oapi.GetOrdersUserIdRequestObject{Id: userID.String()}

		repo.EXPECT().GetOrdersByUserID(gomock.Any(), userID).Return(nil, errors.New("db crash"))

		resp, err := handler.GetOrdersUserId(t.Context(), req)
		require.NoError(t, err)
		require.IsType(t, oapi.GetOrdersUserId500JSONResponse{}, resp)
	})
}
func TestServerHandler_Login(t *testing.T) {
	validEmail := types.Email("user@example.com")
	validPassword := "correct-password"
	validUserID := uuid.New()

	t.Run("should return 201 with token on valid credentials", func(t *testing.T) {
		handler, repo, hasher, auth := setupHandlerTest(t)

		req := oapi.LoginRequestObject{
			Body: &oapi.LoginJSONRequestBody{
				Email:    validEmail,
				Password: validPassword,
			},
		}

		repo.EXPECT().GetByEmail(gomock.Any(), "user@example.com").Return(domain.User{
			ID:           validUserID,
			Email:        "user@example.com",
			PasswordHash: []byte("hashed-password"),
		}, nil)

		hasher.EXPECT().Check(validPassword, "hashed-password").Return(true, nil)
		auth.EXPECT().CreateToken(gomock.Any()).Return("jwt-token-value", nil)

		resp, err := handler.Login(t.Context(), req)
		require.NoError(t, err)
		require.IsType(t, oapi.Login201JSONResponse{}, resp)

		jsonResp := resp.(oapi.Login201JSONResponse)
		require.Equal(t, "jwt-token-value", jsonResp.Token)
	})

	t.Run("should normalize email case and whitespace before lookup", func(t *testing.T) {
		handler, repo, hasher, auth := setupHandlerTest(t)

		req := oapi.LoginRequestObject{
			Body: &oapi.LoginJSONRequestBody{
				Email:    types.Email("  USER@EXAMPLE.COM  "),
				Password: validPassword,
			},
		}

		repo.EXPECT().GetByEmail(gomock.Any(), "user@example.com").Return(domain.User{
			ID:           validUserID,
			Email:        "user@example.com",
			PasswordHash: []byte("hashed-password"),
		}, nil)

		hasher.EXPECT().Check(validPassword, "hashed-password").Return(true, nil)
		auth.EXPECT().CreateToken(gomock.Any()).Return("jwt-token-value", nil)

		resp, err := handler.Login(t.Context(), req)
		require.NoError(t, err)
		require.IsType(t, oapi.Login201JSONResponse{}, resp)
	})

	t.Run("should return 400 on invalid email format", func(t *testing.T) {
		handler, _, _, _ := setupHandlerTest(t)

		req := oapi.LoginRequestObject{
			Body: &oapi.LoginJSONRequestBody{
				Email:    types.Email("not-an-email"),
				Password: validPassword,
			},
		}

		resp, err := handler.Login(t.Context(), req)
		require.NoError(t, err)
		require.IsType(t, oapi.Login400JSONResponse{}, resp)
	})

	t.Run("should return 400 on empty email", func(t *testing.T) {
		handler, _, _, _ := setupHandlerTest(t)

		req := oapi.LoginRequestObject{
			Body: &oapi.LoginJSONRequestBody{
				Email:    types.Email(""),
				Password: validPassword,
			},
		}

		resp, err := handler.Login(t.Context(), req)
		require.NoError(t, err)
		require.IsType(t, oapi.Login400JSONResponse{}, resp)
	})

	t.Run("should return 400 on whitespace-only email", func(t *testing.T) {
		handler, _, _, _ := setupHandlerTest(t)

		req := oapi.LoginRequestObject{
			Body: &oapi.LoginJSONRequestBody{
				Email:    types.Email("   "),
				Password: validPassword,
			},
		}

		resp, err := handler.Login(t.Context(), req)
		require.NoError(t, err)
		require.IsType(t, oapi.Login400JSONResponse{}, resp)
	})

	t.Run("should return 401 when user does not exist", func(t *testing.T) {
		handler, repo, _, _ := setupHandlerTest(t)

		req := oapi.LoginRequestObject{
			Body: &oapi.LoginJSONRequestBody{
				Email:    validEmail,
				Password: validPassword,
			},
		}

		repo.EXPECT().GetByEmail(gomock.Any(), "user@example.com").Return(domain.User{}, domain.ErrNotFound)

		resp, err := handler.Login(t.Context(), req)
		require.NoError(t, err)
		require.IsType(t, oapi.Login401JSONResponse{}, resp)
	})

	t.Run("should return 401 on wrong password", func(t *testing.T) {
		handler, repo, hasher, _ := setupHandlerTest(t)

		req := oapi.LoginRequestObject{
			Body: &oapi.LoginJSONRequestBody{
				Email:    validEmail,
				Password: "wrong-password",
			},
		}

		repo.EXPECT().GetByEmail(gomock.Any(), "user@example.com").Return(domain.User{
			ID:           validUserID,
			PasswordHash: []byte("hashed-password"),
		}, nil)

		hasher.EXPECT().Check("wrong-password", "hashed-password").Return(false, nil)

		resp, err := handler.Login(t.Context(), req)
		require.NoError(t, err)
		require.IsType(t, oapi.Login401JSONResponse{}, resp)
	})

	t.Run("should return 401 on empty password when user has non-empty hash", func(t *testing.T) {
		handler, repo, hasher, _ := setupHandlerTest(t)

		req := oapi.LoginRequestObject{
			Body: &oapi.LoginJSONRequestBody{
				Email:    validEmail,
				Password: "",
			},
		}

		repo.EXPECT().GetByEmail(gomock.Any(), "user@example.com").Return(domain.User{
			ID:           validUserID,
			PasswordHash: []byte("hashed-password"),
		}, nil)

		hasher.EXPECT().Check("", "hashed-password").Return(false, nil)

		resp, err := handler.Login(t.Context(), req)
		require.NoError(t, err)
		require.IsType(t, oapi.Login401JSONResponse{}, resp)
	})

	t.Run("should return 500 when hasher fails", func(t *testing.T) {
		handler, repo, hasher, _ := setupHandlerTest(t)

		req := oapi.LoginRequestObject{
			Body: &oapi.LoginJSONRequestBody{
				Email:    validEmail,
				Password: validPassword,
			},
		}

		repo.EXPECT().GetByEmail(gomock.Any(), "user@example.com").Return(domain.User{
			ID:           validUserID,
			PasswordHash: []byte("hashed-password"),
		}, nil)

		hasher.EXPECT().Check(validPassword, "hashed-password").Return(false, errors.New("crypto failure"))

		resp, err := handler.Login(t.Context(), req)
		require.NoError(t, err)
		require.IsType(t, oapi.Login500JSONResponse{}, resp)
	})

	t.Run("should return 500 when stored password hash is empty", func(t *testing.T) {
		handler, repo, hasher, _ := setupHandlerTest(t)

		req := oapi.LoginRequestObject{
			Body: &oapi.LoginJSONRequestBody{
				Email:    validEmail,
				Password: validPassword,
			},
		}

		repo.EXPECT().GetByEmail(gomock.Any(), "user@example.com").Return(domain.User{
			ID:           validUserID,
			PasswordHash: []byte{},
		}, nil)

		hasher.EXPECT().Check(validPassword, "").Return(false, errors.New("invalid hash format"))

		resp, err := handler.Login(t.Context(), req)
		require.NoError(t, err)
		require.IsType(t, oapi.Login500JSONResponse{}, resp)
	})

	t.Run("should return 500 when token generation fails", func(t *testing.T) {
		handler, repo, hasher, auth := setupHandlerTest(t)

		req := oapi.LoginRequestObject{
			Body: &oapi.LoginJSONRequestBody{
				Email:    validEmail,
				Password: validPassword,
			},
		}

		repo.EXPECT().GetByEmail(gomock.Any(), "user@example.com").Return(domain.User{
			ID:           validUserID,
			PasswordHash: []byte("hashed-password"),
		}, nil)

		hasher.EXPECT().Check(validPassword, "hashed-password").Return(true, nil)
		auth.EXPECT().CreateToken(gomock.Any()).Return("", errors.New("signing key rotated"))

		resp, err := handler.Login(t.Context(), req)
		require.NoError(t, err)
		require.IsType(t, oapi.Login500JSONResponse{}, resp)
	})

	t.Run("should return 500 when user has nil UUID", func(t *testing.T) {
		handler, repo, hasher, _ := setupHandlerTest(t)

		req := oapi.LoginRequestObject{
			Body: &oapi.LoginJSONRequestBody{
				Email:    validEmail,
				Password: validPassword,
			},
		}

		repo.EXPECT().GetByEmail(gomock.Any(), "user@example.com").Return(domain.User{
			ID:           uuid.Nil(),
			PasswordHash: []byte("hashed-password"),
		}, nil)

		hasher.EXPECT().Check(validPassword, "hashed-password").Return(true, nil)

		resp, err := handler.Login(t.Context(), req)
		require.NoError(t, err)
		require.IsType(t, oapi.Login500JSONResponse{}, resp)
	})

	t.Run("should return 500 on database connection error", func(t *testing.T) {
		handler, repo, _, _ := setupHandlerTest(t)

		req := oapi.LoginRequestObject{
			Body: &oapi.LoginJSONRequestBody{
				Email:    validEmail,
				Password: validPassword,
			},
		}

		repo.EXPECT().GetByEmail(gomock.Any(), "user@example.com").Return(domain.User{}, errors.New("connection refused"))

		resp, err := handler.Login(t.Context(), req)
		require.NoError(t, err)
		require.IsType(t, oapi.Login500JSONResponse{}, resp)
	})
}

var pub *mocks.MockEventPublisher

func setupProductHandlerTest(t *testing.T) (
	*api.ServerHandler,
	*mocks.MockProductRepository,
) {
	t.Helper()
	ctrl := gomock.NewController(t)
	userRepo := mocks.NewMockUserRepository(ctrl)
	hasher := mocks.NewMockHasher(ctrl)
	auth := mocks.NewMockAuthenticator(ctrl)
	orderRepo := mocks.NewMockOrderRepository(ctrl)
	productRepo := mocks.NewMockProductRepository(ctrl)
	userSvc := service.NewUserService(userRepo, hasher, auth)
	pub = mocks.NewMockEventPublisher(ctrl)
	orderSvc := service.NewOrderService(orderRepo, pub)
	productSvc := service.NewProductService(productRepo)
	handler := api.NewServerHandler(*userSvc, *orderSvc, *productSvc, auth)
	return handler, productRepo
}

func existingProductForHandler(version int64) domain.Product {
	now := time.Now().UTC().Truncate(time.Millisecond)
	return domain.Product{
		ID:           uuid.New(),
		Name:         "Original",
		Description:  "Original description",
		PriceInCents: 1000,
		Category:     "original",
		Stock:        5,
		Specs:        map[string]any{"a": 1},
		CreatedAt:    now,
		UpdatedAt:    &now,
		Version:      version,
	}
}

func TestServerHandler_AddProduct(t *testing.T) {
	t.Run("should return 201 on success", func(t *testing.T) {
		handler, repo := setupProductHandlerTest(t)
		specs := map[string]any{"color": "blue"}
		req := oapi.AddProductRequestObject{
			Body: &oapi.CreateProductRequest{
				Name:         "Widget",
				Description:  "A widget",
				PriceInCents: 1000,
				Category:     "gadgets",
				Stock:        10,
				Specs:        &specs,
			},
		}

		repo.EXPECT().Create(gomock.Any(), gomock.AssignableToTypeOf(domain.Product{})).
			DoAndReturn(func(_ context.Context, p domain.Product) error {
				require.Equal(t, "Widget", p.Name)
				require.Equal(t, "A widget", p.Description)
				require.Equal(t, int64(1000), p.PriceInCents)
				require.Equal(t, "gadgets", p.Category)
				require.Equal(t, int64(10), p.Stock)
				require.Equal(t, specs, p.Specs)
				require.Equal(t, int64(0), p.Version)
				return nil
			})
		resp, err := handler.AddProduct(t.Context(), req)
		require.NoError(t, err)
		require.IsType(t, oapi.AddProduct201JSONResponse(""), resp)
	})

	t.Run("should accept nil specs without panicking", func(t *testing.T) {
		handler, repo := setupProductHandlerTest(t)
		req := oapi.AddProductRequestObject{
			Body: &oapi.CreateProductRequest{
				Name:         "Widget",
				Description:  "desc",
				PriceInCents: 1000,
				Category:     "cat",
				Stock:        10,
				Specs:        nil,
			},
		}

		repo.EXPECT().Create(gomock.Any(), gomock.AssignableToTypeOf(domain.Product{})).
			DoAndReturn(func(_ context.Context, p domain.Product) error {
				require.Nil(t, p.Specs)
				return nil
			})

		resp, err := handler.AddProduct(t.Context(), req)
		require.NoError(t, err)
		require.IsType(t, oapi.AddProduct201JSONResponse(""), resp)
	})

	t.Run("should return 400 on invalid product", func(t *testing.T) {
		handler, repo := setupProductHandlerTest(t)
		req := oapi.AddProductRequestObject{
			Body: &oapi.CreateProductRequest{
				Name:         "Widget",
				Description:  "desc",
				PriceInCents: -1,
				Category:     "cat",
				Stock:        10,
				Specs:        nil,
			},
		}

		repo.EXPECT().Create(gomock.Any(), gomock.Any()).Times(0)

		resp, err := handler.AddProduct(t.Context(), req)
		require.NoError(t, err)
		require.IsType(t, oapi.AddProduct400JSONResponse{}, resp)
	})

	t.Run("should return 409 on already exists", func(t *testing.T) {
		handler, repo := setupProductHandlerTest(t)
		req := oapi.AddProductRequestObject{
			Body: &oapi.CreateProductRequest{
				Name:         "Widget",
				Description:  "desc",
				PriceInCents: 1000,
				Category:     "cat",
				Stock:        10,
				Specs:        nil,
			},
		}

		repo.EXPECT().Create(gomock.Any(), gomock.Any()).Return(domain.ErrProductAlreadyExists)

		resp, err := handler.AddProduct(t.Context(), req)
		require.NoError(t, err)
		require.IsType(t, oapi.AddProduct409JSONResponse{}, resp)
	})

	t.Run("should return 500 on generic db error", func(t *testing.T) {
		handler, repo := setupProductHandlerTest(t)
		req := oapi.AddProductRequestObject{
			Body: &oapi.CreateProductRequest{
				Name:         "Widget",
				Description:  "desc",
				PriceInCents: 1000,
				Category:     "cat",
				Stock:        10,
				Specs:        nil,
			},
		}

		repo.EXPECT().Create(gomock.Any(), gomock.Any()).Return(errors.New("mongo down"))

		resp, err := handler.AddProduct(t.Context(), req)
		require.NoError(t, err)
		require.IsType(t, oapi.AddProduct500JSONResponse{}, resp)
	})
}

func TestServerHandler_GetProductByID(t *testing.T) {
	t.Run("should return 200 with product", func(t *testing.T) {
		handler, repo := setupProductHandlerTest(t)
		existing := existingProductForHandler(3)
		req := oapi.GetProductByIDRequestObject{Id: existing.ID.String()}

		repo.EXPECT().ReadByID(gomock.Any(), existing.ID).Return(existing, nil)

		resp, err := handler.GetProductByID(t.Context(), req)
		require.NoError(t, err)
		require.IsType(t, oapi.GetProductByID200JSONResponse{}, resp)

		jsonResp := resp.(oapi.GetProductByID200JSONResponse)
		require.Equal(t, existing.ID.String(), jsonResp.Id)
		require.Equal(t, "Original", jsonResp.Name)
		require.Equal(t, "Original description", jsonResp.Description)
		require.Equal(t, 1000, jsonResp.PriceInCents)
		require.Equal(t, "original", jsonResp.Category)
		require.Equal(t, 5, jsonResp.Stock)
		require.Equal(t, 3, jsonResp.Version)
	})

	t.Run("should return 400 on invalid UUID", func(t *testing.T) {
		handler, _ := setupProductHandlerTest(t)
		req := oapi.GetProductByIDRequestObject{Id: "not-a-uuid"}

		resp, err := handler.GetProductByID(t.Context(), req)
		require.NoError(t, err)
		require.IsType(t, oapi.GetProductByID400JSONResponse{}, resp)
	})

	t.Run("should return 404 on not found", func(t *testing.T) {
		handler, repo := setupProductHandlerTest(t)
		id := uuid.New()
		req := oapi.GetProductByIDRequestObject{Id: id.String()}

		repo.EXPECT().ReadByID(gomock.Any(), id).Return(domain.Product{}, domain.ErrProductNotFound)

		resp, err := handler.GetProductByID(t.Context(), req)
		require.NoError(t, err)
		require.IsType(t, oapi.GetProductByID404JSONResponse{}, resp)
	})

	t.Run("should return 500 on generic error", func(t *testing.T) {
		handler, repo := setupProductHandlerTest(t)
		id := uuid.New()
		req := oapi.GetProductByIDRequestObject{Id: id.String()}

		repo.EXPECT().ReadByID(gomock.Any(), id).Return(domain.Product{}, errors.New("db timeout"))

		resp, err := handler.GetProductByID(t.Context(), req)
		require.NoError(t, err)
		require.IsType(t, oapi.GetProductByID500JSONResponse{}, resp)
	})
}

func TestServerHandler_EditProduct(t *testing.T) {
	t.Run("should return 200 with bumped version on success", func(t *testing.T) {
		handler, repo := setupProductHandlerTest(t)
		existing := existingProductForHandler(5)
		req := oapi.EditProductRequestObject{
			Id:   existing.ID.String(),
			Body: &oapi.UpdateProductRequest{Version: 5},
		}

		repo.EXPECT().ReadByID(gomock.Any(), existing.ID).Return(existing, nil)
		repo.EXPECT().Update(gomock.Any(), gomock.AssignableToTypeOf(domain.Product{})).
			DoAndReturn(func(_ context.Context, p domain.Product) error {
				require.Equal(t, int64(5), p.Version)
				return nil
			})

		resp, err := handler.EditProduct(t.Context(), req)
		require.NoError(t, err)
		require.IsType(t, oapi.EditProduct200JSONResponse{}, resp)

		jsonResp := resp.(oapi.EditProduct200JSONResponse)
		require.Equal(t, 6, jsonResp.Version)
	})

	t.Run("should apply name, description, and category when provided", func(t *testing.T) {
		handler, repo := setupProductHandlerTest(t)
		existing := existingProductForHandler(0)
		newName := "New Name"
		newDesc := "New Description"
		newCategory := "new-category"
		req := oapi.EditProductRequestObject{
			Id: existing.ID.String(),
			Body: &oapi.UpdateProductRequest{
				Name:        &newName,
				Description: &newDesc,
				Category:    &newCategory,
				Version:     0,
			},
		}

		repo.EXPECT().ReadByID(gomock.Any(), existing.ID).Return(existing, nil)
		repo.EXPECT().Update(gomock.Any(), gomock.AssignableToTypeOf(domain.Product{})).
			DoAndReturn(func(_ context.Context, p domain.Product) error {
				require.Equal(t, "New Name", p.Name)
				require.Equal(t, "New Description", p.Description)
				require.Equal(t, "new-category", p.Category)
				return nil
			})

		resp, err := handler.EditProduct(t.Context(), req)
		require.NoError(t, err)
		require.IsType(t, oapi.EditProduct200JSONResponse{}, resp)
	})

	t.Run("should convert price and stock pointers to int64", func(t *testing.T) {
		handler, repo := setupProductHandlerTest(t)
		existing := existingProductForHandler(0)
		newPrice := 2000
		newStock := 20
		req := oapi.EditProductRequestObject{
			Id: existing.ID.String(),
			Body: &oapi.UpdateProductRequest{
				PriceInCents: &newPrice,
				Stock:        &newStock,
				Version:      0,
			},
		}

		repo.EXPECT().ReadByID(gomock.Any(), existing.ID).Return(existing, nil)
		repo.EXPECT().Update(gomock.Any(), gomock.AssignableToTypeOf(domain.Product{})).
			DoAndReturn(func(_ context.Context, p domain.Product) error {
				require.Equal(t, int64(2000), p.PriceInCents)
				require.Equal(t, int64(20), p.Stock)
				return nil
			})

		resp, err := handler.EditProduct(t.Context(), req)
		require.NoError(t, err)
		require.IsType(t, oapi.EditProduct200JSONResponse{}, resp)
	})

	t.Run("should not touch omitted fields", func(t *testing.T) {
		handler, repo := setupProductHandlerTest(t)
		existing := existingProductForHandler(0)
		req := oapi.EditProductRequestObject{
			Id:   existing.ID.String(),
			Body: &oapi.UpdateProductRequest{Version: 0},
		}

		repo.EXPECT().ReadByID(gomock.Any(), existing.ID).Return(existing, nil)
		repo.EXPECT().Update(gomock.Any(), gomock.AssignableToTypeOf(domain.Product{})).
			DoAndReturn(func(_ context.Context, p domain.Product) error {
				require.Equal(t, "Original", p.Name)
				require.Equal(t, "Original description", p.Description)
				require.Equal(t, int64(1000), p.PriceInCents)
				require.Equal(t, "original", p.Category)
				require.Equal(t, int64(5), p.Stock)
				return nil
			})

		resp, err := handler.EditProduct(t.Context(), req)
		require.NoError(t, err)
		require.IsType(t, oapi.EditProduct200JSONResponse{}, resp)
	})

	t.Run("should return 400 on invalid UUID", func(t *testing.T) {
		handler, _ := setupProductHandlerTest(t)
		req := oapi.EditProductRequestObject{
			Id:   "not-a-uuid",
			Body: &oapi.UpdateProductRequest{Version: 0},
		}

		resp, err := handler.EditProduct(t.Context(), req)
		require.NoError(t, err)
		require.IsType(t, oapi.EditProduct400JSONResponse{}, resp)
	})

	t.Run("should return 400 on invalid product", func(t *testing.T) {
		handler, repo := setupProductHandlerTest(t)
		existing := existingProductForHandler(0)
		negPrice := -100
		req := oapi.EditProductRequestObject{
			Id: existing.ID.String(),
			Body: &oapi.UpdateProductRequest{
				PriceInCents: &negPrice,
				Version:      0,
			},
		}

		repo.EXPECT().ReadByID(gomock.Any(), existing.ID).Return(existing, nil)
		repo.EXPECT().Update(gomock.Any(), gomock.Any()).Times(0)

		resp, err := handler.EditProduct(t.Context(), req)
		require.NoError(t, err)
		require.IsType(t, oapi.EditProduct400JSONResponse{}, resp)
	})

	t.Run("should return 404 on not found", func(t *testing.T) {
		handler, repo := setupProductHandlerTest(t)
		id := uuid.New()
		req := oapi.EditProductRequestObject{
			Id:   id.String(),
			Body: &oapi.UpdateProductRequest{Version: 0},
		}

		repo.EXPECT().ReadByID(gomock.Any(), id).Return(domain.Product{}, domain.ErrProductNotFound)

		resp, err := handler.EditProduct(t.Context(), req)
		require.NoError(t, err)
		require.IsType(t, oapi.EditProduct404JSONResponse{}, resp)
	})

	t.Run("should return 409 on version conflict", func(t *testing.T) {
		handler, repo := setupProductHandlerTest(t)
		existing := existingProductForHandler(3)
		req := oapi.EditProductRequestObject{
			Id:   existing.ID.String(),
			Body: &oapi.UpdateProductRequest{Version: 3},
		}

		repo.EXPECT().ReadByID(gomock.Any(), existing.ID).Return(existing, nil)
		repo.EXPECT().Update(gomock.Any(), gomock.Any()).Return(domain.ErrProductVersionConflict)

		resp, err := handler.EditProduct(t.Context(), req)
		require.NoError(t, err)
		require.IsType(t, oapi.EditProduct409JSONResponse{}, resp)
	})

	t.Run("should return 500 on generic db error", func(t *testing.T) {
		handler, repo := setupProductHandlerTest(t)
		existing := existingProductForHandler(0)
		req := oapi.EditProductRequestObject{
			Id:   existing.ID.String(),
			Body: &oapi.UpdateProductRequest{Version: 0},
		}

		repo.EXPECT().ReadByID(gomock.Any(), existing.ID).Return(existing, nil)
		repo.EXPECT().Update(gomock.Any(), gomock.Any()).Return(errors.New("db timeout"))

		resp, err := handler.EditProduct(t.Context(), req)
		require.NoError(t, err)
		require.IsType(t, oapi.EditProduct500JSONResponse{}, resp)
	})
}

func TestServerHandler_DeleteProduct(t *testing.T) {
	t.Run("should return 204 on success", func(t *testing.T) {
		handler, repo := setupProductHandlerTest(t)
		id := uuid.New()
		req := oapi.DeleteProductRequestObject{Id: id.String()}

		repo.EXPECT().Delete(gomock.Any(), id).Return(nil)

		resp, err := handler.DeleteProduct(t.Context(), req)
		require.NoError(t, err)
		require.IsType(t, oapi.DeleteProduct204Response{}, resp)
	})

	t.Run("should return 400 on invalid UUID", func(t *testing.T) {
		handler, _ := setupProductHandlerTest(t)
		req := oapi.DeleteProductRequestObject{Id: "not-a-uuid"}

		resp, err := handler.DeleteProduct(t.Context(), req)
		require.NoError(t, err)
		require.IsType(t, oapi.DeleteProduct400JSONResponse{}, resp)
	})

	t.Run("should return 404 on not found", func(t *testing.T) {
		handler, repo := setupProductHandlerTest(t)
		id := uuid.New()
		req := oapi.DeleteProductRequestObject{Id: id.String()}

		repo.EXPECT().Delete(gomock.Any(), id).Return(domain.ErrProductNotFound)

		resp, err := handler.DeleteProduct(t.Context(), req)
		require.NoError(t, err)
		require.IsType(t, oapi.DeleteProduct404JSONResponse{}, resp)
	})

	t.Run("should return 500 on generic error", func(t *testing.T) {
		handler, repo := setupProductHandlerTest(t)
		id := uuid.New()
		req := oapi.DeleteProductRequestObject{Id: id.String()}

		repo.EXPECT().Delete(gomock.Any(), id).Return(errors.New("db error"))

		resp, err := handler.DeleteProduct(t.Context(), req)
		require.NoError(t, err)
		require.IsType(t, oapi.DeleteProduct500JSONResponse{}, resp)
	})
}

func TestServerHandler_ListProducts(t *testing.T) {
	t.Run("should use defaults when no query params provided", func(t *testing.T) {
		handler, repo := setupProductHandlerTest(t)
		req := oapi.ListProductsRequestObject{}

		repo.EXPECT().ListAll(gomock.Any(), int64(10), int64(0)).Return([]domain.Product{}, nil)

		resp, err := handler.ListProducts(t.Context(), req)
		require.NoError(t, err)
		require.IsType(t, oapi.ListProducts200JSONResponse{}, resp)
	})

	t.Run("should use provided limit", func(t *testing.T) {
		handler, repo := setupProductHandlerTest(t)
		limit := 5
		req := oapi.ListProductsRequestObject{
			Params: oapi.ListProductsParams{Limit: &limit},
		}

		repo.EXPECT().ListAll(gomock.Any(), int64(5), int64(0)).Return([]domain.Product{}, nil)

		resp, err := handler.ListProducts(t.Context(), req)
		require.NoError(t, err)
		require.IsType(t, oapi.ListProducts200JSONResponse{}, resp)
	})

	t.Run("should use provided offset", func(t *testing.T) {
		handler, repo := setupProductHandlerTest(t)
		offset := 50
		req := oapi.ListProductsRequestObject{
			Params: oapi.ListProductsParams{Offset: &offset},
		}

		repo.EXPECT().ListAll(gomock.Any(), int64(10), int64(50)).Return([]domain.Product{}, nil)

		resp, err := handler.ListProducts(t.Context(), req)
		require.NoError(t, err)
		require.IsType(t, oapi.ListProducts200JSONResponse{}, resp)
	})

	t.Run("should use both limit and offset", func(t *testing.T) {
		handler, repo := setupProductHandlerTest(t)
		limit := 20
		offset := 40
		req := oapi.ListProductsRequestObject{
			Params: oapi.ListProductsParams{Limit: &limit, Offset: &offset},
		}

		repo.EXPECT().ListAll(gomock.Any(), int64(20), int64(40)).Return([]domain.Product{}, nil)

		resp, err := handler.ListProducts(t.Context(), req)
		require.NoError(t, err)
		require.IsType(t, oapi.ListProducts200JSONResponse{}, resp)
	})

	t.Run("should pass limit through unchanged (capping is service responsibility)", func(t *testing.T) {
		handler, repo := setupProductHandlerTest(t)
		limit := 200
		req := oapi.ListProductsRequestObject{
			Params: oapi.ListProductsParams{Limit: &limit},
		}

		repo.EXPECT().ListAll(gomock.Any(), int64(100), int64(0)).Return([]domain.Product{}, nil)

		resp, err := handler.ListProducts(t.Context(), req)
		require.NoError(t, err)
		require.IsType(t, oapi.ListProducts200JSONResponse{}, resp)
	})

	t.Run("should return products in response", func(t *testing.T) {
		handler, repo := setupProductHandlerTest(t)
		product := existingProductForHandler(2)
		req := oapi.ListProductsRequestObject{}

		repo.EXPECT().ListAll(gomock.Any(), gomock.Any(), gomock.Any()).
			Return([]domain.Product{product}, nil)

		resp, err := handler.ListProducts(t.Context(), req)
		require.NoError(t, err)
		require.IsType(t, oapi.ListProducts200JSONResponse{}, resp)

		jsonResp := resp.(oapi.ListProducts200JSONResponse)
		require.Len(t, jsonResp, 1)
		require.Equal(t, product.ID.String(), jsonResp[0].Id)
		require.Equal(t, 2, jsonResp[0].Version)
	})

	t.Run("should return 400 on invalid input (limit 0)", func(t *testing.T) {
		handler, _ := setupProductHandlerTest(t)
		limit := 0
		req := oapi.ListProductsRequestObject{
			Params: oapi.ListProductsParams{Limit: &limit},
		}

		resp, err := handler.ListProducts(t.Context(), req)
		require.NoError(t, err)
		require.IsType(t, oapi.ListProducts400JSONResponse{}, resp)
	})

	t.Run("should return 400 on invalid input (negative offset)", func(t *testing.T) {
		handler, _ := setupProductHandlerTest(t)
		offset := -1
		req := oapi.ListProductsRequestObject{
			Params: oapi.ListProductsParams{Offset: &offset},
		}

		resp, err := handler.ListProducts(t.Context(), req)
		require.NoError(t, err)
		require.IsType(t, oapi.ListProducts400JSONResponse{}, resp)
	})

	t.Run("should return 500 on generic db error", func(t *testing.T) {
		handler, repo := setupProductHandlerTest(t)
		req := oapi.ListProductsRequestObject{}

		repo.EXPECT().ListAll(gomock.Any(), gomock.Any(), gomock.Any()).Return(nil, errors.New("db error"))

		resp, err := handler.ListProducts(t.Context(), req)
		require.NoError(t, err)
		require.IsType(t, oapi.ListProducts500JSONResponse{}, resp)
	})
}

func TestServerHandler_ListProductsByName(t *testing.T) {
	t.Run("should return 200 with products", func(t *testing.T) {
		handler, repo := setupProductHandlerTest(t)
		product := existingProductForHandler(0)
		req := oapi.ListProductsByNameRequestObject{
			Params: oapi.ListProductsByNameParams{Name: "Original"},
		}

		repo.EXPECT().ListByName(gomock.Any(), "Original").
			Return([]domain.Product{product}, nil)

		resp, err := handler.ListProductsByName(t.Context(), req)
		require.NoError(t, err)
		require.IsType(t, oapi.ListProductsByName200JSONResponse{}, resp)

		jsonResp := resp.(oapi.ListProductsByName200JSONResponse)
		require.Len(t, jsonResp, 1)
		require.Equal(t, "Original", jsonResp[0].Name)
	})

	t.Run("should return 200 with empty list when no match", func(t *testing.T) {
		handler, repo := setupProductHandlerTest(t)
		req := oapi.ListProductsByNameRequestObject{
			Params: oapi.ListProductsByNameParams{Name: "Nonexistent"},
		}

		repo.EXPECT().ListByName(gomock.Any(), "Nonexistent").
			Return([]domain.Product{}, nil)

		resp, err := handler.ListProductsByName(t.Context(), req)
		require.NoError(t, err)
		require.IsType(t, oapi.ListProductsByName200JSONResponse{}, resp)

		jsonResp := resp.(oapi.ListProductsByName200JSONResponse)
		require.Empty(t, jsonResp)
	})

	t.Run("should return 400 on invalid input (whitespace-only name)", func(t *testing.T) {
		handler, _ := setupProductHandlerTest(t)
		req := oapi.ListProductsByNameRequestObject{
			Params: oapi.ListProductsByNameParams{Name: "   "},
		}

		resp, err := handler.ListProductsByName(t.Context(), req)
		require.NoError(t, err)
		require.IsType(t, oapi.ListProductsByName400JSONResponse{}, resp)
	})

	t.Run("should return 500 on generic db error", func(t *testing.T) {
		handler, repo := setupProductHandlerTest(t)
		req := oapi.ListProductsByNameRequestObject{
			Params: oapi.ListProductsByNameParams{Name: "Original"},
		}

		repo.EXPECT().ListByName(gomock.Any(), "Original").Return(nil, errors.New("db error"))

		resp, err := handler.ListProductsByName(t.Context(), req)
		require.NoError(t, err)
		require.IsType(t, oapi.ListProductsByName500JSONResponse{}, resp)
	})
}
