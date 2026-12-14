package api_test

import (
	"context"
	"errors"
	"testing"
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
