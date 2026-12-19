package platform

import (
	"context"
	"fmt"
	"time"

	natsgo "github.com/nats-io/nats.go"
	"github.com/nats-io/nats.go/jetstream"
)

const (
	NatsConnectTimeout = 5 * time.Second
	StreamName         = "VENDORA"
)

func ConnectNats(ctx context.Context, url string) (*natsgo.Conn, jetstream.JetStream, error) {
	nc, err := natsgo.Connect(url, natsgo.Timeout(NatsConnectTimeout))
	if err != nil {
		return nil, nil, fmt.Errorf("nats: connect: %w", err)
	}

	js, err := jetstream.New(nc)
	if err != nil {
		nc.Close()
		return nil, nil, fmt.Errorf("nats: jetstream: %w", err)
	}

	if err := EnsureNatsJetStream(ctx, js); err != nil {
		nc.Close()
		return nil, nil, err
	}

	return nc, js, nil
}

func EnsureNatsJetStream(ctx context.Context, js jetstream.JetStream) error {
	_, err := js.CreateOrUpdateStream(ctx, jetstream.StreamConfig{
		Name:      StreamName,
		Subjects:  []string{"order.>", "payment.>", "stock.>", "dlq.>"},
		Retention: jetstream.LimitsPolicy,
		MaxAge:    7 * 24 * time.Hour,
		Storage:   jetstream.FileStorage,
	})
	if err != nil {
		return fmt.Errorf("nats: ensure stream: %w", err)
	}
	return nil
}
