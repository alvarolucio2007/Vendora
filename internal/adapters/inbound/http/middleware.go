package api

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"github.com/alvarolucio2007/vendora/internal/adapters/inbound/http/oapi"
	"github.com/alvarolucio2007/vendora/internal/domain"
	"github.com/go-chi/chi/v5/middleware"
	"go.opentelemetry.io/otel/trace"
)

// protectedOperations lists the OpenAPI operation IDs that require a valid
// Bearer token before invoking the underlying handler.
var protectedOperations = map[string]bool{
	"GetUserByID":        true,
	"EditUser":           true,
	"DeleteUser":         true,
	"GetUserEmailEmail":  true,
	"AddOrder":           true,
	"GetOrderByID":       true,
	"EditOrder":          true,
	"DeleteOrder":        true,
	"GetOrdersUserId":    true,
	"AddProduct":         true,
	"GetProductByID":     true,
	"EditProduct":        true,
	"DeleteProduct":      true,
	"ListProducts":       true,
	"ListProductsByName": true,
}

type userKey string

const userCtx userKey = "user"

// AuthStrictMiddleware wraps protected strict handler operations to enforce
// Bearer token authentication and attach the authenticated user to the
// request context.
//
// Operations not listed in protectedOperations bypass authentication. For
// protected operations, missing or malformed headers, invalid tokens,
// or users that no longer exist ([domain.ErrNotFound]) return
// [domain.ErrUnauthorized]. Unexpected lookup errors are returned directly.
func (h *ServerHandler) AuthStrictMiddleware(next oapi.StrictHandlerFunc, operationID string) oapi.StrictHandlerFunc {
	if !protectedOperations[operationID] {
		return next
	}

	return func(ctx context.Context, w http.ResponseWriter, r *http.Request, request any) (any, error) {
		authHeader := r.Header.Get("Authorization")
		if authHeader == "" {
			return nil, domain.ErrUnauthorized
		}

		parts := strings.Split(authHeader, " ")
		if len(parts) != 2 || parts[0] != "Bearer" {
			return nil, domain.ErrUnauthorized
		}

		pasetoToken, err := h.authenticator.VerifyToken(parts[1])
		if err != nil {
			return nil, domain.ErrUnauthorized
		}
		user, err := h.userService.GetByID(ctx, pasetoToken.UserID)
		if err != nil {
			if errors.Is(err, domain.ErrNotFound) {
				return nil, domain.ErrUnauthorized
			}
			return nil, err
		}
		ctx = context.WithValue(ctx, userCtx, user)
		return next(ctx, w, r, request)
	}
}

// RequestLogger returns HTTP middleware that logs completed requests using
// logger, including the OpenTelemetry trace ID when present in the request
// context.
func RequestLogger(logger *slog.Logger) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		fn := func(w http.ResponseWriter, r *http.Request) {
			ww := middleware.NewWrapResponseWriter(w, r.ProtoMajor)
			t1 := time.Now()
			next.ServeHTTP(ww, r)
			span := trace.SpanContextFromContext(r.Context())
			reqLogger := logger
			if span.HasTraceID() {
				reqLogger = reqLogger.With("trace_id", span.TraceID().String())
			}
			reqLogger.InfoContext(r.Context(), "request completed",
				"status", ww.Status(),
				"method", r.Method,
				"path", r.URL.Path,
				"duration", time.Since(t1),
			)
		}
		return http.HandlerFunc(fn)
	}
}
