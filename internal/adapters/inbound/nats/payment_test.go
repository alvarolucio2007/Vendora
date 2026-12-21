package nats_test

import (
	"context"
	"encoding/json"
	"errors"
	"testing"
	"time"
	"uuid"

	"github.com/nats-io/nats.go/jetstream"
	"github.com/stretchr/testify/require"
	"go.uber.org/mock/gomock"

	paymentworker "github.com/alvarolucio2007/vendora/internal/adapters/inbound/nats"
	natsAdapter "github.com/alvarolucio2007/vendora/internal/adapters/outbound/nats"
	"github.com/alvarolucio2007/vendora/internal/domain"
	"github.com/alvarolucio2007/vendora/internal/mocks"
	"github.com/alvarolucio2007/vendora/internal/service"
)

type stubMsg struct {
	jetstream.Msg

	subject string
	data    []byte

	ackCount  int
	termCount int
	nakCount  int
	nakDelay  time.Duration
}

func (m *stubMsg) Subject() string                    { return m.subject }
func (m *stubMsg) Data() []byte                       { return m.data }
func (m *stubMsg) Ack() error                         { m.ackCount++; return nil }
func (m *stubMsg) Term() error                        { m.termCount++; return nil }
func (m *stubMsg) NakWithDelay(d time.Duration) error { m.nakCount++; m.nakDelay = d; return nil }

func newOrderCreatedMsg(t *testing.T, orderID uuid.UUID) *stubMsg {
	t.Helper()
	data, err := json.Marshal(natsAdapter.OrderCreated{OrderID: orderID})
	require.NoError(t, err)
	return &stubMsg{subject: "order.created", data: data}
}

func setupPaymentHandlerTest(t *testing.T) (
	*paymentworker.PaymentHandler,
	*mocks.MockOrderRepository,
	*mocks.MockPaymentRepository,
	*mocks.MockPaymentGateway,
	*mocks.MockEventPublisher,
) {
	t.Helper()
	ctrl := gomock.NewController(t)
	orderRepo := mocks.NewMockOrderRepository(ctrl)
	paymentRepo := mocks.NewMockPaymentRepository(ctrl)
	gateway := mocks.NewMockPaymentGateway(ctrl)
	publisher := mocks.NewMockEventPublisher(ctrl)
	svc := service.NewPaymentService(orderRepo, paymentRepo, gateway, publisher)
	handler := paymentworker.NewPaymentHandler(svc, context.Background())
	return handler, orderRepo, paymentRepo, gateway, publisher
}

func TestPaymentHandler_Handle(t *testing.T) {
	orderID := uuid.New()

	t.Run("should Ack on successful processing (paid order)", func(t *testing.T) {
		handler, orderRepo, _, _, _ := setupPaymentHandlerTest(t)

		orderRepo.EXPECT().GetOrderByID(gomock.Any(), orderID).Return(domain.Order{
			ID: orderID, Status: domain.StatusPaid, TotalCents: 1000,
		}, nil)

		msg := newOrderCreatedMsg(t, orderID)
		handler.Handle(msg)

		require.Equal(t, 1, msg.ackCount, "service returned nil, handler must Ack")
		require.Equal(t, 0, msg.termCount)
		require.Equal(t, 0, msg.nakCount)
	})

	t.Run("should Ack on cancelled order (no-op processing)", func(t *testing.T) {
		handler, orderRepo, _, _, _ := setupPaymentHandlerTest(t)

		orderRepo.EXPECT().GetOrderByID(gomock.Any(), orderID).Return(domain.Order{
			ID: orderID, Status: domain.StatusCancelled, TotalCents: 1000,
		}, nil)

		msg := newOrderCreatedMsg(t, orderID)
		handler.Handle(msg)

		require.Equal(t, 1, msg.ackCount)
	})

	t.Run("should Ack on failed order (no-op processing)", func(t *testing.T) {
		handler, orderRepo, _, _, _ := setupPaymentHandlerTest(t)

		orderRepo.EXPECT().GetOrderByID(gomock.Any(), orderID).Return(domain.Order{
			ID: orderID, Status: domain.StatusFailed, TotalCents: 1000,
		}, nil)

		msg := newOrderCreatedMsg(t, orderID)
		handler.Handle(msg)

		require.Equal(t, 1, msg.ackCount)
	})

	t.Run("should Term on ErrOrderNotFound", func(t *testing.T) {
		handler, orderRepo, _, _, _ := setupPaymentHandlerTest(t)

		orderRepo.EXPECT().GetOrderByID(gomock.Any(), orderID).Return(domain.Order{}, domain.ErrOrderNotFound)

		msg := newOrderCreatedMsg(t, orderID)
		handler.Handle(msg)

		require.Equal(t, 0, msg.ackCount)
		require.Equal(t, 1, msg.termCount, "missing order is permanent — must Term")
		require.Equal(t, 0, msg.nakCount)
	})

	t.Run("should NakWithDelay(5s) on ErrOrderAlreadyProcessing", func(t *testing.T) {
		handler, orderRepo, _, _, _ := setupPaymentHandlerTest(t)

		orderRepo.EXPECT().GetOrderByID(gomock.Any(), orderID).Return(domain.Order{
			ID: orderID, Status: domain.StatusPending, TotalCents: 1000,
		}, nil)
		orderRepo.EXPECT().TransitionOrderStatus(
			gomock.Any(), orderID,
			domain.StatusPending, domain.StatusProcessing, gomock.Any(),
		).Return(false, nil)

		msg := newOrderCreatedMsg(t, orderID)
		handler.Handle(msg)

		require.Equal(t, 0, msg.ackCount)
		require.Equal(t, 0, msg.termCount)
		require.Equal(t, 1, msg.nakCount, "concurrent worker race — must retry")
		require.Equal(t, 5*time.Second, msg.nakDelay)
	})

	t.Run("should NakWithDelay(10s) on generic service error", func(t *testing.T) {
		handler, orderRepo, paymentRepo, _, _ := setupPaymentHandlerTest(t)

		orderRepo.EXPECT().GetOrderByID(gomock.Any(), orderID).Return(domain.Order{
			ID: orderID, Status: domain.StatusProcessing, TotalCents: 1000,
		}, nil)
		paymentRepo.EXPECT().UpsertPending(gomock.Any(), gomock.Any()).
			Return(domain.PaymentAttempt{}, errors.New("db timeout"))

		msg := newOrderCreatedMsg(t, orderID)
		handler.Handle(msg)

		require.Equal(t, 0, msg.ackCount)
		require.Equal(t, 0, msg.termCount)
		require.Equal(t, 1, msg.nakCount)
		require.Equal(t, 10*time.Second, msg.nakDelay)
	})

	t.Run("should Term on malformed JSON", func(t *testing.T) {
		handler, _, _, _, _ := setupPaymentHandlerTest(t)

		msg := &stubMsg{subject: "order.created", data: []byte(`{invalid`)}
		handler.Handle(msg)

		require.Equal(t, 0, msg.ackCount)
		require.Equal(t, 1, msg.termCount, "unparseable payload is a poison pill — must Term")
		require.Equal(t, 0, msg.nakCount)
	})

	t.Run("should Term on empty payload", func(t *testing.T) {
		handler, _, _, _, _ := setupPaymentHandlerTest(t)

		msg := &stubMsg{subject: "order.created", data: []byte{}}
		handler.Handle(msg)

		require.Equal(t, 1, msg.termCount)
	})

	t.Run("should Term on non-object JSON (array)", func(t *testing.T) {
		handler, _, _, _, _ := setupPaymentHandlerTest(t)

		msg := &stubMsg{subject: "order.created", data: []byte(`[]`)}
		handler.Handle(msg)

		require.Equal(t, 1, msg.termCount)
	})

	t.Run("should Term on non-object JSON (string)", func(t *testing.T) {
		handler, _, _, _, _ := setupPaymentHandlerTest(t)

		msg := &stubMsg{subject: "order.created", data: []byte(`"hello"`)}
		handler.Handle(msg)

		require.Equal(t, 1, msg.termCount)
	})

	t.Run("should Term on non-UUID order_id", func(t *testing.T) {
		handler, _, _, _, _ := setupPaymentHandlerTest(t)

		msg := &stubMsg{subject: "order.created", data: []byte(`{"order_id":"not-a-uuid"}`)}
		handler.Handle(msg)

		require.Equal(t, 1, msg.termCount)
	})

	t.Run("should Term on numeric order_id", func(t *testing.T) {
		handler, _, _, _, _ := setupPaymentHandlerTest(t)

		msg := &stubMsg{subject: "order.created", data: []byte(`{"order_id":123}`)}
		handler.Handle(msg)

		require.Equal(t, 1, msg.termCount)
	})

	t.Run("null JSON succeeds unmarshal with zero UUID and ends up Term'd via ErrOrderNotFound", func(t *testing.T) {
		handler, orderRepo, _, _, _ := setupPaymentHandlerTest(t)

		orderRepo.EXPECT().GetOrderByID(gomock.Any(), uuid.Nil()).
			Return(domain.Order{}, domain.ErrOrderNotFound)

		msg := &stubMsg{subject: "order.created", data: []byte(`null`)}
		handler.Handle(msg)

		require.Equal(t, 1, msg.termCount)
	})

	t.Run("empty object JSON produces zero UUID and ends up Term'd", func(t *testing.T) {
		handler, orderRepo, _, _, _ := setupPaymentHandlerTest(t)

		orderRepo.EXPECT().GetOrderByID(gomock.Any(), uuid.Nil()).
			Return(domain.Order{}, domain.ErrOrderNotFound)

		msg := &stubMsg{subject: "order.created", data: []byte(`{}`)}
		handler.Handle(msg)

		require.Equal(t, 1, msg.termCount)
	})

	t.Run("explicit zero UUID in payload goes to service and Term's on not found", func(t *testing.T) {
		handler, orderRepo, _, _, _ := setupPaymentHandlerTest(t)

		orderRepo.EXPECT().GetOrderByID(gomock.Any(), uuid.Nil()).
			Return(domain.Order{}, domain.ErrOrderNotFound)

		msg := &stubMsg{
			subject: "order.created",
			data:    []byte(`{"order_id":"00000000-0000-0000-0000-000000000000"}`),
		}
		handler.Handle(msg)

		require.Equal(t, 1, msg.termCount)
	})

	t.Run("should ignore extra unknown JSON fields", func(t *testing.T) {
		handler, orderRepo, _, _, _ := setupPaymentHandlerTest(t)

		orderRepo.EXPECT().GetOrderByID(gomock.Any(), orderID).Return(domain.Order{
			ID: orderID, Status: domain.StatusPaid,
		}, nil)

		msg := &stubMsg{
			subject: "order.created",
			data:    []byte(`{"order_id":"` + orderID.String() + `","extra":"ignored","nested":{"a":1}}`),
		}
		handler.Handle(msg)

		require.Equal(t, 1, msg.ackCount)
	})

	t.Run("should use baseCtx as parent for the processing context", func(t *testing.T) {
		ctrl := gomock.NewController(t)
		orderRepo := mocks.NewMockOrderRepository(ctrl)
		paymentRepo := mocks.NewMockPaymentRepository(ctrl)
		gateway := mocks.NewMockPaymentGateway(ctrl)
		publisher := mocks.NewMockEventPublisher(ctrl)
		svc := service.NewPaymentService(orderRepo, paymentRepo, gateway, publisher)

		type ctxKey string
		baseCtx := context.WithValue(context.Background(), ctxKey("trace"), "handler-trace-1")
		handler := paymentworker.NewPaymentHandler(svc, baseCtx)

		orderRepo.EXPECT().GetOrderByID(gomock.Any(), orderID).DoAndReturn(
			func(ctx context.Context, _ uuid.UUID) (domain.Order, error) {
				require.Equal(t, "handler-trace-1", ctx.Value(ctxKey("trace")),
					"baseCtx values must propagate into service context")
				_, hasDeadline := ctx.Deadline()
				require.True(t, hasDeadline, "context must carry the 20s timeout deadline")
				return domain.Order{ID: orderID, Status: domain.StatusPaid}, nil
			},
		)

		msg := newOrderCreatedMsg(t, orderID)
		handler.Handle(msg)

		require.Equal(t, 1, msg.ackCount)
	})

	t.Run("should NAK when baseCtx is already canceled", func(t *testing.T) {
		ctrl := gomock.NewController(t)
		orderRepo := mocks.NewMockOrderRepository(ctrl)
		paymentRepo := mocks.NewMockPaymentRepository(ctrl)
		gateway := mocks.NewMockPaymentGateway(ctrl)
		publisher := mocks.NewMockEventPublisher(ctrl)
		svc := service.NewPaymentService(orderRepo, paymentRepo, gateway, publisher)

		ctx, cancel := context.WithCancel(context.Background())
		cancel()
		handler := paymentworker.NewPaymentHandler(svc, ctx)

		orderRepo.EXPECT().GetOrderByID(gomock.Any(), orderID).Return(domain.Order{}, context.Canceled)

		msg := newOrderCreatedMsg(t, orderID)
		handler.Handle(msg)

		require.Equal(t, 1, msg.nakCount, "transient ctx cancellation must NAK for retry")
		require.Equal(t, 10*time.Second, msg.nakDelay)
	})

	t.Run("BUG: unknown order status should Term but currently NAKs forever", func(t *testing.T) {
		handler, orderRepo, _, _, _ := setupPaymentHandlerTest(t)

		orderRepo.EXPECT().GetOrderByID(gomock.Any(), orderID).Return(domain.Order{
			ID: orderID, Status: domain.OrderStatus(99), TotalCents: 1000,
		}, nil)

		msg := newOrderCreatedMsg(t, orderID)
		handler.Handle(msg)

		require.Equal(t, 1, msg.termCount,
			"poison pill (order with unknown status) should be Term'd, not NAK'd infinitely")
	})

	t.Run("should never call Ack+Nak or Ack+Term simultaneously", func(t *testing.T) {
		handler, orderRepo, _, _, _ := setupPaymentHandlerTest(t)

		orderRepo.EXPECT().GetOrderByID(gomock.Any(), orderID).Return(domain.Order{}, domain.ErrOrderNotFound)

		msg := newOrderCreatedMsg(t, orderID)
		handler.Handle(msg)

		total := msg.ackCount + msg.termCount + msg.nakCount
		require.Equal(t, 1, total, "handler must call exactly one terminal action per message")
	})

	t.Run("nil baseCtx panics in context.WithTimeout (footgun)", func(t *testing.T) {
		ctrl := gomock.NewController(t)
		orderRepo := mocks.NewMockOrderRepository(ctrl)
		paymentRepo := mocks.NewMockPaymentRepository(ctrl)
		gateway := mocks.NewMockPaymentGateway(ctrl)
		publisher := mocks.NewMockEventPublisher(ctrl)
		svc := service.NewPaymentService(orderRepo, paymentRepo, gateway, publisher)

		handler := paymentworker.NewPaymentHandler(svc, nil)

		msg := newOrderCreatedMsg(t, orderID)

		require.Panics(t, func() { handler.Handle(msg) },
			"nil baseCtx panics in context.WithTimeout — constructor should validate or fallback to context.Background()")
	})
}
