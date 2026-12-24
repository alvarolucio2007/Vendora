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
	natsAdapter "github.com/alvarolucio2007/vendora/internal/adapters/outbound/nats"
	"github.com/alvarolucio2007/vendora/internal/domain"
	"github.com/alvarolucio2007/vendora/internal/mocks"
	"github.com/alvarolucio2007/vendora/internal/service"
)

var _ jetstream.Msg = (*sagaStubMsg)(nil)

type sagaStubMsg struct {
	subject string
	data    []byte
	headers map[string][]string
	meta    *jetstream.MsgMetadata

	ackCount  int
	termCount int
	nakCount  int
	nakDelay  time.Duration
}

func (m *sagaStubMsg) Subject() string { return m.subject }
func (m *sagaStubMsg) Data() []byte    { return m.data }
func (m *sagaStubMsg) Headers() natslib.Header {
	if m.headers == nil {
		return nil
	}
	h := natslib.Header{}
	maps.Copy(h, m.headers)
	return h
}
func (m *sagaStubMsg) Metadata() (*jetstream.MsgMetadata, error) { return m.meta, nil }
func (m *sagaStubMsg) Reply() string                             { return "" }
func (m *sagaStubMsg) Ack() error                                { m.ackCount++; return nil }
func (m *sagaStubMsg) DoubleAck(context.Context) error           { m.ackCount++; return nil }
func (m *sagaStubMsg) Nak() error                                { m.nakCount++; return nil }
func (m *sagaStubMsg) NakWithDelay(d time.Duration) error        { m.nakCount++; m.nakDelay = d; return nil }
func (m *sagaStubMsg) InProgress() error                         { return nil }
func (m *sagaStubMsg) Term() error                               { m.termCount++; return nil }
func (m *sagaStubMsg) TermWithReason(string) error               { m.termCount++; return nil }

func sagaMsg(subject string, data []byte, meta *jetstream.MsgMetadata, headers map[string][]string) *sagaStubMsg {
	return &sagaStubMsg{subject: subject, data: data, meta: meta, headers: headers}
}

func paymentSucceededSagaMsg(t *testing.T, orderID uuid.UUID, delivery uint64) *sagaStubMsg {
	t.Helper()
	data, err := json.Marshal(natsAdapter.PaymentSucceeded{OrderID: orderID, ChargeID: "ch_x"})
	require.NoError(t, err)
	return sagaMsg("payment.succeeded", data, &jetstream.MsgMetadata{NumDelivered: delivery}, nil)
}

func paymentFailedSagaMsg(t *testing.T, orderID uuid.UUID, reason string, delivery uint64) *sagaStubMsg {
	t.Helper()
	data, err := json.Marshal(natsAdapter.PaymentFailed{OrderID: orderID, Reason: reason})
	require.NoError(t, err)
	return sagaMsg("payment.failed", data, &jetstream.MsgMetadata{NumDelivered: delivery}, nil)
}

func setupOrderSagaHandlerWithDLQ(t *testing.T) (
	*paymentworker.OrderSagaHandler,
	*mocks.MockOrderRepository,
	*mocks.MockEventPublisher,
	*mocks.MockDLQPublisher,
) {
	t.Helper()
	ctrl := gomock.NewController(t)
	orderRepo := mocks.NewMockOrderRepository(ctrl)
	publisher := mocks.NewMockEventPublisher(ctrl)
	dlq := mocks.NewMockDLQPublisher(ctrl)
	svc := service.NewOrderSagaService(orderRepo, publisher)
	handler := paymentworker.NewOrderSagaHandler(svc, dlq, context.Background())
	return handler, orderRepo, publisher, dlq
}

func TestOrderSagaHandler_Handle_PaymentSucceeded(t *testing.T) {
	orderID := uuid.New()

	t.Run("should Ack on happy path", func(t *testing.T) {
		handler, orderRepo, publisher, dlq := setupOrderSagaHandlerWithDLQ(t)
		orderRepo.EXPECT().GetOrderByID(gomock.Any(), orderID).Return(domain.Order{ID: orderID, Status: domain.StatusProcessing}, nil)
		orderRepo.EXPECT().TransitionOrderStatus(gomock.Any(), orderID, domain.StatusProcessing, domain.StatusPaid, gomock.Any()).Return(true, nil)
		publisher.EXPECT().PublishOrderPaid(gomock.Any(), gomock.Any()).Return(nil)
		dlq.EXPECT().PublishDLQ(gomock.Any(), gomock.Any(), gomock.Any()).Times(0)

		msg := paymentSucceededSagaMsg(t, orderID, 1)
		handler.Handle(msg)

		require.Equal(t, 1, msg.ackCount)
		require.Equal(t, 0, msg.termCount)
		require.Equal(t, 0, msg.nakCount)
	})

	t.Run("should Ack on idempotent Paid", func(t *testing.T) {
		handler, orderRepo, publisher, dlq := setupOrderSagaHandlerWithDLQ(t)
		orderRepo.EXPECT().GetOrderByID(gomock.Any(), orderID).Return(domain.Order{ID: orderID, Status: domain.StatusPaid}, nil)
		publisher.EXPECT().PublishOrderPaid(gomock.Any(), gomock.Any()).Return(nil)
		dlq.EXPECT().PublishDLQ(gomock.Any(), gomock.Any(), gomock.Any()).Times(0)

		msg := paymentSucceededSagaMsg(t, orderID, 1)
		handler.Handle(msg)
		require.Equal(t, 1, msg.ackCount)
	})

	t.Run("should Ack on silent no-op Failed", func(t *testing.T) {
		handler, orderRepo, publisher, dlq := setupOrderSagaHandlerWithDLQ(t)
		orderRepo.EXPECT().GetOrderByID(gomock.Any(), orderID).Return(domain.Order{ID: orderID, Status: domain.StatusFailed}, nil)
		publisher.EXPECT().PublishOrderPaid(gomock.Any(), gomock.Any()).Times(0)
		dlq.EXPECT().PublishDLQ(gomock.Any(), gomock.Any(), gomock.Any()).Times(0)

		msg := paymentSucceededSagaMsg(t, orderID, 1)
		handler.Handle(msg)
		require.Equal(t, 1, msg.ackCount)
	})

	t.Run("should Term and DLQ on ErrOrderNotFound", func(t *testing.T) {
		handler, orderRepo, _, dlq := setupOrderSagaHandlerWithDLQ(t)
		orderRepo.EXPECT().GetOrderByID(gomock.Any(), orderID).Return(domain.Order{}, domain.ErrOrderNotFound)
		dlq.EXPECT().PublishDLQ(gomock.Any(), "payment.succeeded", gomock.Any()).DoAndReturn(
			func(_ context.Context, _ string, env domain.DLQMessage) error {
				require.Equal(t, "payment.succeeded", env.OriginalSubject)
				require.Equal(t, "order-saga", env.Consumer)
				require.Equal(t, uint64(1), env.DeliveryCount)
				return nil
			})

		msg := paymentSucceededSagaMsg(t, orderID, 1)
		handler.Handle(msg)
		require.Equal(t, 1, msg.termCount)
	})

	t.Run("should Term and DLQ on Pending (ErrInvalidTransition)", func(t *testing.T) {
		handler, orderRepo, publisher, dlq := setupOrderSagaHandlerWithDLQ(t)
		orderRepo.EXPECT().GetOrderByID(gomock.Any(), orderID).Return(domain.Order{ID: orderID, Status: domain.StatusPending}, nil)
		publisher.EXPECT().PublishOrderPaid(gomock.Any(), gomock.Any()).Times(0)
		dlq.EXPECT().PublishDLQ(gomock.Any(), "payment.succeeded", gomock.Any()).Return(nil)

		msg := paymentSucceededSagaMsg(t, orderID, 1)
		handler.Handle(msg)
		require.Equal(t, 1, msg.termCount)
	})

	t.Run("should Nak(5s) on ErrOrderAlreadyProcessing below threshold", func(t *testing.T) {
		handler, orderRepo, _, dlq := setupOrderSagaHandlerWithDLQ(t)
		orderRepo.EXPECT().GetOrderByID(gomock.Any(), orderID).Return(domain.Order{ID: orderID, Status: domain.StatusProcessing}, nil).Times(2)
		orderRepo.EXPECT().TransitionOrderStatus(gomock.Any(), orderID, domain.StatusProcessing, domain.StatusPaid, gomock.Any()).Return(false, nil)
		dlq.EXPECT().PublishDLQ(gomock.Any(), gomock.Any(), gomock.Any()).Times(0)

		msg := paymentSucceededSagaMsg(t, orderID, 1)
		handler.Handle(msg)
		require.Equal(t, 1, msg.nakCount)
		require.Equal(t, 5*time.Second, msg.nakDelay)
	})

	t.Run("should Term and DLQ on ErrOrderAlreadyProcessing at delivery 5", func(t *testing.T) {
		handler, orderRepo, _, dlq := setupOrderSagaHandlerWithDLQ(t)
		orderRepo.EXPECT().GetOrderByID(gomock.Any(), orderID).Return(domain.Order{ID: orderID, Status: domain.StatusProcessing}, nil).Times(2)
		orderRepo.EXPECT().TransitionOrderStatus(gomock.Any(), orderID, domain.StatusProcessing, domain.StatusPaid, gomock.Any()).Return(false, nil)
		dlq.EXPECT().PublishDLQ(gomock.Any(), "payment.succeeded", gomock.Any()).DoAndReturn(
			func(_ context.Context, _ string, env domain.DLQMessage) error {
				require.Contains(t, env.Reason, "max deliveries exceeded")
				require.Equal(t, uint64(5), env.DeliveryCount)
				return nil
			})

		msg := paymentSucceededSagaMsg(t, orderID, 5)
		handler.Handle(msg)
		require.Equal(t, 1, msg.termCount)
	})

	t.Run("should still Nak on delivery 4", func(t *testing.T) {
		handler, orderRepo, _, dlq := setupOrderSagaHandlerWithDLQ(t)
		orderRepo.EXPECT().GetOrderByID(gomock.Any(), orderID).Return(domain.Order{ID: orderID, Status: domain.StatusProcessing}, nil).Times(2)
		orderRepo.EXPECT().TransitionOrderStatus(gomock.Any(), orderID, domain.StatusProcessing, domain.StatusPaid, gomock.Any()).Return(false, nil)
		dlq.EXPECT().PublishDLQ(gomock.Any(), gomock.Any(), gomock.Any()).Times(0)

		msg := paymentSucceededSagaMsg(t, orderID, 4)
		handler.Handle(msg)
		require.Equal(t, 1, msg.nakCount)
		require.Equal(t, 0, msg.termCount)
	})

	t.Run("should Nak(10s) on generic error below threshold", func(t *testing.T) {
		handler, orderRepo, _, dlq := setupOrderSagaHandlerWithDLQ(t)
		orderRepo.EXPECT().GetOrderByID(gomock.Any(), orderID).Return(domain.Order{ID: orderID, Status: domain.StatusProcessing}, nil)
		orderRepo.EXPECT().TransitionOrderStatus(gomock.Any(), orderID, domain.StatusProcessing, domain.StatusPaid, gomock.Any()).Return(false, errors.New("db deadlock"))
		dlq.EXPECT().PublishDLQ(gomock.Any(), gomock.Any(), gomock.Any()).Times(0)

		msg := paymentSucceededSagaMsg(t, orderID, 1)
		handler.Handle(msg)
		require.Equal(t, 1, msg.nakCount)
		require.Equal(t, 10*time.Second, msg.nakDelay)
	})

	t.Run("should Term and DLQ on generic error at delivery 5", func(t *testing.T) {
		handler, orderRepo, _, dlq := setupOrderSagaHandlerWithDLQ(t)
		orderRepo.EXPECT().GetOrderByID(gomock.Any(), orderID).Return(domain.Order{ID: orderID, Status: domain.StatusProcessing}, nil)
		orderRepo.EXPECT().TransitionOrderStatus(gomock.Any(), orderID, domain.StatusProcessing, domain.StatusPaid, gomock.Any()).Return(false, errors.New("db deadlock"))
		dlq.EXPECT().PublishDLQ(gomock.Any(), "payment.succeeded", gomock.Any()).DoAndReturn(
			func(_ context.Context, _ string, env domain.DLQMessage) error {
				require.Contains(t, env.Reason, "max deliveries exceeded")
				require.Contains(t, env.Reason, "db deadlock")
				return nil
			})

		msg := paymentSucceededSagaMsg(t, orderID, 5)
		handler.Handle(msg)
		require.Equal(t, 1, msg.termCount)
	})

	t.Run("delivery 6 (over threshold) still Term and DLQ", func(t *testing.T) {
		handler, orderRepo, _, dlq := setupOrderSagaHandlerWithDLQ(t)
		orderRepo.EXPECT().GetOrderByID(gomock.Any(), orderID).Return(domain.Order{ID: orderID, Status: domain.StatusProcessing}, nil)
		orderRepo.EXPECT().TransitionOrderStatus(gomock.Any(), orderID, domain.StatusProcessing, domain.StatusPaid, gomock.Any()).Return(false, errors.New("transient"))
		dlq.EXPECT().PublishDLQ(gomock.Any(), gomock.Any(), gomock.Any()).Return(nil)

		msg := paymentSucceededSagaMsg(t, orderID, 6)
		handler.Handle(msg)
		require.Equal(t, 1, msg.termCount)
	})

	t.Run("nil metadata treated as delivery 0", func(t *testing.T) {
		handler, orderRepo, _, dlq := setupOrderSagaHandlerWithDLQ(t)
		orderRepo.EXPECT().GetOrderByID(gomock.Any(), orderID).Return(domain.Order{ID: orderID, Status: domain.StatusProcessing}, nil)
		orderRepo.EXPECT().TransitionOrderStatus(gomock.Any(), orderID, domain.StatusProcessing, domain.StatusPaid, gomock.Any()).Return(false, errors.New("transient"))
		dlq.EXPECT().PublishDLQ(gomock.Any(), gomock.Any(), gomock.Any()).Times(0)

		data, err := json.Marshal(natsAdapter.PaymentSucceeded{OrderID: orderID, ChargeID: "ch_x"})
		require.NoError(t, err)
		msg := sagaMsg("payment.succeeded", data, nil, nil)
		handler.Handle(msg)
		require.Equal(t, 1, msg.nakCount)
	})
}

func TestOrderSagaHandler_Handle_PaymentFailed(t *testing.T) {
	orderID := uuid.New()
	reason := "card declined"

	t.Run("should Ack on happy path", func(t *testing.T) {
		handler, orderRepo, publisher, dlq := setupOrderSagaHandlerWithDLQ(t)
		orderRepo.EXPECT().GetOrderByID(gomock.Any(), orderID).Return(domain.Order{ID: orderID, Status: domain.StatusProcessing}, nil)
		orderRepo.EXPECT().TransitionOrderStatus(gomock.Any(), orderID, domain.StatusProcessing, domain.StatusFailed, gomock.Any()).Return(true, nil)
		publisher.EXPECT().PublishOrderFailed(gomock.Any(), gomock.Any()).DoAndReturn(
			func(_ context.Context, evt domain.OrderFailed) error {
				require.Equal(t, orderID, evt.OrderID)
				require.Equal(t, reason, evt.Reason)
				return nil
			})
		dlq.EXPECT().PublishDLQ(gomock.Any(), gomock.Any(), gomock.Any()).Times(0)

		msg := paymentFailedSagaMsg(t, orderID, reason, 1)
		handler.Handle(msg)
		require.Equal(t, 1, msg.ackCount)
	})

	t.Run("should Ack on idempotent Failed", func(t *testing.T) {
		handler, orderRepo, publisher, dlq := setupOrderSagaHandlerWithDLQ(t)
		orderRepo.EXPECT().GetOrderByID(gomock.Any(), orderID).Return(domain.Order{ID: orderID, Status: domain.StatusFailed}, nil)
		publisher.EXPECT().PublishOrderFailed(gomock.Any(), gomock.Any()).Return(nil)
		dlq.EXPECT().PublishDLQ(gomock.Any(), gomock.Any(), gomock.Any()).Times(0)

		msg := paymentFailedSagaMsg(t, orderID, reason, 1)
		handler.Handle(msg)
		require.Equal(t, 1, msg.ackCount)
	})

	t.Run("should Ack on silent no-op Paid", func(t *testing.T) {
		handler, orderRepo, publisher, dlq := setupOrderSagaHandlerWithDLQ(t)
		orderRepo.EXPECT().GetOrderByID(gomock.Any(), orderID).Return(domain.Order{ID: orderID, Status: domain.StatusPaid}, nil)
		publisher.EXPECT().PublishOrderFailed(gomock.Any(), gomock.Any()).Times(0)
		publisher.EXPECT().PublishOrderPaid(gomock.Any(), gomock.Any()).Times(0)
		dlq.EXPECT().PublishDLQ(gomock.Any(), gomock.Any(), gomock.Any()).Times(0)

		msg := paymentFailedSagaMsg(t, orderID, reason, 1)
		handler.Handle(msg)
		require.Equal(t, 1, msg.ackCount)
	})

	t.Run("should Term and DLQ on ErrOrderNotFound", func(t *testing.T) {
		handler, orderRepo, _, dlq := setupOrderSagaHandlerWithDLQ(t)
		orderRepo.EXPECT().GetOrderByID(gomock.Any(), orderID).Return(domain.Order{}, domain.ErrOrderNotFound)
		dlq.EXPECT().PublishDLQ(gomock.Any(), "payment.failed", gomock.Any()).Return(nil)

		msg := paymentFailedSagaMsg(t, orderID, reason, 1)
		handler.Handle(msg)
		require.Equal(t, 1, msg.termCount)
	})

	t.Run("should Nak(5s) on ErrOrderAlreadyProcessing below threshold", func(t *testing.T) {
		handler, orderRepo, _, dlq := setupOrderSagaHandlerWithDLQ(t)
		orderRepo.EXPECT().GetOrderByID(gomock.Any(), orderID).Return(domain.Order{ID: orderID, Status: domain.StatusProcessing}, nil).Times(2)
		orderRepo.EXPECT().TransitionOrderStatus(gomock.Any(), orderID, domain.StatusProcessing, domain.StatusFailed, gomock.Any()).Return(false, nil)
		dlq.EXPECT().PublishDLQ(gomock.Any(), gomock.Any(), gomock.Any()).Times(0)

		msg := paymentFailedSagaMsg(t, orderID, reason, 1)
		handler.Handle(msg)
		require.Equal(t, 1, msg.nakCount)
		require.Equal(t, 5*time.Second, msg.nakDelay)
	})

	t.Run("should Term and DLQ on ErrOrderAlreadyProcessing at threshold", func(t *testing.T) {
		handler, orderRepo, _, dlq := setupOrderSagaHandlerWithDLQ(t)
		orderRepo.EXPECT().GetOrderByID(gomock.Any(), orderID).Return(domain.Order{ID: orderID, Status: domain.StatusProcessing}, nil).Times(2)
		orderRepo.EXPECT().TransitionOrderStatus(gomock.Any(), orderID, domain.StatusProcessing, domain.StatusFailed, gomock.Any()).Return(false, nil)
		dlq.EXPECT().PublishDLQ(gomock.Any(), "payment.failed", gomock.Any()).Return(nil)

		msg := paymentFailedSagaMsg(t, orderID, reason, 5)
		handler.Handle(msg)
		require.Equal(t, 1, msg.termCount)
	})

	t.Run("should pass empty reason through", func(t *testing.T) {
		handler, orderRepo, publisher, dlq := setupOrderSagaHandlerWithDLQ(t)
		orderRepo.EXPECT().GetOrderByID(gomock.Any(), orderID).Return(domain.Order{ID: orderID, Status: domain.StatusProcessing}, nil)
		orderRepo.EXPECT().TransitionOrderStatus(gomock.Any(), orderID, domain.StatusProcessing, domain.StatusFailed, gomock.Any()).Return(true, nil)
		publisher.EXPECT().PublishOrderFailed(gomock.Any(), gomock.Any()).DoAndReturn(
			func(_ context.Context, evt domain.OrderFailed) error {
				require.Equal(t, "", evt.Reason)
				return nil
			})
		dlq.EXPECT().PublishDLQ(gomock.Any(), gomock.Any(), gomock.Any()).Times(0)

		msg := paymentFailedSagaMsg(t, orderID, "", 1)
		handler.Handle(msg)
		require.Equal(t, 1, msg.ackCount)
	})

	t.Run("should Nak(10s) on generic error below threshold", func(t *testing.T) {
		handler, orderRepo, _, dlq := setupOrderSagaHandlerWithDLQ(t)
		orderRepo.EXPECT().GetOrderByID(gomock.Any(), orderID).Return(domain.Order{ID: orderID, Status: domain.StatusProcessing}, nil)
		orderRepo.EXPECT().TransitionOrderStatus(gomock.Any(), orderID, domain.StatusProcessing, domain.StatusFailed, gomock.Any()).Return(false, errors.New("network error"))
		dlq.EXPECT().PublishDLQ(gomock.Any(), gomock.Any(), gomock.Any()).Times(0)

		msg := paymentFailedSagaMsg(t, orderID, reason, 1)
		handler.Handle(msg)
		require.Equal(t, 1, msg.nakCount)
		require.Equal(t, 10*time.Second, msg.nakDelay)
	})
}

func TestOrderSagaHandler_Handle_JSONEdgeCases(t *testing.T) {
	t.Run("malformed JSON for payment.succeeded", func(t *testing.T) {
		handler, _, _, dlq := setupOrderSagaHandlerWithDLQ(t)
		dlq.EXPECT().PublishDLQ(gomock.Any(), "payment.succeeded", gomock.Any()).DoAndReturn(
			func(_ context.Context, _ string, env domain.DLQMessage) error {
				require.Contains(t, env.Reason, "invalid payload")
				require.Equal(t, json.RawMessage(`{invalid`), env.Payload)
				return nil
			})

		msg := sagaMsg("payment.succeeded", []byte(`{invalid`), &jetstream.MsgMetadata{NumDelivered: 1}, nil)
		handler.Handle(msg)
		require.Equal(t, 1, msg.termCount)
	})

	t.Run("malformed JSON for payment.failed", func(t *testing.T) {
		handler, _, _, dlq := setupOrderSagaHandlerWithDLQ(t)
		dlq.EXPECT().PublishDLQ(gomock.Any(), "payment.failed", gomock.Any()).Return(nil)

		msg := sagaMsg("payment.failed", []byte(`not json`), &jetstream.MsgMetadata{NumDelivered: 1}, nil)
		handler.Handle(msg)
		require.Equal(t, 1, msg.termCount)
	})

	t.Run("empty payload for both subjects", func(t *testing.T) {
		for _, subj := range []string{"payment.succeeded", "payment.failed"} {
			t.Run(subj, func(t *testing.T) {
				handler, _, _, dlq := setupOrderSagaHandlerWithDLQ(t)
				dlq.EXPECT().PublishDLQ(gomock.Any(), subj, gomock.Any()).Return(nil)

				msg := sagaMsg(subj, []byte{}, &jetstream.MsgMetadata{NumDelivered: 1}, nil)
				handler.Handle(msg)
				require.Equal(t, 1, msg.termCount)
			})
		}
	})

	t.Run("non-UUID order_id", func(t *testing.T) {
		handler, _, _, dlq := setupOrderSagaHandlerWithDLQ(t)
		dlq.EXPECT().PublishDLQ(gomock.Any(), "payment.succeeded", gomock.Any()).Return(nil)

		msg := sagaMsg("payment.succeeded", []byte(`{"order_id":"not-a-uuid"}`), &jetstream.MsgMetadata{NumDelivered: 1}, nil)
		handler.Handle(msg)
		require.Equal(t, 1, msg.termCount)
	})

	t.Run("null JSON -> zero UUID -> ErrOrderNotFound -> Term DLQ", func(t *testing.T) {
		handler, orderRepo, _, dlq := setupOrderSagaHandlerWithDLQ(t)
		orderRepo.EXPECT().GetOrderByID(gomock.Any(), uuid.Nil()).Return(domain.Order{}, domain.ErrOrderNotFound)
		dlq.EXPECT().PublishDLQ(gomock.Any(), "payment.succeeded", gomock.Any()).Return(nil)

		msg := sagaMsg("payment.succeeded", []byte(`null`), &jetstream.MsgMetadata{NumDelivered: 1}, nil)
		handler.Handle(msg)
		require.Equal(t, 1, msg.termCount)
	})

	t.Run("extra unknown fields ignored", func(t *testing.T) {
		orderID := uuid.New()
		handler, orderRepo, publisher, dlq := setupOrderSagaHandlerWithDLQ(t)
		orderRepo.EXPECT().GetOrderByID(gomock.Any(), orderID).Return(domain.Order{ID: orderID, Status: domain.StatusPaid}, nil)
		publisher.EXPECT().PublishOrderPaid(gomock.Any(), gomock.Any()).Return(nil)
		dlq.EXPECT().PublishDLQ(gomock.Any(), gomock.Any(), gomock.Any()).Times(0)

		data := []byte(`{"order_id":"` + orderID.String() + `","extra":123,"nested":{"a":1}}`)
		msg := sagaMsg("payment.succeeded", data, &jetstream.MsgMetadata{NumDelivered: 1}, nil)
		handler.Handle(msg)
		require.Equal(t, 1, msg.ackCount)
	})

	t.Run("headers flattened to DLQ", func(t *testing.T) {
		handler, _, _, dlq := setupOrderSagaHandlerWithDLQ(t)
		dlq.EXPECT().PublishDLQ(gomock.Any(), "payment.succeeded", gomock.Any()).DoAndReturn(
			func(_ context.Context, _ string, env domain.DLQMessage) error {
				require.Equal(t, map[string]string{
					"traceparent": "00-abc-def-01",
					"X-Custom":    "value1",
				}, env.Headers)
				return nil
			})

		msg := sagaMsg("payment.succeeded", []byte(`{invalid`), &jetstream.MsgMetadata{NumDelivered: 1}, map[string][]string{
			"traceparent": {"00-abc-def-01"},
			"X-Custom":    {"value1", "value2"},
		})
		handler.Handle(msg)
		require.Equal(t, 1, msg.termCount)
	})

	t.Run("empty headers become nil in DLQ", func(t *testing.T) {
		handler, _, _, dlq := setupOrderSagaHandlerWithDLQ(t)
		dlq.EXPECT().PublishDLQ(gomock.Any(), "payment.succeeded", gomock.Any()).DoAndReturn(
			func(_ context.Context, _ string, env domain.DLQMessage) error {
				require.Nil(t, env.Headers)
				return nil
			})

		msg := sagaMsg("payment.succeeded", []byte(`{invalid`), &jetstream.MsgMetadata{NumDelivered: 1}, nil)
		handler.Handle(msg)
		require.Equal(t, 1, msg.termCount)
	})
}

func TestOrderSagaHandler_Handle_UnknownSubject(t *testing.T) {
	t.Run("should Term and DLQ unknown subject", func(t *testing.T) {
		handler, orderRepo, publisher, dlq := setupOrderSagaHandlerWithDLQ(t)
		orderRepo.EXPECT().GetOrderByID(gomock.Any(), gomock.Any()).Times(0)
		publisher.EXPECT().PublishOrderPaid(gomock.Any(), gomock.Any()).Times(0)
		publisher.EXPECT().PublishOrderFailed(gomock.Any(), gomock.Any()).Times(0)
		dlq.EXPECT().PublishDLQ(gomock.Any(), "order.created", gomock.Any()).DoAndReturn(
			func(_ context.Context, _ string, env domain.DLQMessage) error {
				require.Equal(t, "order.created", env.OriginalSubject)
				require.Contains(t, env.Reason, "unsupported subject")
				return nil
			})

		msg := sagaMsg("order.created", []byte(`{"order_id":"00000000-0000-0000-0000-000000000000"}`), &jetstream.MsgMetadata{NumDelivered: 1}, nil)
		handler.Handle(msg)
		require.Equal(t, 1, msg.termCount)
	})

	t.Run("strict subject equality (v2 suffix goes to DLQ)", func(t *testing.T) {
		handler, _, _, dlq := setupOrderSagaHandlerWithDLQ(t)
		dlq.EXPECT().PublishDLQ(gomock.Any(), "payment.succeeded.v2", gomock.Any()).Return(nil)

		msg := sagaMsg("payment.succeeded.v2", []byte(`{"order_id":"00000000-0000-0000-0000-000000000000"}`), &jetstream.MsgMetadata{NumDelivered: 1}, nil)
		handler.Handle(msg)
		require.Equal(t, 1, msg.termCount)
	})
}

func TestOrderSagaHandler_Handle_DLQFailureHandling(t *testing.T) {
	orderID := uuid.New()

	t.Run("DLQ publish failure does not abort Term", func(t *testing.T) {
		handler, orderRepo, _, dlq := setupOrderSagaHandlerWithDLQ(t)
		orderRepo.EXPECT().GetOrderByID(gomock.Any(), orderID).Return(domain.Order{}, domain.ErrOrderNotFound)
		dlq.EXPECT().PublishDLQ(gomock.Any(), "payment.succeeded", gomock.Any()).Return(errors.New("nats down"))

		msg := paymentSucceededSagaMsg(t, orderID, 1)
		handler.Handle(msg)
		require.Equal(t, 1, msg.termCount)
		require.Equal(t, 0, msg.nakCount)
	})

	t.Run("DLQ publish failure on max deliveries still Term", func(t *testing.T) {
		handler, orderRepo, _, dlq := setupOrderSagaHandlerWithDLQ(t)
		orderRepo.EXPECT().GetOrderByID(gomock.Any(), orderID).Return(domain.Order{ID: orderID, Status: domain.StatusProcessing}, nil)
		orderRepo.EXPECT().TransitionOrderStatus(gomock.Any(), orderID, domain.StatusProcessing, domain.StatusPaid, gomock.Any()).Return(false, errors.New("transient"))
		dlq.EXPECT().PublishDLQ(gomock.Any(), "payment.succeeded", gomock.Any()).Return(errors.New("nats down"))

		msg := paymentSucceededSagaMsg(t, orderID, 5)
		handler.Handle(msg)
		require.Equal(t, 1, msg.termCount)
	})
}

func TestOrderSagaHandler_Handle_Invariants(t *testing.T) {
	orderID := uuid.New()

	t.Run("exactly one terminal action on happy path", func(t *testing.T) {
		handler, orderRepo, publisher, dlq := setupOrderSagaHandlerWithDLQ(t)
		orderRepo.EXPECT().GetOrderByID(gomock.Any(), orderID).Return(domain.Order{ID: orderID, Status: domain.StatusPaid}, nil)
		publisher.EXPECT().PublishOrderPaid(gomock.Any(), gomock.Any()).Return(nil)
		dlq.EXPECT().PublishDLQ(gomock.Any(), gomock.Any(), gomock.Any()).Times(0)

		msg := paymentSucceededSagaMsg(t, orderID, 1)
		handler.Handle(msg)
		require.Equal(t, 1, msg.ackCount+msg.termCount+msg.nakCount)
	})

	t.Run("exactly one terminal action on permanent error", func(t *testing.T) {
		handler, orderRepo, _, dlq := setupOrderSagaHandlerWithDLQ(t)
		orderRepo.EXPECT().GetOrderByID(gomock.Any(), orderID).Return(domain.Order{}, domain.ErrOrderNotFound)
		dlq.EXPECT().PublishDLQ(gomock.Any(), gomock.Any(), gomock.Any()).Return(nil)

		msg := paymentSucceededSagaMsg(t, orderID, 1)
		handler.Handle(msg)
		require.Equal(t, 1, msg.ackCount+msg.termCount+msg.nakCount)
	})

	t.Run("exactly one terminal action on transient below threshold", func(t *testing.T) {
		handler, orderRepo, _, dlq := setupOrderSagaHandlerWithDLQ(t)
		orderRepo.EXPECT().GetOrderByID(gomock.Any(), orderID).Return(domain.Order{ID: orderID, Status: domain.StatusProcessing}, nil)
		orderRepo.EXPECT().TransitionOrderStatus(gomock.Any(), orderID, domain.StatusProcessing, domain.StatusPaid, gomock.Any()).Return(false, errors.New("transient"))
		dlq.EXPECT().PublishDLQ(gomock.Any(), gomock.Any(), gomock.Any()).Times(0)

		msg := paymentSucceededSagaMsg(t, orderID, 1)
		handler.Handle(msg)
		require.Equal(t, 1, msg.ackCount+msg.termCount+msg.nakCount)
	})

	t.Run("exactly one terminal action on transient at threshold", func(t *testing.T) {
		handler, orderRepo, _, dlq := setupOrderSagaHandlerWithDLQ(t)
		orderRepo.EXPECT().GetOrderByID(gomock.Any(), orderID).Return(domain.Order{ID: orderID, Status: domain.StatusProcessing}, nil)
		orderRepo.EXPECT().TransitionOrderStatus(gomock.Any(), orderID, domain.StatusProcessing, domain.StatusPaid, gomock.Any()).Return(false, errors.New("transient"))
		dlq.EXPECT().PublishDLQ(gomock.Any(), gomock.Any(), gomock.Any()).Return(nil)

		msg := paymentSucceededSagaMsg(t, orderID, 5)
		handler.Handle(msg)
		require.Equal(t, 1, msg.ackCount+msg.termCount+msg.nakCount)
	})

	t.Run("exactly one terminal action on malformed JSON", func(t *testing.T) {
		handler, _, _, dlq := setupOrderSagaHandlerWithDLQ(t)
		dlq.EXPECT().PublishDLQ(gomock.Any(), gomock.Any(), gomock.Any()).Return(nil)

		msg := sagaMsg("payment.succeeded", []byte(`{bad`), &jetstream.MsgMetadata{NumDelivered: 1}, nil)
		handler.Handle(msg)
		require.Equal(t, 1, msg.ackCount+msg.termCount+msg.nakCount)
	})

	t.Run("exactly one terminal action on unknown subject", func(t *testing.T) {
		handler, _, _, dlq := setupOrderSagaHandlerWithDLQ(t)
		dlq.EXPECT().PublishDLQ(gomock.Any(), gomock.Any(), gomock.Any()).Return(nil)

		msg := sagaMsg("other", []byte(`{}`), &jetstream.MsgMetadata{NumDelivered: 1}, nil)
		handler.Handle(msg)
		require.Equal(t, 1, msg.ackCount+msg.termCount+msg.nakCount)
	})
}

func TestOrderSagaHandler_Handle_ContextPropagation(t *testing.T) {
	orderID := uuid.New()

	t.Run("baseCtx values propagate to service", func(t *testing.T) {
		ctrl := gomock.NewController(t)
		orderRepo := mocks.NewMockOrderRepository(ctrl)
		publisher := mocks.NewMockEventPublisher(ctrl)
		dlq := mocks.NewMockDLQPublisher(ctrl)
		svc := service.NewOrderSagaService(orderRepo, publisher)

		type ctxKey string
		baseCtx := context.WithValue(context.Background(), ctxKey("trace"), "saga-1")
		handler := paymentworker.NewOrderSagaHandler(svc, dlq, baseCtx)

		orderRepo.EXPECT().GetOrderByID(gomock.Any(), orderID).DoAndReturn(
			func(ctx context.Context, _ uuid.UUID) (domain.Order, error) {
				require.Equal(t, "saga-1", ctx.Value(ctxKey("trace")))
				_, hasDeadline := ctx.Deadline()
				require.True(t, hasDeadline, "20s timeout must be applied")
				return domain.Order{ID: orderID, Status: domain.StatusPaid}, nil
			})
		publisher.EXPECT().PublishOrderPaid(gomock.Any(), gomock.Any()).Return(nil)
		dlq.EXPECT().PublishDLQ(gomock.Any(), gomock.Any(), gomock.Any()).Times(0)

		msg := paymentSucceededSagaMsg(t, orderID, 1)
		handler.Handle(msg)
		require.Equal(t, 1, msg.ackCount)
	})

	t.Run("baseCtx canceled -> Nak(10s) below threshold", func(t *testing.T) {
		ctrl := gomock.NewController(t)
		orderRepo := mocks.NewMockOrderRepository(ctrl)
		publisher := mocks.NewMockEventPublisher(ctrl)
		dlq := mocks.NewMockDLQPublisher(ctrl)
		svc := service.NewOrderSagaService(orderRepo, publisher)

		ctx, cancel := context.WithCancel(context.Background())
		cancel()
		handler := paymentworker.NewOrderSagaHandler(svc, dlq, ctx)

		orderRepo.EXPECT().GetOrderByID(gomock.Any(), orderID).Return(domain.Order{}, context.Canceled)
		dlq.EXPECT().PublishDLQ(gomock.Any(), gomock.Any(), gomock.Any()).Times(0)

		msg := paymentSucceededSagaMsg(t, orderID, 1)
		handler.Handle(msg)
		require.Equal(t, 1, msg.nakCount)
		require.Equal(t, 10*time.Second, msg.nakDelay)
	})
}

func TestOrderSagaHandler_Handle_NilBaseCtxFootgun(t *testing.T) {
	t.Run("nil baseCtx panics in Handle", func(t *testing.T) {
		ctrl := gomock.NewController(t)
		orderRepo := mocks.NewMockOrderRepository(ctrl)
		publisher := mocks.NewMockEventPublisher(ctrl)
		dlq := mocks.NewMockDLQPublisher(ctrl)
		svc := service.NewOrderSagaService(orderRepo, publisher)

		handler := paymentworker.NewOrderSagaHandler(svc, dlq, nil)
		msg := paymentSucceededSagaMsg(t, uuid.New(), 1)

		require.Panics(t, func() { handler.Handle(msg) })
	})
}
