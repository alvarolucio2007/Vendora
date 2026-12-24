package nats_test

import (
	"context"
	"encoding/json"
	"errors"
	"maps"
	"testing"
	"time"
	"uuid"

	natslib "github.com/nats-io/nats.go"
	"github.com/nats-io/nats.go/jetstream"
	"github.com/stretchr/testify/require"
	"go.uber.org/mock/gomock"

	paymentworker "github.com/alvarolucio2007/vendora/internal/adapters/inbound/nats"
	"github.com/alvarolucio2007/vendora/internal/adapters/outbound/nats"
	"github.com/alvarolucio2007/vendora/internal/domain"
	"github.com/alvarolucio2007/vendora/internal/mocks"
	"github.com/alvarolucio2007/vendora/internal/service"
)

var _ jetstream.Msg = (*paymentStubMsg)(nil)

type paymentStubMsg struct {
	subject string
	data    []byte
	headers map[string][]string
	meta    *jetstream.MsgMetadata

	ackCount  int
	termCount int
	nakCount  int
	nakDelay  time.Duration
}

func (m *paymentStubMsg) Subject() string { return m.subject }
func (m *paymentStubMsg) Data() []byte    { return m.data }
func (m *paymentStubMsg) Headers() natslib.Header {
	if m.headers == nil {
		return nil
	}
	h := natslib.Header{}
	maps.Copy(h, m.headers)
	return h
}
func (m *paymentStubMsg) Metadata() (*jetstream.MsgMetadata, error) { return m.meta, nil }
func (m *paymentStubMsg) Reply() string                             { return "" }
func (m *paymentStubMsg) Ack() error                                { m.ackCount++; return nil }
func (m *paymentStubMsg) DoubleAck(context.Context) error           { m.ackCount++; return nil }
func (m *paymentStubMsg) Nak() error                                { m.nakCount++; return nil }
func (m *paymentStubMsg) NakWithDelay(d time.Duration) error {
	m.nakCount++
	m.nakDelay = d
	return nil
}
func (m *paymentStubMsg) InProgress() error           { return nil }
func (m *paymentStubMsg) Term() error                 { m.termCount++; return nil }
func (m *paymentStubMsg) TermWithReason(string) error { m.termCount++; return nil }

func paymentMsg(subject string, data []byte, meta *jetstream.MsgMetadata, headers map[string][]string) *paymentStubMsg {
	return &paymentStubMsg{subject: subject, data: data, meta: meta, headers: headers}
}

func orderCreatedPaymentMsg(t *testing.T, orderID uuid.UUID, delivery uint64) *paymentStubMsg {
	t.Helper()
	data, err := json.Marshal(nats.OrderCreated{OrderID: orderID})
	require.NoError(t, err)
	return paymentMsg("order.created", data, &jetstream.MsgMetadata{NumDelivered: delivery}, nil)
}

func setupPaymentHandlerWithDLQ(t *testing.T) (
	*paymentworker.PaymentHandler,
	*mocks.MockOrderRepository,
	*mocks.MockPaymentRepository,
	*mocks.MockPaymentGateway,
	*mocks.MockEventPublisher,
	*mocks.MockDLQPublisher,
) {
	t.Helper()
	ctrl := gomock.NewController(t)
	orderRepo := mocks.NewMockOrderRepository(ctrl)
	paymentRepo := mocks.NewMockPaymentRepository(ctrl)
	gateway := mocks.NewMockPaymentGateway(ctrl)
	publisher := mocks.NewMockEventPublisher(ctrl)
	dlq := mocks.NewMockDLQPublisher(ctrl)

	svc := service.NewPaymentService(orderRepo, paymentRepo, gateway, publisher)
	handler := paymentworker.NewPaymentHandler(svc, dlq, context.Background())
	return handler, orderRepo, paymentRepo, gateway, publisher, dlq
}

func TestPaymentHandler_Handle(t *testing.T) {
	orderID := uuid.New()

	t.Run("should Ack on idempotent Paid order", func(t *testing.T) {
		handler, orderRepo, _, _, _, dlq := setupPaymentHandlerWithDLQ(t)
		orderRepo.EXPECT().GetOrderByID(gomock.Any(), orderID).Return(domain.Order{
			ID: orderID, Status: domain.StatusPaid, TotalCents: 1000,
		}, nil)
		dlq.EXPECT().PublishDLQ(gomock.Any(), gomock.Any(), gomock.Any()).Times(0)

		msg := orderCreatedPaymentMsg(t, orderID, 1)
		handler.Handle(msg)

		require.Equal(t, 1, msg.ackCount)
		require.Equal(t, 0, msg.termCount)
		require.Equal(t, 0, msg.nakCount)
	})

	t.Run("should Ack on Cancelled and Failed orders (no-op)", func(t *testing.T) {
		for _, status := range []domain.OrderStatus{domain.StatusCancelled, domain.StatusFailed} {
			handler, orderRepo, _, _, _, dlq := setupPaymentHandlerWithDLQ(t)
			orderRepo.EXPECT().GetOrderByID(gomock.Any(), orderID).Return(domain.Order{
				ID: orderID, Status: status, TotalCents: 1000,
			}, nil)
			dlq.EXPECT().PublishDLQ(gomock.Any(), gomock.Any(), gomock.Any()).Times(0)

			msg := orderCreatedPaymentMsg(t, orderID, 1)
			handler.Handle(msg)

			require.Equal(t, 1, msg.ackCount)
			require.Equal(t, 0, msg.termCount)
			require.Equal(t, 0, msg.nakCount)
		}
	})

	t.Run("should Term and DLQ on permanent domain errors", func(t *testing.T) {
		errs := []error{
			domain.ErrOrderNotFound,
			domain.ErrInvalidTransition,
			domain.ErrInvalidOrderID,
		}

		for _, targetErr := range errs {
			handler, orderRepo, _, _, _, dlq := setupPaymentHandlerWithDLQ(t)
			orderRepo.EXPECT().GetOrderByID(gomock.Any(), orderID).Return(domain.Order{}, targetErr)
			dlq.EXPECT().PublishDLQ(gomock.Any(), "order.created", gomock.Any()).DoAndReturn(
				func(_ context.Context, _ string, env domain.DLQMessage) error {
					require.Equal(t, "order.created", env.OriginalSubject)
					require.Equal(t, "payment-worker", env.Consumer)
					require.Equal(t, uint64(2), env.DeliveryCount)
					require.Contains(t, env.Reason, targetErr.Error())
					require.False(t, env.FailedAt.IsZero())
					return nil
				})

			msg := orderCreatedPaymentMsg(t, orderID, 2)
			handler.Handle(msg)

			require.Equal(t, 1, msg.termCount)
			require.Equal(t, 0, msg.ackCount)
			require.Equal(t, 0, msg.nakCount)
		}
	})

	t.Run("should Nak(5s) on ErrOrderAlreadyProcessing below threshold", func(t *testing.T) {
		handler, orderRepo, _, _, _, dlq := setupPaymentHandlerWithDLQ(t)
		orderRepo.EXPECT().GetOrderByID(gomock.Any(), orderID).Return(domain.Order{
			ID: orderID, Status: domain.StatusPending, TotalCents: 1000,
		}, nil)
		orderRepo.EXPECT().TransitionOrderStatus(
			gomock.Any(), orderID, domain.StatusPending, domain.StatusProcessing, gomock.Any(),
		).Return(false, nil)
		dlq.EXPECT().PublishDLQ(gomock.Any(), gomock.Any(), gomock.Any()).Times(0)

		msg := orderCreatedPaymentMsg(t, orderID, 1)
		handler.Handle(msg)

		require.Equal(t, 1, msg.nakCount)
		require.Equal(t, 5*time.Second, msg.nakDelay)
		require.Equal(t, 0, msg.termCount)
	})

	t.Run("should still Nak on delivery 4", func(t *testing.T) {
		handler, orderRepo, _, _, _, dlq := setupPaymentHandlerWithDLQ(t)
		orderRepo.EXPECT().GetOrderByID(gomock.Any(), orderID).Return(domain.Order{
			ID: orderID, Status: domain.StatusPending, TotalCents: 1000,
		}, nil)
		orderRepo.EXPECT().TransitionOrderStatus(
			gomock.Any(), orderID, domain.StatusPending, domain.StatusProcessing, gomock.Any(),
		).Return(false, nil)
		dlq.EXPECT().PublishDLQ(gomock.Any(), gomock.Any(), gomock.Any()).Times(0)

		msg := orderCreatedPaymentMsg(t, orderID, 4)
		handler.Handle(msg)

		require.Equal(t, 1, msg.nakCount)
		require.Equal(t, 0, msg.termCount)
	})

	t.Run("should Term and DLQ on ErrOrderAlreadyProcessing at delivery 5", func(t *testing.T) {
		handler, orderRepo, _, _, _, dlq := setupPaymentHandlerWithDLQ(t)
		orderRepo.EXPECT().GetOrderByID(gomock.Any(), orderID).Return(domain.Order{
			ID: orderID, Status: domain.StatusPending, TotalCents: 1000,
		}, nil)
		orderRepo.EXPECT().TransitionOrderStatus(
			gomock.Any(), orderID, domain.StatusPending, domain.StatusProcessing, gomock.Any(),
		).Return(false, nil)
		dlq.EXPECT().PublishDLQ(gomock.Any(), "order.created", gomock.Any()).DoAndReturn(
			func(_ context.Context, _ string, env domain.DLQMessage) error {
				require.Contains(t, env.Reason, "max deliveries exceeded")
				require.Equal(t, uint64(5), env.DeliveryCount)
				return nil
			})

		msg := orderCreatedPaymentMsg(t, orderID, 5)
		handler.Handle(msg)

		require.Equal(t, 1, msg.termCount)
		require.Equal(t, 0, msg.nakCount)
	})

	t.Run("should Nak(10s) on generic error below threshold", func(t *testing.T) {
		handler, orderRepo, paymentRepo, _, _, dlq := setupPaymentHandlerWithDLQ(t)
		orderRepo.EXPECT().GetOrderByID(gomock.Any(), orderID).Return(domain.Order{
			ID: orderID, Status: domain.StatusProcessing, TotalCents: 1000,
		}, nil)
		paymentRepo.EXPECT().UpsertPending(gomock.Any(), gomock.Any()).
			Return(domain.PaymentAttempt{}, errors.New("db timeout"))
		dlq.EXPECT().PublishDLQ(gomock.Any(), gomock.Any(), gomock.Any()).Times(0)

		msg := orderCreatedPaymentMsg(t, orderID, 1)
		handler.Handle(msg)

		require.Equal(t, 1, msg.nakCount)
		require.Equal(t, 10*time.Second, msg.nakDelay)
		require.Equal(t, 0, msg.termCount)
	})

	t.Run("should Term and DLQ on generic error at delivery 5", func(t *testing.T) {
		handler, orderRepo, paymentRepo, _, _, dlq := setupPaymentHandlerWithDLQ(t)
		orderRepo.EXPECT().GetOrderByID(gomock.Any(), orderID).Return(domain.Order{
			ID: orderID, Status: domain.StatusProcessing, TotalCents: 1000,
		}, nil)
		paymentRepo.EXPECT().UpsertPending(gomock.Any(), gomock.Any()).
			Return(domain.PaymentAttempt{}, errors.New("db timeout"))
		dlq.EXPECT().PublishDLQ(gomock.Any(), "order.created", gomock.Any()).DoAndReturn(
			func(_ context.Context, _ string, env domain.DLQMessage) error {
				require.Contains(t, env.Reason, "max deliveries exceeded")
				require.Contains(t, env.Reason, "db timeout")
				return nil
			})

		msg := orderCreatedPaymentMsg(t, orderID, 5)
		handler.Handle(msg)

		require.Equal(t, 1, msg.termCount)
		require.Equal(t, 0, msg.nakCount)
	})

	t.Run("delivery 6 (over threshold) still Term and DLQ", func(t *testing.T) {
		handler, orderRepo, _, _, _, dlq := setupPaymentHandlerWithDLQ(t)
		orderRepo.EXPECT().GetOrderByID(gomock.Any(), orderID).Return(domain.Order{}, errors.New("transient"))
		dlq.EXPECT().PublishDLQ(gomock.Any(), "order.created", gomock.Any()).Return(nil)

		msg := orderCreatedPaymentMsg(t, orderID, 6)
		handler.Handle(msg)

		require.Equal(t, 1, msg.termCount)
	})

	t.Run("nil metadata treated as delivery 0", func(t *testing.T) {
		handler, orderRepo, _, _, _, dlq := setupPaymentHandlerWithDLQ(t)
		orderRepo.EXPECT().GetOrderByID(gomock.Any(), orderID).Return(domain.Order{}, errors.New("transient"))
		dlq.EXPECT().PublishDLQ(gomock.Any(), gomock.Any(), gomock.Any()).Times(0)

		data, err := json.Marshal(nats.OrderCreated{OrderID: orderID})
		require.NoError(t, err)
		msg := paymentMsg("order.created", data, nil, nil)
		handler.Handle(msg)

		require.Equal(t, 1, msg.nakCount)
		require.Equal(t, 10*time.Second, msg.nakDelay)
	})
}

func TestPaymentHandler_Handle_JSONEdgeCases(t *testing.T) {
	t.Run("malformed JSON payloads Term and DLQ", func(t *testing.T) {
		payloads := [][]byte{
			[]byte(`{invalid`),
			[]byte{},
			[]byte(`[]`),
			[]byte(`"hello"`),
			[]byte(`{"order_id":"not-a-uuid"}`),
			[]byte(`{"order_id":123}`),
		}

		for _, payload := range payloads {
			handler, _, _, _, _, dlq := setupPaymentHandlerWithDLQ(t)
			dlq.EXPECT().PublishDLQ(gomock.Any(), "order.created", gomock.Any()).DoAndReturn(
				func(_ context.Context, _ string, env domain.DLQMessage) error {
					require.Contains(t, env.Reason, "invalid payload:")
					require.Equal(t, json.RawMessage(payload), env.Payload)
					return nil
				})

			msg := paymentMsg("order.created", payload, &jetstream.MsgMetadata{NumDelivered: 1}, nil)
			handler.Handle(msg)

			require.Equal(t, 1, msg.termCount)
			require.Equal(t, 0, msg.ackCount)
			require.Equal(t, 0, msg.nakCount)
		}
	})

	t.Run("null JSON -> zero UUID -> ErrOrderNotFound -> Term DLQ", func(t *testing.T) {
		handler, orderRepo, _, _, _, dlq := setupPaymentHandlerWithDLQ(t)
		orderRepo.EXPECT().GetOrderByID(gomock.Any(), uuid.Nil()).Return(domain.Order{}, domain.ErrOrderNotFound)
		dlq.EXPECT().PublishDLQ(gomock.Any(), "order.created", gomock.Any()).Return(nil)

		msg := paymentMsg("order.created", []byte(`null`), &jetstream.MsgMetadata{NumDelivered: 1}, nil)
		handler.Handle(msg)

		require.Equal(t, 1, msg.termCount)
	})

	t.Run("extra unknown fields ignored", func(t *testing.T) {
		orderID := uuid.New()
		handler, orderRepo, _, _, _, dlq := setupPaymentHandlerWithDLQ(t)
		orderRepo.EXPECT().GetOrderByID(gomock.Any(), orderID).Return(domain.Order{
			ID: orderID, Status: domain.StatusPaid,
		}, nil)
		dlq.EXPECT().PublishDLQ(gomock.Any(), gomock.Any(), gomock.Any()).Times(0)

		data := []byte(`{"order_id":"` + orderID.String() + `","extra":123,"nested":{"a":1}}`)
		msg := paymentMsg("order.created", data, &jetstream.MsgMetadata{NumDelivered: 1}, nil)
		handler.Handle(msg)

		require.Equal(t, 1, msg.ackCount)
	})

	t.Run("headers flattened to DLQ", func(t *testing.T) {
		handler, _, _, _, _, dlq := setupPaymentHandlerWithDLQ(t)
		dlq.EXPECT().PublishDLQ(gomock.Any(), "order.created", gomock.Any()).DoAndReturn(
			func(_ context.Context, _ string, env domain.DLQMessage) error {
				require.Equal(t, map[string]string{
					"traceparent": "00-abc-def-01",
					"X-Custom":    "value1",
				}, env.Headers)
				return nil
			})

		msg := paymentMsg("order.created", []byte(`{invalid`), &jetstream.MsgMetadata{NumDelivered: 1}, map[string][]string{
			"traceparent": {"00-abc-def-01"},
			"X-Custom":    {"value1", "value2"},
		})
		handler.Handle(msg)

		require.Equal(t, 1, msg.termCount)
	})

	t.Run("empty headers become nil in DLQ", func(t *testing.T) {
		handler, _, _, _, _, dlq := setupPaymentHandlerWithDLQ(t)
		dlq.EXPECT().PublishDLQ(gomock.Any(), "order.created", gomock.Any()).DoAndReturn(
			func(_ context.Context, _ string, env domain.DLQMessage) error {
				require.Nil(t, env.Headers)
				return nil
			})

		msg := paymentMsg("order.created", []byte(`{invalid`), &jetstream.MsgMetadata{NumDelivered: 1}, nil)
		handler.Handle(msg)

		require.Equal(t, 1, msg.termCount)
	})
}

func TestPaymentHandler_Handle_DLQFailureHandling(t *testing.T) {
	orderID := uuid.New()

	t.Run("DLQ publish failure does not abort Term", func(t *testing.T) {
		handler, orderRepo, _, _, _, dlq := setupPaymentHandlerWithDLQ(t)
		orderRepo.EXPECT().GetOrderByID(gomock.Any(), orderID).Return(domain.Order{}, domain.ErrOrderNotFound)
		dlq.EXPECT().PublishDLQ(gomock.Any(), "order.created", gomock.Any()).Return(errors.New("nats down"))

		msg := orderCreatedPaymentMsg(t, orderID, 1)
		handler.Handle(msg)

		require.Equal(t, 1, msg.termCount)
		require.Equal(t, 0, msg.nakCount)
	})

	t.Run("DLQ publish failure on max deliveries still Term", func(t *testing.T) {
		handler, orderRepo, _, _, _, dlq := setupPaymentHandlerWithDLQ(t)
		orderRepo.EXPECT().GetOrderByID(gomock.Any(), orderID).Return(domain.Order{}, errors.New("transient"))
		dlq.EXPECT().PublishDLQ(gomock.Any(), "order.created", gomock.Any()).Return(errors.New("nats down"))

		msg := orderCreatedPaymentMsg(t, orderID, 5)
		handler.Handle(msg)

		require.Equal(t, 1, msg.termCount)
	})
}

func TestPaymentHandler_Handle_Invariants(t *testing.T) {
	orderID := uuid.New()

	t.Run("exactly one terminal action on Ack", func(t *testing.T) {
		handler, orderRepo, _, _, _, dlq := setupPaymentHandlerWithDLQ(t)
		orderRepo.EXPECT().GetOrderByID(gomock.Any(), orderID).Return(domain.Order{ID: orderID, Status: domain.StatusPaid}, nil)
		dlq.EXPECT().PublishDLQ(gomock.Any(), gomock.Any(), gomock.Any()).Times(0)

		msg := orderCreatedPaymentMsg(t, orderID, 1)
		handler.Handle(msg)
		require.Equal(t, 1, msg.ackCount+msg.termCount+msg.nakCount)
	})

	t.Run("exactly one terminal action on permanent error", func(t *testing.T) {
		handler, orderRepo, _, _, _, dlq := setupPaymentHandlerWithDLQ(t)
		orderRepo.EXPECT().GetOrderByID(gomock.Any(), orderID).Return(domain.Order{}, domain.ErrOrderNotFound)
		dlq.EXPECT().PublishDLQ(gomock.Any(), gomock.Any(), gomock.Any()).Return(nil)

		msg := orderCreatedPaymentMsg(t, orderID, 1)
		handler.Handle(msg)
		require.Equal(t, 1, msg.ackCount+msg.termCount+msg.nakCount)
	})

	t.Run("exactly one terminal action on transient below threshold", func(t *testing.T) {
		handler, orderRepo, _, _, _, dlq := setupPaymentHandlerWithDLQ(t)
		orderRepo.EXPECT().GetOrderByID(gomock.Any(), orderID).Return(domain.Order{}, errors.New("transient"))
		dlq.EXPECT().PublishDLQ(gomock.Any(), gomock.Any(), gomock.Any()).Times(0)

		msg := orderCreatedPaymentMsg(t, orderID, 1)
		handler.Handle(msg)
		require.Equal(t, 1, msg.ackCount+msg.termCount+msg.nakCount)
	})

	t.Run("exactly one terminal action on transient at threshold", func(t *testing.T) {
		handler, orderRepo, _, _, _, dlq := setupPaymentHandlerWithDLQ(t)
		orderRepo.EXPECT().GetOrderByID(gomock.Any(), orderID).Return(domain.Order{}, errors.New("transient"))
		dlq.EXPECT().PublishDLQ(gomock.Any(), gomock.Any(), gomock.Any()).Return(nil)

		msg := orderCreatedPaymentMsg(t, orderID, 5)
		handler.Handle(msg)
		require.Equal(t, 1, msg.ackCount+msg.termCount+msg.nakCount)
	})

	t.Run("exactly one terminal action on malformed JSON", func(t *testing.T) {
		handler, _, _, _, _, dlq := setupPaymentHandlerWithDLQ(t)
		dlq.EXPECT().PublishDLQ(gomock.Any(), gomock.Any(), gomock.Any()).Return(nil)

		msg := paymentMsg("order.created", []byte(`{bad`), &jetstream.MsgMetadata{NumDelivered: 1}, nil)
		handler.Handle(msg)
		require.Equal(t, 1, msg.ackCount+msg.termCount+msg.nakCount)
	})
}

func TestPaymentHandler_Handle_ContextPropagation(t *testing.T) {
	orderID := uuid.New()

	t.Run("baseCtx values and 20s deadline propagate to service", func(t *testing.T) {
		ctrl := gomock.NewController(t)
		orderRepo := mocks.NewMockOrderRepository(ctrl)
		paymentRepo := mocks.NewMockPaymentRepository(ctrl)
		gateway := mocks.NewMockPaymentGateway(ctrl)
		publisher := mocks.NewMockEventPublisher(ctrl)
		dlq := mocks.NewMockDLQPublisher(ctrl)
		svc := service.NewPaymentService(orderRepo, paymentRepo, gateway, publisher)

		type ctxKey string
		baseCtx := context.WithValue(context.Background(), ctxKey("trace"), "payment-1")
		handler := paymentworker.NewPaymentHandler(svc, dlq, baseCtx)

		orderRepo.EXPECT().GetOrderByID(gomock.Any(), orderID).DoAndReturn(
			func(ctx context.Context, _ uuid.UUID) (domain.Order, error) {
				require.Equal(t, "payment-1", ctx.Value(ctxKey("trace")))
				deadline, ok := ctx.Deadline()
				require.True(t, ok, "20s timeout must be applied")
				remaining := time.Until(deadline)
				require.Greater(t, remaining, 18*time.Second)
				require.LessOrEqual(t, remaining, 20*time.Second)
				return domain.Order{ID: orderID, Status: domain.StatusPaid}, nil
			})
		dlq.EXPECT().PublishDLQ(gomock.Any(), gomock.Any(), gomock.Any()).Times(0)

		msg := orderCreatedPaymentMsg(t, orderID, 1)
		handler.Handle(msg)
		require.Equal(t, 1, msg.ackCount)
	})

	t.Run("baseCtx canceled -> Nak(10s) below threshold", func(t *testing.T) {
		ctrl := gomock.NewController(t)
		orderRepo := mocks.NewMockOrderRepository(ctrl)
		paymentRepo := mocks.NewMockPaymentRepository(ctrl)
		gateway := mocks.NewMockPaymentGateway(ctrl)
		publisher := mocks.NewMockEventPublisher(ctrl)
		dlq := mocks.NewMockDLQPublisher(ctrl)
		svc := service.NewPaymentService(orderRepo, paymentRepo, gateway, publisher)

		ctx, cancel := context.WithCancel(context.Background())
		cancel()
		handler := paymentworker.NewPaymentHandler(svc, dlq, ctx)

		orderRepo.EXPECT().GetOrderByID(gomock.Any(), orderID).Return(domain.Order{}, context.Canceled)
		dlq.EXPECT().PublishDLQ(gomock.Any(), gomock.Any(), gomock.Any()).Times(0)

		msg := orderCreatedPaymentMsg(t, orderID, 1)
		handler.Handle(msg)
		require.Equal(t, 1, msg.nakCount)
		require.Equal(t, 10*time.Second, msg.nakDelay)
	})
}

func TestPaymentHandler_Handle_NilBaseCtxFootgun(t *testing.T) {
	t.Run("nil baseCtx panics in Handle", func(t *testing.T) {
		ctrl := gomock.NewController(t)
		orderRepo := mocks.NewMockOrderRepository(ctrl)
		paymentRepo := mocks.NewMockPaymentRepository(ctrl)
		gateway := mocks.NewMockPaymentGateway(ctrl)
		publisher := mocks.NewMockEventPublisher(ctrl)
		dlq := mocks.NewMockDLQPublisher(ctrl)
		svc := service.NewPaymentService(orderRepo, paymentRepo, gateway, publisher)

		handler := paymentworker.NewPaymentHandler(svc, dlq, nil)
		msg := orderCreatedPaymentMsg(t, uuid.New(), 1)

		require.Panics(t, func() { handler.Handle(msg) })
	})
}
