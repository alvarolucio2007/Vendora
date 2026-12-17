package service_test

import (
	"context"
	"errors"
	"testing"
	"uuid"

	"github.com/stretchr/testify/require"
	"go.uber.org/mock/gomock"

	"github.com/alvarolucio2007/vendora/internal/domain"
	"github.com/alvarolucio2007/vendora/internal/mocks"
	ports "github.com/alvarolucio2007/vendora/internal/ports/outbound"
	"github.com/alvarolucio2007/vendora/internal/service"
)

func setupTest(t *testing.T) (*service.UserService, *mocks.MockUserRepository, *mocks.MockHasher, *mocks.MockAuthenticator) {
	t.Helper()
	ctrl := gomock.NewController(t)
	repo := mocks.NewMockUserRepository(ctrl)
	hasher := mocks.NewMockHasher(ctrl)
	auth := mocks.NewMockAuthenticator(ctrl)
	return service.NewUserService(repo, hasher, auth), repo, hasher, auth
}

func TestUserService_CreateNewUser(t *testing.T) {
	validPayload := service.CreateUserPayload{
		Name:     "Alice",
		CPF:      "52998224725",
		Email:    "alice@example.com",
		Password: "plain-password",
	}

	t.Run("should hash password and persist user", func(t *testing.T) {
		svc, repo, hasher, _ := setupTest(t)

		hasher.EXPECT().Hash("plain-password").Return("hashed", nil)

		var userId uuid.UUID
		repo.EXPECT().Create(gomock.Any(), gomock.AssignableToTypeOf(domain.User{})).DoAndReturn(
			func(_ context.Context, u domain.User) error {
				require.Equal(t, "Alice", u.Name)
				require.Equal(t, "alice@example.com", u.Email.String())
				require.Equal(t, "hashed", string(u.PasswordHash))
				require.NotEqual(t, uuid.Nil(), u.ID)
				userId = u.ID
				return nil
			},
		)

		str, err := svc.CreateNewUser(context.Background(), validPayload)
		require.Equal(t, str, userId.String())
		require.NoError(t, err)
	})

	t.Run("should fail on invalid CPF and not hit hasher or repo", func(t *testing.T) {
		svc, repo, hasher, _ := setupTest(t)

		invalidPayload := validPayload
		invalidPayload.CPF = "12345"

		hasher.EXPECT().Hash(gomock.Any()).Times(0)
		repo.EXPECT().Create(gomock.Any(), gomock.Any()).Times(0)

		_, err := svc.CreateNewUser(context.Background(), invalidPayload)
		require.Error(t, err)
	})

	t.Run("should fail on invalid Email and not hit hasher or repo", func(t *testing.T) {
		svc, repo, hasher, _ := setupTest(t)

		invalidPayload := validPayload
		invalidPayload.Email = "not-an-email"

		hasher.EXPECT().Hash(gomock.Any()).Times(0)
		repo.EXPECT().Create(gomock.Any(), gomock.Any()).Times(0)

		_, err := svc.CreateNewUser(context.Background(), invalidPayload)
		require.Error(t, err)
	})

	t.Run("should abort if hashing fails", func(t *testing.T) {
		svc, repo, hasher, _ := setupTest(t)

		hasher.EXPECT().Hash(gomock.Any()).Return("", errors.New("hash error"))
		repo.EXPECT().Create(gomock.Any(), gomock.Any()).Times(0)

		_, err := svc.CreateNewUser(context.Background(), validPayload)
		require.ErrorContains(t, err, "hash error")
	})

	t.Run("should abort if repo fails", func(t *testing.T) {
		svc, repo, hasher, _ := setupTest(t)

		hasher.EXPECT().Hash(gomock.Any()).Return("hashed", nil)
		repo.EXPECT().Create(gomock.Any(), gomock.Any()).Return(domain.ErrEmailAlreadyExists)

		_, err := svc.CreateNewUser(context.Background(), validPayload)
		require.ErrorIs(t, err, domain.ErrEmailAlreadyExists)
	})
}
func TestUserService_CreateNewUser_EdgeCases(t *testing.T) {
	t.Run("should normalize email and CPF before saving", func(t *testing.T) {
		svc, repo, hasher, _ := setupTest(t)

		payload := service.CreateUserPayload{
			Name:     "Alice",
			CPF:      "529.982.247-25",
			Email:    "  ALICE@EXAMPLE.COM ",
			Password: "password",
		}

		hasher.EXPECT().Hash("password").Return("hashed", nil)
		var userId uuid.UUID
		repo.EXPECT().Create(gomock.Any(), gomock.AssignableToTypeOf(domain.User{})).DoAndReturn(
			func(_ context.Context, u domain.User) error {
				require.Equal(t, "52998224725", u.CPF.String())
				require.Equal(t, "alice@example.com", u.Email.String())
				userId = u.ID
				return nil
			},
		)

		str, err := svc.CreateNewUser(context.Background(), payload)
		require.Equal(t, str, userId.String())
		require.NoError(t, err)
	})

	t.Run("should map duplicate email error", func(t *testing.T) {
		svc, repo, hasher, _ := setupTest(t)
		payload := service.CreateUserPayload{CPF: "52998224725", Email: "a@b.com", Password: "123"}

		hasher.EXPECT().Hash(gomock.Any()).Return("hashed", nil)
		repo.EXPECT().Create(gomock.Any(), gomock.Any()).Return(domain.ErrEmailAlreadyExists)

		_, err := svc.CreateNewUser(context.Background(), payload)
		require.ErrorIs(t, err, domain.ErrEmailAlreadyExists)
	})

	t.Run("should map duplicate CPF error", func(t *testing.T) {
		svc, repo, hasher, _ := setupTest(t)
		payload := service.CreateUserPayload{CPF: "52998224725", Email: "a@b.com", Password: "123"}

		hasher.EXPECT().Hash(gomock.Any()).Return("hashed", nil)
		repo.EXPECT().Create(gomock.Any(), gomock.Any()).Return(domain.ErrCPFAlreadyExists)

		_, err := svc.CreateNewUser(context.Background(), payload)
		require.ErrorIs(t, err, domain.ErrCPFAlreadyExists)
	})

	t.Run("should pass empty password to hasher (validation is hasher's duty)", func(t *testing.T) {
		svc, repo, hasher, _ := setupTest(t)
		payload := service.CreateUserPayload{CPF: "52998224725", Email: "a@b.com", Password: ""}

		hasher.EXPECT().Hash("").Return("hashed-empty", nil)
		repo.EXPECT().Create(gomock.Any(), gomock.Any()).Return(nil)

		_, err := svc.CreateNewUser(context.Background(), payload)
		require.NoError(t, err)
	})
}

func TestUserService_GetByEmail(t *testing.T) {
	t.Run("should validate email and return user", func(t *testing.T) {
		svc, repo, _, _ := setupTest(t)
		expectedUser := domain.User{ID: uuid.New(), Email: "test@example.com"}

		repo.EXPECT().GetByEmail(gomock.Any(), "test@example.com").Return(expectedUser, nil)

		user, err := svc.GetByEmail(context.Background(), "TEST@example.com ")
		require.NoError(t, err)
		require.Equal(t, service.UserResponse{ID: expectedUser.ID, Name: expectedUser.Name, CPF: expectedUser.CPF.String(), Email: expectedUser.Email.String()}, user)
	})

	t.Run("should abort on invalid email", func(t *testing.T) {
		svc, repo, _, _ := setupTest(t)
		repo.EXPECT().GetByEmail(gomock.Any(), gomock.Any()).Times(0)

		_, err := svc.GetByEmail(context.Background(), "invalid")
		require.Error(t, err)
	})

	t.Run("should propagate repo error", func(t *testing.T) {
		svc, repo, _, _ := setupTest(t)
		repo.EXPECT().GetByEmail(gomock.Any(), "test@example.com").Return(domain.User{}, domain.ErrNotFound)

		_, err := svc.GetByEmail(context.Background(), "test@example.com")
		require.ErrorIs(t, err, domain.ErrNotFound)
	})
}
func TestUserService_GetByEmail_EdgeCases(t *testing.T) {
	t.Run("should trim and lowercase before hitting repo", func(t *testing.T) {
		svc, repo, _, _ := setupTest(t)
		expectedUser := domain.User{ID: uuid.New()}

		repo.EXPECT().GetByEmail(gomock.Any(), "test@example.com").Return(expectedUser, nil)

		user, err := svc.GetByEmail(context.Background(), "  TEST@Example.com  ")
		require.NoError(t, err)
		require.Equal(t, service.UserResponse{ID: expectedUser.ID, Name: expectedUser.Name, CPF: expectedUser.CPF.String(), Email: expectedUser.Email.String()}, user)
	})
}

func TestUserService_GetByID(t *testing.T) {
	t.Run("should return user", func(t *testing.T) {
		svc, repo, _, _ := setupTest(t)
		id := uuid.New()
		expectedUser := domain.User{ID: id}

		repo.EXPECT().GetByID(gomock.Any(), id).Return(expectedUser, nil)

		user, err := svc.GetByID(context.Background(), id)
		require.NoError(t, err)
		require.Equal(t, service.UserResponse{ID: expectedUser.ID, Name: expectedUser.Name, CPF: expectedUser.CPF.String(), Email: expectedUser.Email.String()}, user)
	})

	t.Run("should propagate repo error", func(t *testing.T) {
		svc, repo, _, _ := setupTest(t)
		id := uuid.New()
		repo.EXPECT().GetByID(gomock.Any(), id).Return(domain.User{}, domain.ErrNotFound)

		_, err := svc.GetByID(context.Background(), id)
		require.ErrorIs(t, err, domain.ErrNotFound)
	})
}
func TestUserService_GetByID_EdgeCases(t *testing.T) {
	t.Run("should pass uuid.Nil to repo and let it decide", func(t *testing.T) {
		svc, repo, _, _ := setupTest(t)

		repo.EXPECT().GetByID(gomock.Any(), uuid.Nil()).Return(domain.User{}, domain.ErrNotFound)

		_, err := svc.GetByID(context.Background(), uuid.Nil())
		require.ErrorIs(t, err, domain.ErrNotFound)
	})
}

func TestUserService_UpdateUser(t *testing.T) {
	userID := uuid.New()

	t.Run("should update only provided fields (SQL handles the rest)", func(t *testing.T) {
		svc, repo, hasher, _ := setupTest(t)
		newName := "New Name"
		newPassword := "new-secret"

		hasher.EXPECT().Hash(newPassword).Return("new-hashed", nil)

		repo.EXPECT().Update(gomock.Any(), gomock.AssignableToTypeOf(domain.User{})).DoAndReturn(
			func(_ context.Context, u domain.User) error {
				require.Equal(t, userID, u.ID)
				require.Equal(t, "New Name", u.Name)
				require.Equal(t, "new-hashed", string(u.PasswordHash))
				require.Empty(t, u.CPF.String())
				require.Empty(t, u.Email.String())
				require.NotNil(t, u.UpdatedAt)
				return nil
			},
		)

		err := svc.UpdateUser(context.Background(), service.UpdateUserPayload{
			ID:       userID,
			Name:     &newName,
			Password: &newPassword,
		})
		require.NoError(t, err)
	})

	t.Run("should abort if new CPF is invalid", func(t *testing.T) {
		svc, repo, _, _ := setupTest(t)
		invalidCPF := "12345"

		repo.EXPECT().Update(gomock.Any(), gomock.Any()).Times(0)

		err := svc.UpdateUser(context.Background(), service.UpdateUserPayload{
			ID:  userID,
			CPF: &invalidCPF,
		})
		require.Error(t, err)
	})

	t.Run("should abort if new Email is invalid", func(t *testing.T) {
		svc, repo, _, _ := setupTest(t)
		invalidEmail := "not-an-email"

		repo.EXPECT().Update(gomock.Any(), gomock.Any()).Times(0)

		err := svc.UpdateUser(context.Background(), service.UpdateUserPayload{
			ID:    userID,
			Email: &invalidEmail,
		})
		require.Error(t, err)
	})

	t.Run("should abort if hasher fails", func(t *testing.T) {
		svc, repo, hasher, _ := setupTest(t)
		pwd := "secret"

		hasher.EXPECT().Hash(pwd).Return("", errors.New("hash fail"))
		repo.EXPECT().Update(gomock.Any(), gomock.Any()).Times(0)

		err := svc.UpdateUser(context.Background(), service.UpdateUserPayload{
			ID:       userID,
			Password: &pwd,
		})
		require.ErrorContains(t, err, "hash fail")
	})
}
func TestUserService_UpdateUser_EdgeCases(t *testing.T) {
	userID := uuid.New()

	t.Run("should propagate repo error (e.g. user not found)", func(t *testing.T) {
		svc, repo, _, _ := setupTest(t)
		newName := "Bob"

		repo.EXPECT().Update(gomock.Any(), gomock.Any()).Return(domain.ErrNotFound)

		err := svc.UpdateUser(context.Background(), service.UpdateUserPayload{
			ID:   userID,
			Name: &newName,
		})
		require.ErrorIs(t, err, domain.ErrNotFound)
	})

	t.Run("should call repo with zero-values when patch is empty (SQL COALESCE handles it)", func(t *testing.T) {
		svc, repo, _, _ := setupTest(t)

		repo.EXPECT().Update(gomock.Any(), gomock.AssignableToTypeOf(domain.User{})).DoAndReturn(
			func(_ context.Context, u domain.User) error {
				require.Equal(t, userID, u.ID)
				require.Empty(t, u.Name)
				require.Empty(t, u.Email)
				require.Empty(t, u.PasswordHash)
				require.NotNil(t, u.UpdatedAt)
				return nil
			},
		)

		err := svc.UpdateUser(context.Background(), service.UpdateUserPayload{ID: userID})
		require.NoError(t, err)
	})

	t.Run("should normalize email and CPF on update", func(t *testing.T) {
		svc, repo, _, _ := setupTest(t)
		email := "  NEW@EXAMPLE.COM "
		cpf := "529.982.247-25"

		repo.EXPECT().Update(gomock.Any(), gomock.AssignableToTypeOf(domain.User{})).DoAndReturn(
			func(_ context.Context, u domain.User) error {
				require.Equal(t, "new@example.com", u.Email.String())
				require.Equal(t, "52998224725", u.CPF.String())
				return nil
			},
		)

		err := svc.UpdateUser(context.Background(), service.UpdateUserPayload{
			ID: userID, Email: &email, CPF: &cpf,
		})
		require.NoError(t, err)
	})
}

func TestUserService_DeleteUser(t *testing.T) {
	t.Run("should delete user", func(t *testing.T) {
		svc, repo, _, _ := setupTest(t)
		id := uuid.New()

		repo.EXPECT().Delete(gomock.Any(), id).Return(nil)

		err := svc.DeleteUser(context.Background(), id)
		require.NoError(t, err)
	})

	t.Run("should propagate repo error", func(t *testing.T) {
		svc, repo, _, _ := setupTest(t)
		id := uuid.New()

		repo.EXPECT().Delete(gomock.Any(), id).Return(errors.New("fk constraint"))

		err := svc.DeleteUser(context.Background(), id)
		require.Error(t, err)
	})
}
func TestUserService_DeleteUser_EdgeCases(t *testing.T) {
	t.Run("should be idempotent when repo returns nil", func(t *testing.T) {
		svc, repo, _, _ := setupTest(t)
		id := uuid.New()

		repo.EXPECT().Delete(gomock.Any(), id).Return(nil)

		err := svc.DeleteUser(context.Background(), id)
		require.NoError(t, err)
	})

	t.Run("should propagate ErrNotFound if repo decides to return it", func(t *testing.T) {
		svc, repo, _, _ := setupTest(t)
		id := uuid.New()

		repo.EXPECT().Delete(gomock.Any(), id).Return(domain.ErrNotFound)

		err := svc.DeleteUser(context.Background(), id)
		require.ErrorIs(t, err, domain.ErrNotFound)
	})
}

func TestUserService_VerifyUser(t *testing.T) {
	validEmail := "user@example.com"
	validPassword := "secret"
	hashedPassword := "stored-hash"

	t.Run("should return token on valid credentials", func(t *testing.T) {
		svc, repo, hasher, auth := setupTest(t)
		user := domain.User{ID: uuid.New(), Email: domain.Email(validEmail), PasswordHash: []byte(hashedPassword)}

		repo.EXPECT().GetByEmail(gomock.Any(), validEmail).Return(user, nil)
		hasher.EXPECT().Check(validPassword, hashedPassword).Return(true, nil)

		auth.EXPECT().CreateToken(gomock.Any()).DoAndReturn(
			func(c ports.Claims) (string, error) {
				require.Equal(t, user.ID, c.UserID)
				require.Equal(t, validEmail, c.Email)
				return "token", nil
			},
		)

		token, err := svc.VerifyUser(context.Background(), validEmail, validPassword)
		require.NoError(t, err)
		require.Equal(t, "token", token)
	})

	t.Run("should abort on invalid email format before hitting DB", func(t *testing.T) {
		svc, repo, _, _ := setupTest(t)
		repo.EXPECT().GetByEmail(gomock.Any(), gomock.Any()).Times(0)

		_, err := svc.VerifyUser(context.Background(), "invalid-email", "pass")
		require.Error(t, err)
	})

	t.Run("should hide DB Not Found behind ErrInvalidCredentials", func(t *testing.T) {
		svc, repo, hasher, auth := setupTest(t)

		repo.EXPECT().GetByEmail(gomock.Any(), validEmail).Return(domain.User{}, domain.ErrNotFound)

		hasher.EXPECT().Check(gomock.Any(), gomock.Any()).Times(0)
		auth.EXPECT().CreateToken(gomock.Any()).Times(0)

		_, err := svc.VerifyUser(context.Background(), validEmail, "any")
		require.ErrorIs(t, err, domain.ErrInvalidCredentials)
	})

	t.Run("should return ErrInvalidCredentials on wrong password", func(t *testing.T) {
		svc, repo, hasher, _ := setupTest(t)
		user := domain.User{ID: uuid.New(), PasswordHash: []byte(hashedPassword)}

		repo.EXPECT().GetByEmail(gomock.Any(), validEmail).Return(user, nil)
		hasher.EXPECT().Check(validPassword, hashedPassword).Return(false, nil)

		_, err := svc.VerifyUser(context.Background(), validEmail, validPassword)
		require.ErrorIs(t, err, domain.ErrInvalidCredentials)
	})

	t.Run("should propagate hasher infrastructure error", func(t *testing.T) {
		svc, repo, hasher, _ := setupTest(t)
		user := domain.User{ID: uuid.New(), PasswordHash: []byte(hashedPassword)}

		repo.EXPECT().GetByEmail(gomock.Any(), validEmail).Return(user, nil)
		hasher.EXPECT().Check(validPassword, hashedPassword).Return(false, errors.New("cpu burned"))

		_, err := svc.VerifyUser(context.Background(), validEmail, validPassword)
		require.ErrorContains(t, err, "service: check password: cpu burned")
	})

	t.Run("should fail if user has nil UUID (NewClaims error)", func(t *testing.T) {
		svc, repo, hasher, auth := setupTest(t)
		user := domain.User{ID: uuid.Nil(), PasswordHash: []byte(hashedPassword)}

		repo.EXPECT().GetByEmail(gomock.Any(), validEmail).Return(user, nil)
		hasher.EXPECT().Check(validPassword, hashedPassword).Return(true, nil)

		auth.EXPECT().CreateToken(gomock.Any()).Times(0)

		_, err := svc.VerifyUser(context.Background(), validEmail, validPassword)
		require.ErrorIs(t, err, ports.ErrInvalidUserID)
		require.ErrorContains(t, err, "service: create claims")
	})

	t.Run("should propagate auth token generation error", func(t *testing.T) {
		svc, repo, hasher, auth := setupTest(t)
		user := domain.User{ID: uuid.New(), PasswordHash: []byte(hashedPassword)}

		repo.EXPECT().GetByEmail(gomock.Any(), validEmail).Return(user, nil)
		hasher.EXPECT().Check(validPassword, hashedPassword).Return(true, nil)
		auth.EXPECT().CreateToken(gomock.Any()).Return("", errors.New("key rotated"))

		_, err := svc.VerifyUser(context.Background(), validEmail, validPassword)
		require.ErrorContains(t, err, "service: create token: key rotated")
	})
}

func TestUserService_VerifyUser_EdgeCases(t *testing.T) {
	t.Run("should normalize email before hitting repo", func(t *testing.T) {
		svc, repo, hasher, auth := setupTest(t)
		user := domain.User{ID: uuid.New(), PasswordHash: []byte("hash")}

		repo.EXPECT().GetByEmail(gomock.Any(), "user@example.com").Return(user, nil)
		hasher.EXPECT().Check("pass", "hash").Return(true, nil)
		auth.EXPECT().CreateToken(gomock.Any()).Return("token", nil)

		_, err := svc.VerifyUser(context.Background(), "  USER@Example.com ", "pass")
		require.NoError(t, err)
	})
}
