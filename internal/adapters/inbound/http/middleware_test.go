package api_test

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"uuid"

	"github.com/alvarolucio2007/vendora/internal/domain"
	ports "github.com/alvarolucio2007/vendora/internal/ports/outbound"
	"github.com/stretchr/testify/require"
	"go.uber.org/mock/gomock"
)

func TestAuthStrictMiddleware(t *testing.T) {
	noopNext := func(_ context.Context, _ http.ResponseWriter, _ *http.Request, _ any) (any, error) {
		return "ok", nil
	}

	t.Run("bypasses unprotected operation", func(t *testing.T) {
		handler, _, _, _ := setupHandlerTest(t)
		mw := handler.AuthStrictMiddleware(noopNext, "Login")
		req := httptest.NewRequest(http.MethodPost, "/auth/login", nil)
		w := httptest.NewRecorder()
		resp, err := mw(t.Context(), w, req, nil)
		require.NoError(t, err)
		require.Equal(t, "ok", resp)
	})

	t.Run("rejects missing Authorization header", func(t *testing.T) {
		handler, _, _, _ := setupHandlerTest(t)
		mw := handler.AuthStrictMiddleware(noopNext, "GetUserByID")
		req := httptest.NewRequest(http.MethodGet, "/user/x", nil)
		w := httptest.NewRecorder()
		resp, err := mw(t.Context(), w, req, nil)
		require.ErrorIs(t, err, domain.ErrUnauthorized)
		require.Nil(t, resp)
	})

	t.Run("rejects malformed Authorization header", func(t *testing.T) {
		handler, _, _, _ := setupHandlerTest(t)
		mw := handler.AuthStrictMiddleware(noopNext, "GetUserByID")
		for _, hdr := range []string{"Bearer", "Bearer a b", "bearer tok", "Basic tok", "Token tok"} {
			req := httptest.NewRequest(http.MethodGet, "/user/x", nil)
			req.Header.Set("Authorization", hdr)
			w := httptest.NewRecorder()
			resp, err := mw(t.Context(), w, req, nil)
			require.ErrorIs(t, err, domain.ErrUnauthorized, "hdr=%q", hdr)
			require.Nil(t, resp)
		}
	})

	t.Run("rejects invalid token", func(t *testing.T) {
		handler, _, _, auth := setupHandlerTest(t)
		mw := handler.AuthStrictMiddleware(noopNext, "GetUserByID")
		auth.EXPECT().VerifyToken("bad").Return(ports.Claims{}, ports.ErrInvalidToken)
		req := httptest.NewRequest(http.MethodGet, "/user/x", nil)
		req.Header.Set("Authorization", "Bearer bad")
		w := httptest.NewRecorder()
		resp, err := mw(t.Context(), w, req, nil)
		require.ErrorIs(t, err, domain.ErrUnauthorized)
		require.Nil(t, resp)
	})

	t.Run("rejects when user no longer exists", func(t *testing.T) {
		handler, repo, _, auth := setupHandlerTest(t)
		mw := handler.AuthStrictMiddleware(noopNext, "GetUserByID")
		uid := uuid.New()
		auth.EXPECT().VerifyToken("good").Return(ports.Claims{UserID: uid}, nil)
		repo.EXPECT().GetByID(gomock.Any(), uid).Return(domain.User{}, domain.ErrNotFound)
		req := httptest.NewRequest(http.MethodGet, "/user/x", nil)
		req.Header.Set("Authorization", "Bearer good")
		w := httptest.NewRecorder()
		resp, err := mw(t.Context(), w, req, nil)
		require.ErrorIs(t, err, domain.ErrUnauthorized)
		require.Nil(t, resp)
	})

	t.Run("propagates DB error as-is", func(t *testing.T) {
		handler, repo, _, auth := setupHandlerTest(t)
		mw := handler.AuthStrictMiddleware(noopNext, "GetUserByID")
		uid := uuid.New()
		auth.EXPECT().VerifyToken("good").Return(ports.Claims{UserID: uid}, nil)
		repo.EXPECT().GetByID(gomock.Any(), uid).Return(domain.User{}, errors.New("db down"))
		req := httptest.NewRequest(http.MethodGet, "/user/x", nil)
		req.Header.Set("Authorization", "Bearer good")
		w := httptest.NewRecorder()
		_, err := mw(t.Context(), w, req, nil)
		require.ErrorContains(t, err, "db down")
	})

	t.Run("calls next on valid token and existing user", func(t *testing.T) {
		handler, repo, _, auth := setupHandlerTest(t)
		mw := handler.AuthStrictMiddleware(noopNext, "GetUserByID")
		uid := uuid.New()
		user := domain.User{ID: uid, Name: "John"}
		auth.EXPECT().VerifyToken("good").Return(ports.Claims{UserID: uid}, nil)
		repo.EXPECT().GetByID(gomock.Any(), uid).Return(user, nil)
		req := httptest.NewRequest(http.MethodGet, "/user/x", nil)
		req.Header.Set("Authorization", "Bearer good")
		w := httptest.NewRecorder()
		resp, err := mw(t.Context(), w, req, nil)
		require.NoError(t, err)
		require.Equal(t, "ok", resp)
	})
}
