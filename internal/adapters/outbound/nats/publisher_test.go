package nats_test

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"os"
	"strings"
	"testing"
	"time"
	"uuid"

	natslib "github.com/nats-io/nats.go"
	"github.com/nats-io/nats.go/jetstream"
	"github.com/stretchr/testify/require"
	"github.com/testcontainers/testcontainers-go"
	"github.com/testcontainers/testcontainers-go/wait"

	natsAdapter "github.com/alvarolucio2007/vendora/internal/adapters/outbound/nats"
	"github.com/alvarolucio2007/vendora/internal/domain"
)

var (
	testConnStr string
	testConn    *natslib.Conn
	testJS      jetstream.JetStream
)

func TestMain(m *testing.M) {
	ctx := context.Background()

	container, err := testcontainers.GenericContainer(ctx, testcontainers.GenericContainerRequest{
		ContainerRequest: testcontainers.ContainerRequest{
			Image:        "nats:2.15-alpine3.25",
			ExposedPorts: []string{"4222/tcp"},
			Cmd:          []string{"-js"},
			WaitingFor:   wait.ForListeningPort("4222/tcp"),
		},
		Started: true,
	})
	if err != nil {
		log.Fatalf("unable to start nats container: %v", err)
	}

	host, err := container.Host(ctx)
	if err != nil {
		log.Fatalf("unable to get host: %v", err)
	}
	port, err := container.MappedPort(ctx, "4222")
	if err != nil {
		log.Fatalf("unable to get port: %v", err)
	}
	testConnStr = fmt.Sprintf("nats://%s:%s", host, port.Port())

	testConn, err = natslib.Connect(testConnStr)
	if err != nil {
		log.Fatalf("unable to connect to nats: %v", err)
	}

	js, err := jetstream.New(testConn)
	if err != nil {
		log.Fatalf("unable to create jetstream: %v", err)
	}
	testJS = js

	code := m.Run()

	_ = container.Terminate(ctx)
	testConn.Close()
	os.Exit(code)
}

func setupPublisherWithStream(t *testing.T) (*natsAdapter.Publisher, jetstream.Stream) {
	t.Helper()
	ctx := t.Context()

	streamName := "VENDORA_" + strings.ToUpper(uuid.New().String()[:8])
	t.Cleanup(func() {
		_ = testJS.DeleteStream(context.Background(), streamName)
	})

	stream, err := testJS.CreateStream(ctx, jetstream.StreamConfig{
		Name:     streamName,
		Subjects: []string{"order.>", "payment.>"},
	})
	require.NoError(t, err)

	return natsAdapter.NewPublisher(testJS), stream
}

func setupPublisherWithoutStream(t *testing.T) *natsAdapter.Publisher {
	t.Helper()
	ctx := context.Background()

	_ = testJS.DeleteStream(ctx, "VENDORA")

	return natsAdapter.NewPublisher(testJS)
}

func readOneMessage(t *testing.T, stream jetstream.Stream) jetstream.Msg {
	t.Helper()
	ctx := context.Background()

	consumer, err := stream.CreateConsumer(ctx, jetstream.ConsumerConfig{
		Durable:   "test-consumer-" + uuid.New().String(),
		AckPolicy: jetstream.AckExplicitPolicy,
	})
	require.NoError(t, err)

	batch, err := consumer.Fetch(1, jetstream.FetchMaxWait(2*time.Second))
	require.NoError(t, err)

	var msg jetstream.Msg
	for m := range batch.Messages() {
		msg = m
		break
	}
	require.NotNil(t, msg, "expected 1 message, got none")
	return msg
}

func assertMsgID(t *testing.T, msg jetstream.Msg, expected string) {
	t.Helper()
	headers := msg.Headers()
	require.NotNil(t, headers, "message should have headers")
	require.Equal(t, expected, headers.Get("Nats-Msg-Id"))
}

func assertJSONField(t *testing.T, msg jetstream.Msg, field, expected string) {
	t.Helper()
	var payload map[string]any
	require.NoError(t, json.Unmarshal(msg.Data(), &payload))

	value, ok := payload[field].(string)
	require.True(t, ok, "%s should marshal as string, got: %T (%v)", field, payload[field], payload[field])
	require.Equal(t, expected, value)
}

func TestPublisher_PublishOrderCreated(t *testing.T) {
	publisher, stream := setupPublisherWithStream(t)
	orderID := uuid.New()

	require.NoError(t, publisher.PublishOrderCreated(t.Context(), domain.OrderCreated{OrderID: orderID}))

	msg := readOneMessage(t, stream)
	require.Equal(t, "order.created", msg.Subject())
	assertMsgID(t, msg, "order-created-"+orderID.String())
	assertJSONField(t, msg, "order_id", orderID.String())
}

func TestPublisher_PublishOrderCreated_Dedup(t *testing.T) {
	publisher, stream := setupPublisherWithStream(t)
	orderID := uuid.New()
	evt := domain.OrderCreated{OrderID: orderID}

	require.NoError(t, publisher.PublishOrderCreated(t.Context(), evt))
	require.NoError(t, publisher.PublishOrderCreated(t.Context(), evt))

	info, err := stream.Info(context.Background())
	require.NoError(t, err)
	require.Equal(t, uint64(1), info.State.Msgs, "NATS should deduplicate messages with same Nats-Msg-Id")
}

func TestPublisher_PublishOrderCreated_MultipleOrders(t *testing.T) {
	publisher, stream := setupPublisherWithStream(t)
	orderID1 := uuid.New()
	orderID2 := uuid.New()

	require.NoError(t, publisher.PublishOrderCreated(t.Context(), domain.OrderCreated{OrderID: orderID1}))
	require.NoError(t, publisher.PublishOrderCreated(t.Context(), domain.OrderCreated{OrderID: orderID2}))

	info, err := stream.Info(context.Background())
	require.NoError(t, err)
	require.Equal(t, uint64(2), info.State.Msgs, "different order IDs should produce different messages")
}

func TestPublisher_PublishPaymentFailed(t *testing.T) {
	publisher, stream := setupPublisherWithStream(t)
	orderID := uuid.New()

	require.NoError(t, publisher.PublishPaymentFailed(t.Context(), domain.PaymentFailed{
		OrderID: orderID,
		Reason:  "card declined",
	}))

	msg := readOneMessage(t, stream)
	require.Equal(t, "payment.failed", msg.Subject())
	assertMsgID(t, msg, "payment-failed-"+orderID.String())
	assertJSONField(t, msg, "order_id", orderID.String())
	assertJSONField(t, msg, "reason", "card declined")
}

func TestPublisher_PublishPaymentFailed_EmptyReason(t *testing.T) {
	publisher, stream := setupPublisherWithStream(t)
	orderID := uuid.New()

	require.NoError(t, publisher.PublishPaymentFailed(t.Context(), domain.PaymentFailed{
		OrderID: orderID,
		Reason:  "",
	}))

	msg := readOneMessage(t, stream)
	assertJSONField(t, msg, "reason", "")

	var payload map[string]any
	require.NoError(t, json.Unmarshal(msg.Data(), &payload))
	_, hasReason := payload["reason"]
	require.True(t, hasReason, "reason field should always be present in JSON, even when empty")
}

func TestPublisher_PublishPaymentFailed_Dedup(t *testing.T) {
	publisher, stream := setupPublisherWithStream(t)
	orderID := uuid.New()
	evt := domain.PaymentFailed{OrderID: orderID, Reason: "declined"}

	require.NoError(t, publisher.PublishPaymentFailed(t.Context(), evt))
	require.NoError(t, publisher.PublishPaymentFailed(t.Context(), evt))

	info, err := stream.Info(context.Background())
	require.NoError(t, err)
	require.Equal(t, uint64(1), info.State.Msgs, "NATS should deduplicate same payment.failed event")
}

func TestPublisher_PublishPaymentSucceeded(t *testing.T) {
	publisher, stream := setupPublisherWithStream(t)
	orderID := uuid.New()

	require.NoError(t, publisher.PublishPaymentSucceeded(t.Context(), domain.PaymentSucceeded{
		OrderID:  orderID,
		ChargeID: "ch_abc123",
	}))

	msg := readOneMessage(t, stream)
	require.Equal(t, "payment.succeeded", msg.Subject())
	assertMsgID(t, msg, "payment-succeeded-"+orderID.String())
	assertJSONField(t, msg, "order_id", orderID.String())
	assertJSONField(t, msg, "charge_id", "ch_abc123")
}

func TestPublisher_PublishPaymentSucceeded_EmptyChargeID(t *testing.T) {
	publisher, stream := setupPublisherWithStream(t)
	orderID := uuid.New()

	require.NoError(t, publisher.PublishPaymentSucceeded(t.Context(), domain.PaymentSucceeded{
		OrderID:  orderID,
		ChargeID: "",
	}))

	msg := readOneMessage(t, stream)
	assertJSONField(t, msg, "charge_id", "")

	var payload map[string]any
	require.NoError(t, json.Unmarshal(msg.Data(), &payload))
	_, hasChargeID := payload["charge_id"]
	require.True(t, hasChargeID, "charge_id field should always be present in JSON, even when empty")
}

func TestPublisher_PublishPaymentSucceeded_Dedup(t *testing.T) {
	publisher, stream := setupPublisherWithStream(t)
	orderID := uuid.New()
	evt := domain.PaymentSucceeded{OrderID: orderID, ChargeID: "ch_1"}

	require.NoError(t, publisher.PublishPaymentSucceeded(t.Context(), evt))
	require.NoError(t, publisher.PublishPaymentSucceeded(t.Context(), evt))

	info, err := stream.Info(context.Background())
	require.NoError(t, err)
	require.Equal(t, uint64(1), info.State.Msgs, "NATS should deduplicate same payment.succeeded event")
}

func TestPublisher_DifferentEventTypesSameOrder(t *testing.T) {
	publisher, stream := setupPublisherWithStream(t)
	orderID := uuid.New()

	require.NoError(t, publisher.PublishOrderCreated(t.Context(), domain.OrderCreated{OrderID: orderID}))
	require.NoError(t, publisher.PublishPaymentFailed(t.Context(), domain.PaymentFailed{OrderID: orderID, Reason: "x"}))
	require.NoError(t, publisher.PublishPaymentSucceeded(t.Context(), domain.PaymentSucceeded{OrderID: orderID, ChargeID: "ch_1"}))

	info, err := stream.Info(context.Background())
	require.NoError(t, err)
	require.Equal(t, uint64(3), info.State.Msgs,
		"three different event types for the same order ID must produce three messages (different Nats-Msg-Id)")
}

func TestPublisher_Errors(t *testing.T) {
	type publisherCall func(*natsAdapter.Publisher, context.Context) error

	calls := []struct {
		name string
		call publisherCall
	}{
		{
			name: "PublishOrderCreated",
			call: func(p *natsAdapter.Publisher, ctx context.Context) error {
				return p.PublishOrderCreated(ctx, domain.OrderCreated{OrderID: uuid.New()})
			},
		},
		{
			name: "PublishPaymentFailed",
			call: func(p *natsAdapter.Publisher, ctx context.Context) error {
				return p.PublishPaymentFailed(ctx, domain.PaymentFailed{OrderID: uuid.New(), Reason: "x"})
			},
		},
		{
			name: "PublishPaymentSucceeded",
			call: func(p *natsAdapter.Publisher, ctx context.Context) error {
				return p.PublishPaymentSucceeded(ctx, domain.PaymentSucceeded{OrderID: uuid.New(), ChargeID: "ch_1"})
			},
		},
	}

	t.Run("context canceled", func(t *testing.T) {
		for _, tc := range calls {
			t.Run(tc.name, func(t *testing.T) {
				publisher, _ := setupPublisherWithStream(t)
				ctx, cancel := context.WithCancel(context.Background())
				cancel()

				err := tc.call(publisher, ctx)
				require.Error(t, err, "publish with canceled context should fail")
			})
		}
	})

	t.Run("stream missing", func(t *testing.T) {
		for _, tc := range calls {
			t.Run(tc.name, func(t *testing.T) {
				publisher := setupPublisherWithoutStream(t)

				err := tc.call(publisher, t.Context())
				require.Error(t, err, "publish with no matching stream should fail")
			})
		}
	})

	t.Run("connection closed", func(t *testing.T) {
		for _, tc := range calls {
			t.Run(tc.name, func(t *testing.T) {
				conn, err := natslib.Connect(testConnStr)
				require.NoError(t, err)

				js, err := jetstream.New(conn)
				require.NoError(t, err)

				conn.Close()

				publisher := natsAdapter.NewPublisher(js)
				err = tc.call(publisher, t.Context())
				require.Error(t, err, "publish with closed connection should fail")
			})
		}
	})
}
func TestPublisher_PublishOrderFailed(t *testing.T) {
	publisher, stream := setupPublisherWithStream(t)
	orderID := uuid.New()

	require.NoError(t, publisher.PublishOrderFailed(t.Context(), domain.OrderFailed{
		OrderID: orderID,
		Reason:  "payment declined",
	}))

	msg := readOneMessage(t, stream)
	require.Equal(t, "order.failed", msg.Subject())
	assertMsgID(t, msg, "order-failed-"+orderID.String())
	assertJSONField(t, msg, "order_id", orderID.String())
	assertJSONField(t, msg, "reason", "payment declined")
}

func TestPublisher_PublishOrderFailed_EmptyReasonOmitted(t *testing.T) {
	publisher, stream := setupPublisherWithStream(t)
	orderID := uuid.New()

	require.NoError(t, publisher.PublishOrderFailed(t.Context(), domain.OrderFailed{
		OrderID: orderID,
		Reason:  "",
	}))

	msg := readOneMessage(t, stream)

	var payload map[string]any
	require.NoError(t, json.Unmarshal(msg.Data(), &payload))

	_, hasReason := payload["reason"]
	require.False(t, hasReason,
		"OrderFailed.Reason has omitempty — empty reason must be omitted from JSON, unlike PaymentFailed.Reason")
	assertJSONField(t, msg, "order_id", orderID.String())
}

func TestPublisher_PublishOrderFailed_Dedup(t *testing.T) {
	publisher, stream := setupPublisherWithStream(t)
	orderID := uuid.New()
	evt := domain.OrderFailed{OrderID: orderID, Reason: "declined"}

	require.NoError(t, publisher.PublishOrderFailed(t.Context(), evt))
	require.NoError(t, publisher.PublishOrderFailed(t.Context(), evt))

	info, err := stream.Info(context.Background())
	require.NoError(t, err)
	require.Equal(t, uint64(1), info.State.Msgs, "NATS should deduplicate same order.failed event")
}

func TestPublisher_PublishOrderFailed_DedupIgnoresReason(t *testing.T) {
	publisher, stream := setupPublisherWithStream(t)
	orderID := uuid.New()

	require.NoError(t, publisher.PublishOrderFailed(t.Context(), domain.OrderFailed{
		OrderID: orderID,
		Reason:  "first reason",
	}))
	require.NoError(t, publisher.PublishOrderFailed(t.Context(), domain.OrderFailed{
		OrderID: orderID,
		Reason:  "different reason",
	}))

	info, err := stream.Info(context.Background())
	require.NoError(t, err)
	require.Equal(t, uint64(1), info.State.Msgs,
		"dedup is by order_id (Nats-Msg-Id) — different reasons for the same order dedup to one message")
}

func TestPublisher_PublishOrderPaid(t *testing.T) {
	publisher, stream := setupPublisherWithStream(t)
	orderID := uuid.New()

	require.NoError(t, publisher.PublishOrderPaid(t.Context(), domain.OrderPaid{OrderID: orderID}))

	msg := readOneMessage(t, stream)
	require.Equal(t, "order.paid", msg.Subject())
	assertMsgID(t, msg, "order-paid-"+orderID.String())
	assertJSONField(t, msg, "order_id", orderID.String())
}

func TestPublisher_PublishOrderPaid_Dedup(t *testing.T) {
	publisher, stream := setupPublisherWithStream(t)
	orderID := uuid.New()
	evt := domain.OrderPaid{OrderID: orderID}

	require.NoError(t, publisher.PublishOrderPaid(t.Context(), evt))
	require.NoError(t, publisher.PublishOrderPaid(t.Context(), evt))

	info, err := stream.Info(context.Background())
	require.NoError(t, err)
	require.Equal(t, uint64(1), info.State.Msgs, "NATS should deduplicate same order.paid event")
}

func TestPublisher_PublishOrderPaid_MultipleOrders(t *testing.T) {
	publisher, stream := setupPublisherWithStream(t)
	orderID1 := uuid.New()
	orderID2 := uuid.New()

	require.NoError(t, publisher.PublishOrderPaid(t.Context(), domain.OrderPaid{OrderID: orderID1}))
	require.NoError(t, publisher.PublishOrderPaid(t.Context(), domain.OrderPaid{OrderID: orderID2}))

	info, err := stream.Info(context.Background())
	require.NoError(t, err)
	require.Equal(t, uint64(2), info.State.Msgs, "different order IDs must produce distinct messages")
}

func TestPublisher_OrderLifecycleDistinctMessages(t *testing.T) {
	publisher, stream := setupPublisherWithStream(t)
	orderID := uuid.New()

	require.NoError(t, publisher.PublishOrderPaid(t.Context(), domain.OrderPaid{OrderID: orderID}))
	require.NoError(t, publisher.PublishOrderFailed(t.Context(), domain.OrderFailed{OrderID: orderID, Reason: "x"}))
	require.NoError(t, publisher.PublishPaymentSucceeded(t.Context(), domain.PaymentSucceeded{OrderID: orderID, ChargeID: "ch_1"}))
	require.NoError(t, publisher.PublishPaymentFailed(t.Context(), domain.PaymentFailed{OrderID: orderID, Reason: "y"}))

	info, err := stream.Info(context.Background())
	require.NoError(t, err)
	require.Equal(t, uint64(4), info.State.Msgs,
		"four distinct event types for the same order ID must produce four messages (different Nats-Msg-Id prefixes)")
}

func TestPublisher_Errors_OrderFailedOrderPaid(t *testing.T) {
	type publisherCall func(*natsAdapter.Publisher, context.Context) error

	calls := []struct {
		name string
		call publisherCall
	}{
		{
			name: "PublishOrderFailed",
			call: func(p *natsAdapter.Publisher, ctx context.Context) error {
				return p.PublishOrderFailed(ctx, domain.OrderFailed{OrderID: uuid.New(), Reason: "x"})
			},
		},
		{
			name: "PublishOrderPaid",
			call: func(p *natsAdapter.Publisher, ctx context.Context) error {
				return p.PublishOrderPaid(ctx, domain.OrderPaid{OrderID: uuid.New()})
			},
		},
	}

	t.Run("context canceled", func(t *testing.T) {
		for _, tc := range calls {
			t.Run(tc.name, func(t *testing.T) {
				publisher, _ := setupPublisherWithStream(t)
				ctx, cancel := context.WithCancel(context.Background())
				cancel()

				err := tc.call(publisher, ctx)
				require.Error(t, err, "publish with canceled context should fail")
			})
		}
	})

	t.Run("stream missing", func(t *testing.T) {
		for _, tc := range calls {
			t.Run(tc.name, func(t *testing.T) {
				publisher := setupPublisherWithoutStream(t)

				err := tc.call(publisher, t.Context())
				require.Error(t, err, "publish with no matching stream should fail")
			})
		}
	})

	t.Run("connection closed", func(t *testing.T) {
		for _, tc := range calls {
			t.Run(tc.name, func(t *testing.T) {
				conn, err := natslib.Connect(testConnStr)
				require.NoError(t, err)

				js, err := jetstream.New(conn)
				require.NoError(t, err)

				conn.Close()

				publisher := natsAdapter.NewPublisher(js)
				err = tc.call(publisher, t.Context())
				require.Error(t, err, "publish with closed connection should fail")
			})
		}
	})
}
