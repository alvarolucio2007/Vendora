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
	gateway := payment.NewFakeGateway()

	publisher := nats.NewPublisher(js)
	paymentSvc := service.NewPaymentService(orderRepo, paymentRepo, gateway, publisher)
	handler := inNats.NewPaymentHandler(paymentSvc, publisher, ctx)

	stream, err := js.Stream(ctx, platform.StreamName)
	if err != nil {
		log.Fatalf("nats stream: %v", err)
	}

	consumer, err := stream.CreateOrUpdateConsumer(ctx, jetstream.ConsumerConfig{
		Durable:       "payment-worker",
		FilterSubject: "order.created",
		AckPolicy:     jetstream.AckExplicitPolicy,
		AckWait:       30 * time.Second,
		MaxDeliver:    5,
	})
	if err != nil {
		log.Fatalf("nats consumer: %v", err)
	}

	cc, err := consumer.Consume(handler.Handle)
	if err != nil {
		log.Fatalf("nats consume: %v", err)
	}
	defer cc.Stop()

	svc := service.NewOrderSagaService(orderRepo, publisher)
	sagaHandler := inNats.NewOrderSagaHandler(svc, publisher, ctx)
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
		log.Fatalf("saga cc: %v", err)
	}
	defer sagaCC.Stop()

	log.Println("payment-worker running...")
	<-ctx.Done()
	log.Println("payment-worker shutting down...")
}
