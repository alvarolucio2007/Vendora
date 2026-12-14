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
	orderSvc := service.NewOrderService(orderRepo)
	handler := api.NewServerHandler(*userSvc, *orderSvc)
	return handler, userRepo, hasher, auth
}

func TestServerHandler_RegisterUser(t *testing.T) {
	t.Run("should return 201 on success", func(t *testing.T) {
		handler, repo, hasher, _ := setupHandlerTest(t)
		req := api.RegisterUserRequestObject{
			Body: &api.RegisterUserJSONRequestBody{
				Name: "John", Cpf: "52998224725", Email: "john@example.com", Password: "password",
			},
		}
		hasher.EXPECT().Hash("password").Return("hashed", nil)
		repo.EXPECT().Create(gomock.Any(), gomock.Any()).Return(nil)
		resp, err := handler.RegisterUser(t.Context(), req)
		require.NoError(t, err)
		require.IsType(t, api.RegisterUser201JSONResponse(""), resp)
	})

	t.Run("should return 400 on invalid email", func(t *testing.T) {
		handler, _, _, _ := setupHandlerTest(t)
		req := api.RegisterUserRequestObject{
			Body: &api.RegisterUserJSONRequestBody{
				Name: "John", Cpf: "52998224725", Email: "invalid-email", Password: "password",
			},
		}
		resp, err := handler.RegisterUser(t.Context(), req)
		require.NoError(t, err)
		require.IsType(t, api.RegisterUser400JSONResponse{}, resp)
	})

	t.Run("should return 400 on invalid cpf", func(t *testing.T) {
		handler, _, _, _ := setupHandlerTest(t)
		req := api.RegisterUserRequestObject{
			Body: &api.RegisterUserJSONRequestBody{
				Name: "John", Cpf: "123", Email: "john@example.com", Password: "password",
			},
		}
		resp, err := handler.RegisterUser(t.Context(), req)
		require.NoError(t, err)
		require.IsType(t, api.RegisterUser400JSONResponse{}, resp)
	})

	t.Run("should return 400 on empty payload fields", func(t *testing.T) {
		handler, _, _, _ := setupHandlerTest(t)
		req := api.RegisterUserRequestObject{
			Body: &api.RegisterUserJSONRequestBody{},
		}
		resp, err := handler.RegisterUser(t.Context(), req)
		require.NoError(t, err)
		require.IsType(t, api.RegisterUser400JSONResponse{}, resp)
	})

	t.Run("should return 409 on duplicate email", func(t *testing.T) {
		handler, repo, hasher, _ := setupHandlerTest(t)
		req := api.RegisterUserRequestObject{
			Body: &api.RegisterUserJSONRequestBody{
				Name: "John", Cpf: "52998224725", Email: "john@example.com", Password: "password",
			},
		}
		hasher.EXPECT().Hash("password").Return("hashed", nil)
		repo.EXPECT().Create(gomock.Any(), gomock.Any()).Return(domain.ErrEmailAlreadyExists)
		resp, err := handler.RegisterUser(t.Context(), req)
		require.NoError(t, err)
		require.IsType(t, api.RegisterUser409JSONResponse{}, resp)
	})

	t.Run("should return 409 on duplicate cpf", func(t *testing.T) {
		handler, repo, hasher, _ := setupHandlerTest(t)
		req := api.RegisterUserRequestObject{
			Body: &api.RegisterUserJSONRequestBody{
				Name: "John", Cpf: "52998224725", Email: "john@example.com", Password: "password",
			},
		}
		hasher.EXPECT().Hash("password").Return("hashed", nil)
		repo.EXPECT().Create(gomock.Any(), gomock.Any()).Return(domain.ErrCPFAlreadyExists)
		resp, err := handler.RegisterUser(t.Context(), req)
		require.NoError(t, err)
		require.IsType(t, api.RegisterUser409JSONResponse{}, resp)
	})

	t.Run("should return 500 on db failure", func(t *testing.T) {
		handler, repo, hasher, _ := setupHandlerTest(t)
		req := api.RegisterUserRequestObject{
			Body: &api.RegisterUserJSONRequestBody{
				Name: "John", Cpf: "52998224725", Email: "john@example.com", Password: "password",
			},
		}
		hasher.EXPECT().Hash("password").Return("hashed", nil)
		repo.EXPECT().Create(gomock.Any(), gomock.Any()).Return(errors.New("db connection lost"))
		resp, err := handler.RegisterUser(t.Context(), req)
		require.NoError(t, err)
		require.IsType(t, api.RegisterUser500JSONResponse{}, resp)
	})
}

func TestServerHandler_GetUserByID(t *testing.T) {
	t.Run("should return 400 on invalid UUID", func(t *testing.T) {
		handler, _, _, _ := setupHandlerTest(t)
		req := api.GetUserByIDRequestObject{Id: "invalid-uuid"}
		resp, err := handler.GetUserByID(t.Context(), req)
		require.NoError(t, err)
		require.IsType(t, api.GetUserByID400JSONResponse{}, resp)
	})

	t.Run("should return 200 with user data", func(t *testing.T) {
		handler, repo, _, _ := setupHandlerTest(t)
		id := uuid.New()
		req := api.GetUserByIDRequestObject{Id: id.String()}
		repo.EXPECT().GetByID(gomock.Any(), id).Return(domain.User{
			ID: id, Name: "John", Email: "john@example.com", CPF: "52998224725",
		}, nil)
		resp, err := handler.GetUserByID(t.Context(), req)
		require.NoError(t, err)
		require.IsType(t, api.GetUserByID200JSONResponse{}, resp)
		jsonResp := resp.(api.GetUserByID200JSONResponse)
		require.Equal(t, "John", jsonResp.Name)
		require.Equal(t, "john@example.com", jsonResp.Email)
	})

	t.Run("should return 404 on not found", func(t *testing.T) {
		handler, repo, _, _ := setupHandlerTest(t)
		id := uuid.New()
		req := api.GetUserByIDRequestObject{Id: id.String()}
		repo.EXPECT().GetByID(gomock.Any(), id).Return(domain.User{}, domain.ErrNotFound)
		resp, err := handler.GetUserByID(t.Context(), req)
		require.NoError(t, err)
		require.IsType(t, api.GetUserByID404JSONResponse{}, resp)
	})

	t.Run("should return 500 on db failure", func(t *testing.T) {
		handler, repo, _, _ := setupHandlerTest(t)
		id := uuid.New()
		req := api.GetUserByIDRequestObject{Id: id.String()}
		repo.EXPECT().GetByID(gomock.Any(), id).Return(domain.User{}, errors.New("db timeout"))
		resp, err := handler.GetUserByID(t.Context(), req)
		require.NoError(t, err)
		require.IsType(t, api.GetUserByID500JSONResponse{}, resp)
	})
}

func TestServerHandler_GetUserEmailEmail(t *testing.T) {
	t.Run("should return 200 with user data", func(t *testing.T) {
		handler, repo, _, _ := setupHandlerTest(t)
		req := api.GetUserEmailEmailRequestObject{Email: "john@example.com"}
		repo.EXPECT().GetByEmail(gomock.Any(), "john@example.com").Return(domain.User{
			ID: uuid.New(), Name: "John", Email: "john@example.com", CPF: "52998224725",
		}, nil)
		resp, err := handler.GetUserEmailEmail(t.Context(), req)
		require.NoError(t, err)
		require.IsType(t, api.GetUserEmailEmail200JSONResponse{}, resp)
	})

	t.Run("should return 400 on invalid email", func(t *testing.T) {
		handler, _, _, _ := setupHandlerTest(t)
		req := api.GetUserEmailEmailRequestObject{Email: "invalid-email"}
		resp, err := handler.GetUserEmailEmail(t.Context(), req)
		require.NoError(t, err)
		require.IsType(t, api.GetUserEmailEmail400JSONResponse{}, resp)
	})

	t.Run("should return 404 on not found", func(t *testing.T) {
		handler, repo, _, _ := setupHandlerTest(t)
		req := api.GetUserEmailEmailRequestObject{Email: "john@example.com"}
		repo.EXPECT().GetByEmail(gomock.Any(), "john@example.com").Return(domain.User{}, domain.ErrNotFound)
		resp, err := handler.GetUserEmailEmail(t.Context(), req)
		require.NoError(t, err)
		require.IsType(t, api.GetUserEmailEmail404JSONResponse{}, resp)
	})

	t.Run("should return 500 on db failure", func(t *testing.T) {
		handler, repo, _, _ := setupHandlerTest(t)
		req := api.GetUserEmailEmailRequestObject{Email: "john@example.com"}
		repo.EXPECT().GetByEmail(gomock.Any(), "john@example.com").Return(domain.User{}, errors.New("db panic"))
		resp, err := handler.GetUserEmailEmail(t.Context(), req)
		require.NoError(t, err)
		require.IsType(t, api.GetUserEmailEmail500JSONResponse{}, resp)
	})
}

func TestServerHandler_EditUser(t *testing.T) {
	t.Run("should return 400 on invalid UUID", func(t *testing.T) {
		handler, _, _, _ := setupHandlerTest(t)
		req := api.EditUserRequestObject{Id: "invalid-uuid", Body: &api.EditUserJSONRequestBody{}}
		resp, err := handler.EditUser(t.Context(), req)
		require.NoError(t, err)
		require.IsType(t, api.EditUser400JSONResponse{}, resp)
	})

	t.Run("should return 400 on invalid email payload", func(t *testing.T) {
		handler, _, _, _ := setupHandlerTest(t)
		invalidEmail := types.Email("invalid-email")
		req := api.EditUserRequestObject{
			Id: uuid.New().String(),
			Body: &api.EditUserJSONRequestBody{
				Email: &invalidEmail,
			},
		}
		resp, err := handler.EditUser(t.Context(), req)
		require.NoError(t, err)
		require.IsType(t, api.EditUser400JSONResponse{}, resp)
	})

	t.Run("should return 204 on success", func(t *testing.T) {
		handler, repo, hasher, _ := setupHandlerTest(t)
		id := uuid.New()
		name := "New Name"
		pass := "new-pass"
		req := api.EditUserRequestObject{
			Id: id.String(),
			Body: &api.EditUserJSONRequestBody{
				Name:     &name,
				Password: &pass,
			},
		}
		repo.EXPECT().Update(gomock.Any(), gomock.Any()).Return(nil)
		hasher.EXPECT().Hash(pass).Return("hashed", nil)
		resp, err := handler.EditUser(t.Context(), req)
		require.NoError(t, err)
		require.IsType(t, api.EditUser204Response{}, resp)
	})

	t.Run("should return 204 on empty body (no-op update)", func(t *testing.T) {
		handler, repo, _, _ := setupHandlerTest(t)
		id := uuid.New()
		req := api.EditUserRequestObject{
			Id:   id.String(),
			Body: &api.EditUserJSONRequestBody{},
		}
		repo.EXPECT().Update(gomock.Any(), gomock.Any()).Return(nil)
		resp, err := handler.EditUser(t.Context(), req)
		require.NoError(t, err)
		require.IsType(t, api.EditUser204Response{}, resp)
	})

	t.Run("should pass the correct payload to service", func(t *testing.T) {
		handler, repo, _, _ := setupHandlerTest(t)
		id := uuid.New()
		email := types.Email("new@example.com")
		req := api.EditUserRequestObject{
			Id: id.String(),
			Body: &api.EditUserJSONRequestBody{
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
		require.IsType(t, api.EditUser204Response{}, resp)
	})

	t.Run("should return 404 on not found", func(t *testing.T) {
		handler, repo, _, _ := setupHandlerTest(t)
		id := uuid.New()
		name := "New Name"
		req := api.EditUserRequestObject{
			Id: id.String(),
			Body: &api.EditUserJSONRequestBody{
				Name: &name,
			},
		}
		repo.EXPECT().Update(gomock.Any(), gomock.Any()).Return(domain.ErrNotFound)
		resp, err := handler.EditUser(t.Context(), req)
		require.NoError(t, err)
		require.IsType(t, api.EditUser404JSONResponse{}, resp)
	})

	t.Run("should return 409 on duplicate email", func(t *testing.T) {
		handler, repo, _, _ := setupHandlerTest(t)
		email := types.Email("duplicate@example.com")
		req := api.EditUserRequestObject{
			Id: uuid.New().String(),
			Body: &api.EditUserJSONRequestBody{
				Email: &email,
			},
		}
		repo.EXPECT().Update(gomock.Any(), gomock.Any()).Return(domain.ErrEmailAlreadyExists)
		resp, err := handler.EditUser(t.Context(), req)
		require.NoError(t, err)
		require.IsType(t, api.EditUser409JSONResponse{}, resp)
	})

	t.Run("should return 500 on db failure", func(t *testing.T) {
		handler, repo, _, _ := setupHandlerTest(t)
		id := uuid.New()
		name := "New Name"
		req := api.EditUserRequestObject{
			Id: id.String(),
			Body: &api.EditUserJSONRequestBody{
				Name: &name,
			},
		}
		repo.EXPECT().Update(gomock.Any(), gomock.Any()).Return(errors.New("db deadlock"))
		resp, err := handler.EditUser(t.Context(), req)
		require.NoError(t, err)
		require.IsType(t, api.EditUser500JSONResponse{}, resp)
	})
}

func TestServerHandler_DeleteUser(t *testing.T) {
	t.Run("should return 400 on invalid UUID", func(t *testing.T) {
		handler, _, _, _ := setupHandlerTest(t)
		req := api.DeleteUserRequestObject{Id: "invalid"}
		resp, err := handler.DeleteUser(t.Context(), req)
		require.NoError(t, err)
		require.IsType(t, api.DeleteUser400JSONResponse{}, resp)
	})

	t.Run("should return 204 on success", func(t *testing.T) {
		handler, repo, _, _ := setupHandlerTest(t)
		id := uuid.New()
		req := api.DeleteUserRequestObject{Id: id.String()}
		repo.EXPECT().Delete(gomock.Any(), id).Return(nil)
		resp, err := handler.DeleteUser(t.Context(), req)
		require.NoError(t, err)
		require.IsType(t, api.DeleteUser204Response{}, resp)
	})

	t.Run("should return 404 on not found", func(t *testing.T) {
		handler, repo, _, _ := setupHandlerTest(t)
		id := uuid.New()
		req := api.DeleteUserRequestObject{Id: id.String()}
		repo.EXPECT().Delete(gomock.Any(), id).Return(domain.ErrNotFound)
		resp, err := handler.DeleteUser(t.Context(), req)
		require.NoError(t, err)
		require.IsType(t, api.DeleteUser404JSONResponse{}, resp)
	})

	t.Run("should return 500 on db failure", func(t *testing.T) {
		handler, repo, _, _ := setupHandlerTest(t)
		id := uuid.New()
		req := api.DeleteUserRequestObject{Id: id.String()}
		repo.EXPECT().Delete(gomock.Any(), id).Return(errors.New("fk constraint"))
		resp, err := handler.DeleteUser(t.Context(), req)
		require.NoError(t, err)
		require.IsType(t, api.DeleteUser500JSONResponse{}, resp)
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
	orderSvc := service.NewOrderService(orderRepo)

	handler := api.NewServerHandler(*userSvc, *orderSvc)

	return handler, orderRepo
}

func TestServerHandler_AddOrder(t *testing.T) {
	validBody := &api.AddOrderJSONRequestBody{
		UserId:     uuid.New().String(),
		Status:     "pending",
		TotalCents: 5000,
		Items: []api.OrderItem{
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
		req := api.AddOrderRequestObject{Body: validBody}

		repo.EXPECT().CreateOrder(gomock.Any(), gomock.AssignableToTypeOf(domain.Order{})).Return(nil)

		resp, err := handler.AddOrder(t.Context(), req)
		require.NoError(t, err)
		require.IsType(t, api.AddOrder201JSONResponse(""), resp)
	})

	t.Run("should return 400 on invalid user ID", func(t *testing.T) {
		handler, _ := setupOrderHandlerTest(t)
		invalidBody := *validBody
		invalidBody.UserId = "invalid-uuid"
		req := api.AddOrderRequestObject{Body: &invalidBody}

		resp, err := handler.AddOrder(t.Context(), req)
		require.NoError(t, err)
		require.IsType(t, api.AddOrder400JSONResponse{}, resp)
	})

	t.Run("should return 400 on invalid product ID", func(t *testing.T) {
		handler, _ := setupOrderHandlerTest(t)
		invalidBody := *validBody
		invalidBody.Items = []api.OrderItem{
			{ProductId: "invalid-uuid", Quantity: 1, UnitPriceCents: 100},
		}
		req := api.AddOrderRequestObject{Body: &invalidBody}

		resp, err := handler.AddOrder(t.Context(), req)
		require.NoError(t, err)
		require.IsType(t, api.AddOrder400JSONResponse{}, resp)
	})

	t.Run("should return 400 on invalid status", func(t *testing.T) {
		handler, _ := setupOrderHandlerTest(t)
		invalidBody := *validBody
		invalidBody.Status = "invalid-status"
		req := api.AddOrderRequestObject{Body: &invalidBody}

		resp, err := handler.AddOrder(t.Context(), req)
		require.NoError(t, err)
		require.IsType(t, api.AddOrder400JSONResponse{}, resp)
	})

	t.Run("should return 201 with empty items list", func(t *testing.T) {
		handler, repo := setupOrderHandlerTest(t)
		emptyItemsBody := *validBody
		emptyItemsBody.Items = []api.OrderItem{}
		req := api.AddOrderRequestObject{Body: &emptyItemsBody}

		repo.EXPECT().CreateOrder(gomock.Any(), gomock.Any()).Return(nil)

		resp, err := handler.AddOrder(t.Context(), req)
		require.NoError(t, err)
		require.IsType(t, api.AddOrder201JSONResponse(""), resp)
	})

	t.Run("should return 400 on negative total_cents", func(t *testing.T) {
		handler, _ := setupOrderHandlerTest(t)
		negativeBody := *validBody
		negativeBody.TotalCents = -100
		req := api.AddOrderRequestObject{Body: &negativeBody}


		resp, err := handler.AddOrder(t.Context(), req)
		require.NoError(t, err)
		require.IsType(t, api.AddOrder400JSONResponse{}, resp)
	})

	t.Run("should return 500 on service failure", func(t *testing.T) {
		handler, repo := setupOrderHandlerTest(t)
		req := api.AddOrderRequestObject{Body: validBody}

		repo.EXPECT().CreateOrder(gomock.Any(), gomock.Any()).Return(errors.New("db connection lost"))

		resp, err := handler.AddOrder(t.Context(), req)
		require.Error(t, err)
		require.IsType(t, api.AddOrder500JSONResponse{}, resp)
	})
}

func TestServerHandler_DeleteOrder(t *testing.T) {
	t.Run("should return 400 on invalid UUID", func(t *testing.T) {
		handler, _ := setupOrderHandlerTest(t)
		req := api.DeleteOrderRequestObject{Id: "invalid-uuid"}

		resp, err := handler.DeleteOrder(t.Context(), req)
		require.NoError(t, err)
		require.IsType(t, api.DeleteOrder400JSONResponse{}, resp)
	})

	t.Run("should return 204 on success", func(t *testing.T) {
		handler, repo := setupOrderHandlerTest(t)
		id := uuid.New()
		req := api.DeleteOrderRequestObject{Id: id.String()}

		repo.EXPECT().DeleteOrder(gomock.Any(), id).Return(nil)

		resp, err := handler.DeleteOrder(t.Context(), req)
		require.NoError(t, err)
		require.IsType(t, api.DeleteOrder204Response{}, resp)
	})

	t.Run("should return 404 on not found", func(t *testing.T) {
		handler, repo := setupOrderHandlerTest(t)
		id := uuid.New()
		req := api.DeleteOrderRequestObject{Id: id.String()}

		repo.EXPECT().DeleteOrder(gomock.Any(), id).Return(domain.ErrNotFound)

		resp, err := handler.DeleteOrder(t.Context(), req)
		require.NoError(t, err)
		require.IsType(t, api.DeleteOrder404JSONResponse{}, resp)
	})

	t.Run("should return 500 on db failure", func(t *testing.T) {
		handler, repo := setupOrderHandlerTest(t)
		id := uuid.New()
		req := api.DeleteOrderRequestObject{Id: id.String()}

		repo.EXPECT().DeleteOrder(gomock.Any(), id).Return(errors.New("fk constraint"))

		resp, err := handler.DeleteOrder(t.Context(), req)
		require.NoError(t, err)
		require.IsType(t, api.DeleteOrder500JSONResponse{}, resp)
	})
}

func TestServerHandler_EditOrder(t *testing.T) {
	t.Run("should return 400 on invalid UUID", func(t *testing.T) {
		handler, _ := setupOrderHandlerTest(t)
		req := api.EditOrderRequestObject{Id: "invalid-uuid", Body: &api.EditOrderJSONRequestBody{}}

		resp, err := handler.EditOrder(t.Context(), req)
		require.NoError(t, err)
		require.IsType(t, api.EditOrder400JSONResponse{}, resp)
	})

	t.Run("should return 400 on invalid user ID", func(t *testing.T) {
		handler, _ := setupOrderHandlerTest(t)
		req := api.EditOrderRequestObject{
			Id: uuid.New().String(),
			Body: &api.EditOrderJSONRequestBody{
				UserId: "invalid-uuid",
			},
		}

		resp, err := handler.EditOrder(t.Context(), req)
		require.NoError(t, err)
		require.IsType(t, api.EditOrder400JSONResponse{}, resp)
	})

	t.Run("should return 400 on invalid status", func(t *testing.T) {
		handler, _ := setupOrderHandlerTest(t)
		req := api.EditOrderRequestObject{
			Id: uuid.New().String(),
			Body: &api.EditOrderJSONRequestBody{
				Status: "invalid-status",
			},
		}

		resp, err := handler.EditOrder(t.Context(), req)
		require.NoError(t, err)
		require.IsType(t, api.EditOrder400JSONResponse{}, resp)
	})

	t.Run("should return 204 on success", func(t *testing.T) {
		handler, repo := setupOrderHandlerTest(t)
		id := uuid.New()
		req := api.EditOrderRequestObject{
			Id: id.String(),
			Body: &api.EditOrderJSONRequestBody{
				Status:     "paid",
				TotalCents: 1500,
			},
		}

		repo.EXPECT().UpdateOrder(gomock.Any(), gomock.AssignableToTypeOf(domain.Order{})).Return(nil)

		resp, err := handler.EditOrder(t.Context(), req)
		require.NoError(t, err)
		require.IsType(t, api.EditOrder204Response{}, resp)
	})

	t.Run("should return 204 on empty body (no-op update)", func(t *testing.T) {
		handler, repo := setupOrderHandlerTest(t)
		id := uuid.New()
		req := api.EditOrderRequestObject{
			Id:   id.String(),
			Body: &api.EditOrderJSONRequestBody{},
		}

		repo.EXPECT().UpdateOrder(gomock.Any(), gomock.Any()).Return(nil)

		resp, err := handler.EditOrder(t.Context(), req)
		require.NoError(t, err)
		require.IsType(t, api.EditOrder204Response{}, resp)
	})

	t.Run("should return 404 on not found", func(t *testing.T) {
		handler, repo := setupOrderHandlerTest(t)
		id := uuid.New()
		req := api.EditOrderRequestObject{
			Id: id.String(),
			Body: &api.EditOrderJSONRequestBody{
				Status: "cancelled",
			},
		}

		repo.EXPECT().UpdateOrder(gomock.Any(), gomock.Any()).Return(domain.ErrNotFound)

		resp, err := handler.EditOrder(t.Context(), req)
		require.NoError(t, err)
		require.IsType(t, api.EditOrder404JSONResponse{}, resp)
	})

	t.Run("should return 500 on db failure", func(t *testing.T) {
		handler, repo := setupOrderHandlerTest(t)
		id := uuid.New()
		req := api.EditOrderRequestObject{
			Id: id.String(),
			Body: &api.EditOrderJSONRequestBody{
				TotalCents: 100,
			},
		}

		repo.EXPECT().UpdateOrder(gomock.Any(), gomock.Any()).Return(errors.New("db deadlock"))

		resp, err := handler.EditOrder(t.Context(), req)
		require.NoError(t, err)
		require.IsType(t, api.EditOrder500JSONResponse{}, resp)
	})
}

func TestServerHandler_GetOrderByID(t *testing.T) {
	t.Run("should return 400 on invalid UUID", func(t *testing.T) {
		handler, _ := setupOrderHandlerTest(t)
		req := api.GetOrderByIDRequestObject{Id: "invalid-uuid"}

		resp, err := handler.GetOrderByID(t.Context(), req)
		require.NoError(t, err)
		require.IsType(t, api.GetOrderByID400JSONResponse{}, resp)
	})

	t.Run("should return 200 with order data", func(t *testing.T) {
		handler, repo := setupOrderHandlerTest(t)
		id := uuid.New()
		userID := uuid.New()
		now := time.Now()

		req := api.GetOrderByIDRequestObject{Id: id.String()}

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
		require.IsType(t, api.GetOrderByID200JSONResponse{}, resp)

		jsonResp := resp.(api.GetOrderByID200JSONResponse)
		require.Equal(t, id.String(), jsonResp.Id)
		require.Equal(t, userID.String(), jsonResp.UserId)
		require.Equal(t, "pending", jsonResp.Status)
		require.Len(t, jsonResp.Items, 1)
	})

	t.Run("should return 404 on not found", func(t *testing.T) {
		handler, repo := setupOrderHandlerTest(t)
		id := uuid.New()
		req := api.GetOrderByIDRequestObject{Id: id.String()}

		repo.EXPECT().GetOrderByID(gomock.Any(), id).Return(domain.Order{}, domain.ErrNotFound)

		resp, err := handler.GetOrderByID(t.Context(), req)
		require.NoError(t, err)
		require.IsType(t, api.GetOrderByID404JSONResponse{}, resp)
	})

	t.Run("should return 500 on db failure", func(t *testing.T) {
		handler, repo := setupOrderHandlerTest(t)
		id := uuid.New()
		req := api.GetOrderByIDRequestObject{Id: id.String()}

		repo.EXPECT().GetOrderByID(gomock.Any(), id).Return(domain.Order{}, errors.New("db timeout"))

		resp, err := handler.GetOrderByID(t.Context(), req)
		require.NoError(t, err)
		require.IsType(t, api.GetOrderByID500JSONResponse{}, resp)
	})
}

func TestServerHandler_GetOrdersUserId(t *testing.T) {
	t.Run("should return 400 on invalid UUID", func(t *testing.T) {
		handler, _ := setupOrderHandlerTest(t)
		req := api.GetOrdersUserIdRequestObject{Id: "invalid-uuid"}

		resp, err := handler.GetOrdersUserId(t.Context(), req)
		require.NoError(t, err)
		require.IsType(t, api.GetOrdersUserId400JSONResponse{}, resp)
	})

	t.Run("should return 200 with orders list", func(t *testing.T) {
		handler, repo := setupOrderHandlerTest(t)
		userID := uuid.New()
		req := api.GetOrdersUserIdRequestObject{Id: userID.String()}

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
		require.IsType(t, api.GetOrdersUserId200JSONResponse{}, resp)

		jsonResp := resp.(api.GetOrdersUserId200JSONResponse)
		require.Len(t, jsonResp, 1)
		require.Equal(t, "paid", jsonResp[0].Status)
	})

	t.Run("should return 200 with empty list on no orders", func(t *testing.T) {
		handler, repo := setupOrderHandlerTest(t)
		userID := uuid.New()
		req := api.GetOrdersUserIdRequestObject{Id: userID.String()}

		repo.EXPECT().GetOrdersByUserID(gomock.Any(), userID).Return([]domain.Order{}, nil)

		resp, err := handler.GetOrdersUserId(t.Context(), req)
		require.NoError(t, err)
		require.IsType(t, api.GetOrdersUserId200JSONResponse{}, resp)

		jsonResp := resp.(api.GetOrdersUserId200JSONResponse)
		require.NotNil(t, jsonResp)
		require.Empty(t, jsonResp)
	})

	t.Run("should return 500 on db failure", func(t *testing.T) {
		handler, repo := setupOrderHandlerTest(t)
		userID := uuid.New()
		req := api.GetOrdersUserIdRequestObject{Id: userID.String()}

		repo.EXPECT().GetOrdersByUserID(gomock.Any(), userID).Return(nil, errors.New("db crash"))

		resp, err := handler.GetOrdersUserId(t.Context(), req)
		require.NoError(t, err)
		require.IsType(t, api.GetOrdersUserId500JSONResponse{}, resp)
	})
}
