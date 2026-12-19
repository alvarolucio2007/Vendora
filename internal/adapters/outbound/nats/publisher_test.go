package nats_test

import (
	"context"
	"encoding/json"
	"testing"
	"time"
	"uuid"

	natsadapter "github.com/alvarolucio2007/vendora/internal/adapters/outbound/nats"
	"github.com/alvarolucio2007/vendora/internal/domain"
	"github.com/alvarolucio2007/vendora/internal/platform"
	"github.com/nats-io/nats-server/v2/server"
	"github.com/nats-io/nats.go"
	"github.com/nats-io/nats.go/jetstream"
	"github.com/stretchr/testify/require"
)

func TestPublisher_PublishOrderCreated(t *testing.T) {
	opts := &server.Options{
		JetStream: true,
		StoreDir:  t.TempDir(),
		Port:      -1,
		Host:      "127.0.0.1",
	}
	srv, err := server.NewServer(opts)
	require.NoError(t, err)
	go srv.Start()
	defer srv.Shutdown()
	require.True(t, srv.ReadyForConnections(5*time.Second))

	nc, err := nats.Connect(srv.ClientURL())
	require.NoError(t, err)
	defer nc.Close()

	js, err := jetstream.New(nc)
	require.NoError(t, err)
	require.NoError(t, platform.EnsureNatsJetStream(context.Background(), js))

	pub := natsadapter.NewPublisher(js)
	orderID := uuid.NewV7()
	require.NoError(t, pub.PublishOrderCreated(context.Background(), domain.OrderCreated{OrderID: orderID}))

	stream, err := js.Stream(context.Background(), platform.StreamName)
	require.NoError(t, err)

	cons, err := stream.CreateOrUpdateConsumer(context.Background(), jetstream.ConsumerConfig{
		Durable:       "test-consumer",
		FilterSubject: "order.created",
		AckPolicy:     jetstream.AckExplicitPolicy,
		DeliverPolicy: jetstream.DeliverAllPolicy,
	})
	require.NoError(t, err)

	msgs, err := cons.Fetch(1, jetstream.FetchMaxWait(2*time.Second))
	require.NoError(t, err)

	var got natsadapter.OrderCreated
	for msg := range msgs.Messages() {
		require.NoError(t, json.Unmarshal(msg.Data(), &got))
		require.NoError(t, msg.Ack())
	}
	require.Equal(t, orderID, got.OrderID)
}
