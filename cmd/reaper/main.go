package main

import (
	"context"
	"log"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/alvarolucio2007/vendora/internal/adapters/outbound/nats"
	"github.com/alvarolucio2007/vendora/internal/adapters/outbound/postgres"
	"github.com/alvarolucio2007/vendora/internal/app"
	"github.com/alvarolucio2007/vendora/internal/platform"
	"github.com/alvarolucio2007/vendora/internal/service"
)

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	if err := app.LoadEnvOptional(".env"); err != nil {
		log.Fatalf("%s", err.Error())
	}

	otelAddr := os.Getenv("OTEL_ENDPOINT")
	if otelAddr == "" {
		otelAddr = "localhost:4317"
	}
	tp, err := platform.InitTracer(context.Background(), otelAddr, "vendora-reaper")
	if err != nil {
		log.Fatalf("tracer init: %v", err)
	}
	defer func() {
		if err := tp.Shutdown(context.Background()); err != nil {
			log.Printf("tracer shutdown: %v", err)
		}
	}()

	pgURL := os.Getenv("DATABASE_URL")
	if pgURL == "" {
		log.Fatal("DATABASE_URL is required")
	}
	pool, err := platform.NewPostgresConn(pgURL, 20, 10, time.Minute)
	if err != nil {
		log.Fatalf("postgres connect: %v", err)
	}
	defer pool.Close()

	natsURL := os.Getenv("NATS_URL")
	if natsURL == "" {
		natsURL = "nats://localhost:4222"
	}
	nc, js, err := platform.ConnectNats(ctx, natsURL)
	if err != nil {
		log.Fatalf("nats connect: %v", err)
	}
	defer func() {
		if err := nc.Drain(); err != nil {
			log.Printf("nats drain: %v", err)
		}
	}()

	orderRepo := postgres.NewOrderRepo(pool)
	paymentRepo := postgres.NewPaymentRepo(pool)
	publisher := nats.NewPublisher(js)

	reaper := service.NewReaperService(
		orderRepo,
		paymentRepo,
		publisher,
		5*time.Minute, // staleAfter
		100,           // batchSize
	)

	ticker := time.NewTicker(time.Minute)
	defer ticker.Stop()

	log.Println("reaper running...")
	for {
		select {
		case <-ctx.Done():
			log.Println("reaper shutting down...")
			return
		case <-ticker.C:
			sweepCtx, cancel := context.WithTimeout(ctx, 30*time.Second)
			if err := reaper.Sweep(sweepCtx); err != nil {
				log.Printf("reaper: sweep err=%v", err)
			}
			cancel()
		}
	}
}
