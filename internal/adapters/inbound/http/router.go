package api

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/alvarolucio2007/vendora/internal/adapters/inbound/http/oapi"
	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"
	"github.com/go-chi/cors"
	"github.com/go-chi/httprate"
	httpSwagger "github.com/swaggo/http-swagger"
	"go.opentelemetry.io/contrib/instrumentation/net/http/otelhttp"
)

// Mount configures a chi router with middleware, Swagger UI and spec
// endpoints, and the strict OpenAPI server handler, returning the assembled
// HTTP handler.
//
// It panics if loading the OpenAPI specification via [oapi.GetSpec] fails.
func (h *ServerHandler) Mount() http.Handler {
	r := chi.NewRouter()
	r.Use(middleware.RequestID)
	r.Use(middleware.ClientIPFromRemoteAddr)
	r.Use(middleware.Logger)
	r.Use(middleware.Recoverer)
	r.Use(cors.Handler(cors.Options{
		AllowedOrigins:   []string{"*"},
		AllowedMethods:   []string{"GET", "POST", "PUT", "DELETE", "OPTIONS"},
		AllowedHeaders:   []string{"Accept", "Authorization", "Content-Type", "X-CSRF-Token", "X-Client-ID"},
		ExposedHeaders:   []string{"Link"},
		AllowCredentials: false,
		MaxAge:           300,
	}))
	r.Use(func(next http.Handler) http.Handler {
		return otelhttp.NewHandler(next, "bazaargo-api")
	})
	r.Use(httprate.LimitBy(100, time.Minute, func(r *http.Request) (string, error) {
		return httprate.CanonicalizeIP(middleware.GetClientIP(r.Context())), nil
	}))
	r.Use(middleware.RequestSize(1024 * 1024))
	swagger, err := oapi.GetSpec()
	if err != nil {
		panic(err)
	}

	r.Get("/swagger/*", httpSwagger.Handler(
		httpSwagger.URL("/swagger/doc.json"),
	))

	r.Get("/swagger/doc.json", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if err := json.NewEncoder(w).Encode(swagger); err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
		}
	})
	strictHandler := oapi.NewStrictHandlerWithOptions(
		h,
		[]oapi.StrictMiddlewareFunc{
			h.AuthStrictMiddleware,
		},
		oapi.StrictHTTPServerOptions{
			RequestErrorHandlerFunc:  StrictErrorHandler,
			ResponseErrorHandlerFunc: StrictErrorHandler,
		},
	)
	oapi.HandlerFromMux(strictHandler, r)
	return r
}

// Run starts an HTTP server listening on addr using mux and blocks until a
// fatal listen error occurs or a SIGINT or SIGTERM signal triggers graceful
// shutdown.
//
// On signal receipt, it gives active connections up to 5 seconds to drain via
// [http.Server.Shutdown], forcing [http.Server.Close] if shutdown returns an
// error.
func (h *ServerHandler) Run(mux http.Handler, addr string) error {
	srv := &http.Server{
		Addr:         addr,
		Handler:      mux,
		WriteTimeout: 30 * time.Second,
		ReadTimeout:  10 * time.Second,
		IdleTimeout:  time.Minute,
	}
	shutdown := make(chan error, 1)
	go func() {
		quit := make(chan os.Signal, 1)
		signal.Notify(quit, syscall.SIGINT, syscall.SIGTERM)
		<-quit
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		shutdown <- srv.Shutdown(ctx)
	}()
	err := srv.ListenAndServe()
	if !errors.Is(err, http.ErrServerClosed) {
		return err
	}
	err = <-shutdown
	if err != nil {
		_ = srv.Close()
		return err
	}
	return nil
}
