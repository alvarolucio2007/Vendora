// cmd/worker/main.go
package main

import (
	"context"
	"encoding/json"
	"log"
	"os"
	"os/signal"
	"syscall"
	"time"

	internalnats "github.com/alvarolucio2007/vendora/internal/adapters/outbound/nats"
	"github.com/alvarolucio2007/vendora/internal/platform"
	"github.com/nats-io/nats.go/jetstream"
)

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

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
			log.Fatalf("nats drain: %v", err)
		}
	}()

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

	cc, err := consumer.Consume(func(msg jetstream.Msg) {
		var evt internalnats.OrderCreated
		if err := json.Unmarshal(msg.Data(), &evt); err != nil {
			log.Printf("worker: invalid payload on %s: %v", msg.Subject(), err)
			_ = msg.Term() // poison pill: não retenta
			return
		}

		// Hoje: só loga. Amanhã: payment service entra aqui.
		log.Printf("worker: order.created order_id=%s subject=%s", evt.OrderID, msg.Subject())
		_ = msg.Ack()
	})
	if err != nil {
		log.Fatalf("nats consume: %v", err)
	}
	defer cc.Stop()

	log.Println("worker running...")
	<-ctx.Done()
	log.Println("worker shutting down...")
}
