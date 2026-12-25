package main

import (
	"context"
	"log"
	"os"
	"os/signal"
	"syscall"
	"time"

	inNats "github.com/alvarolucio2007/vendora/internal/adapters/inbound/nats"
	"github.com/alvarolucio2007/vendora/internal/adapters/outbound/nats"
	"github.com/alvarolucio2007/vendora/internal/adapters/outbound/payment"
	"github.com/alvarolucio2007/vendora/internal/adapters/outbound/postgres"
	"github.com/alvarolucio2007/vendora/internal/app"
	"github.com/alvarolucio2007/vendora/internal/platform"
	"github.com/alvarolucio2007/vendora/internal/service"
	"github.com/nats-io/nats.go/jetstream"
)

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	if err := app.LoadEnv(".env"); err != nil {
		log.Fatalf("%s", err.Error())
	}

	// --- Telemetria (mesmo pacote da API, nome de serviço diferente) ---
	otelAddr := os.Getenv("OTEL_ENDPOINT")
	if otelAddr == "" {
		otelAddr = "localhost:4317"
	}
	tp, err := platform.InitTracer(context.Background(), otelAddr, "vendora-worker")
	if err != nil {
		log.Fatalf("failed to initialize tracer: %v", err)
	}
	defer func() {
		if err := tp.Shutdown(context.Background()); err != nil {
			log.Printf("failed to shutdown tracer: %v", err)
		}
	}()

	// --- Postgres ---
	pgURL := os.Getenv("DATABASE_URL")
	if pgURL == "" {
		log.Fatal("DATABASE_URL is required")
	}

	pool, err := platform.NewPostgresConn(pgURL, 20, 10, time.Minute)
	if err != nil {
		log.Fatalf("postgres connect: %v", err)
	}
	defer pool.Close()

	// --- NATS ---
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

	// --- Payment worker ---
	orderRepo := postgres.NewOrderRepo(pool)
	paymentRepo := postgres.NewPaymentRepo(pool)
	gateway := payment.NewFakeGateway()

	publisher := nats.NewPublisher(js)
	paymentSvc := service.NewPaymentService(orderRepo, paymentRepo, gateway, publisher)
	paymentHandler := inNats.NewPaymentHandler(paymentSvc, publisher, ctx)

	stream, err := js.Stream(ctx, platform.StreamName)
	if err != nil {
		log.Fatalf("nats stream: %v", err)
	}

	paymentConsumer, err := stream.CreateOrUpdateConsumer(ctx, jetstream.ConsumerConfig{
		Durable:       "payment-worker",
		FilterSubject: "order.created",
		AckPolicy:     jetstream.AckExplicitPolicy,
		AckWait:       30 * time.Second,
		MaxDeliver:    5,
	})
	if err != nil {
		log.Fatalf("payment consumer: %v", err)
	}

	paymentCC, err := paymentConsumer.Consume(paymentHandler.Handle)
	if err != nil {
		log.Fatalf("payment consume: %v", err)
	}
	defer paymentCC.Stop()

	// --- Order saga ---
	sagaSvc := service.NewOrderSagaService(orderRepo, publisher)
	sagaHandler := inNats.NewOrderSagaHandler(sagaSvc, publisher, ctx)

	sagaConsumer, err := stream.CreateOrUpdateConsumer(ctx, jetstream.ConsumerConfig{
		Durable:        "order-saga",
		FilterSubjects: []string{"payment.succeeded", "payment.failed"},
		AckPolicy:      jetstream.AckExplicitPolicy,
		AckWait:        30 * time.Second,
		MaxDeliver:     5,
	})
	if err != nil {
		log.Fatalf("saga consumer: %v", err)
	}

	sagaCC, err := sagaConsumer.Consume(sagaHandler.Handle)
	if err != nil {
		log.Fatalf("saga consume: %v", err)
	}
	defer sagaCC.Stop()

	log.Println("worker running (payment + order-saga)...")
	<-ctx.Done()
	log.Println("worker shutting down...")
}
