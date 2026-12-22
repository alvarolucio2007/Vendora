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

type sagaStubMsg struct {
	jetstream.Msg

	subject string
	data    []byte

	ackCount  int
	termCount int
	nakCount  int
	nakDelay  time.Duration
}

func (m *sagaStubMsg) Subject() string                    { return m.subject }
func (m *sagaStubMsg) Data() []byte                       { return m.data }
func (m *sagaStubMsg) Ack() error                         { m.ackCount++; return nil }
func (m *sagaStubMsg) Term() error                        { m.termCount++; return nil }
func (m *sagaStubMsg) NakWithDelay(d time.Duration) error { m.nakCount++; m.nakDelay = d; return nil }

func paymentSucceededMsg(t *testing.T, orderID uuid.UUID) *sagaStubMsg {
	t.Helper()
	data, err := json.Marshal(natsAdapter.PaymentSucceeded{OrderID: orderID, ChargeID: "ch_x"})
	require.NoError(t, err)
	return &sagaStubMsg{subject: "payment.succeeded", data: data}
}

func paymentFailedMsg(t *testing.T, orderID uuid.UUID, reason string) *sagaStubMsg {
	t.Helper()
	data, err := json.Marshal(natsAdapter.PaymentFailed{OrderID: orderID, Reason: reason})
	require.NoError(t, err)
	return &sagaStubMsg{subject: "payment.failed", data: data}
}

func setupOrderSagaHandlerTest(t *testing.T) (
	*paymentworker.OrderSagaHandler,
	*mocks.MockOrderRepository,
	*mocks.MockEventPublisher,
) {
	t.Helper()
	ctrl := gomock.NewController(t)
	orderRepo := mocks.NewMockOrderRepository(ctrl)
	publisher := mocks.NewMockEventPublisher(ctrl)
	svc := service.NewOrderSagaService(orderRepo, publisher)
	handler := paymentworker.NewOrderSagaHandler(svc, context.Background())
	return handler, orderRepo, publisher
}

func TestOrderSagaHandler_Handle_PaymentSucceeded(t *testing.T) {
	orderID := uuid.New()

	t.Run("should Ack on happy path (processing -> paid -> publish)", func(t *testing.T) {
		handler, orderRepo, publisher := setupOrderSagaHandlerTest(t)

		orderRepo.EXPECT().GetOrderByID(gomock.Any(), orderID).Return(domain.Order{
			ID: orderID, Status: domain.StatusProcessing,
		}, nil)
		orderRepo.EXPECT().TransitionOrderStatus(
			gomock.Any(), orderID, domain.StatusProcessing, domain.StatusPaid, gomock.Any(),
		).Return(true, nil)
		publisher.EXPECT().PublishOrderPaid(gomock.Any(), gomock.Any()).Return(nil)

		msg := paymentSucceededMsg(t, orderID)
		handler.Handle(msg)

		require.Equal(t, 1, msg.ackCount)
		require.Equal(t, 0, msg.termCount)
		require.Equal(t, 0, msg.nakCount)
	})

	t.Run("should Ack when order is already Paid (idempotent republish)", func(t *testing.T) {
		handler, orderRepo, publisher := setupOrderSagaHandlerTest(t)

		orderRepo.EXPECT().GetOrderByID(gomock.Any(), orderID).Return(domain.Order{
			ID: orderID, Status: domain.StatusPaid,
		}, nil)
		publisher.EXPECT().PublishOrderPaid(gomock.Any(), gomock.Any()).Return(nil)

		msg := paymentSucceededMsg(t, orderID)
		handler.Handle(msg)

		require.Equal(t, 1, msg.ackCount)
	})

	t.Run("should Ack on silent no-op (order Failed, opposite terminal)", func(t *testing.T) {
		handler, orderRepo, publisher := setupOrderSagaHandlerTest(t)

		orderRepo.EXPECT().GetOrderByID(gomock.Any(), orderID).Return(domain.Order{
			ID: orderID, Status: domain.StatusFailed,
		}, nil)
		publisher.EXPECT().PublishOrderPaid(gomock.Any(), gomock.Any()).Times(0)
		publisher.EXPECT().PublishOrderFailed(gomock.Any(), gomock.Any()).Times(0)

		msg := paymentSucceededMsg(t, orderID)
		handler.Handle(msg)

		require.Equal(t, 1, msg.ackCount)
		t.Log("BUG: payment succeeded but order is Failed - silently Acked. Customer charged, order stuck Failed, no compensation, no DLQ, no log.")
	})

	t.Run("should Term on ErrOrderNotFound", func(t *testing.T) {
		handler, orderRepo, _ := setupOrderSagaHandlerTest(t)

		orderRepo.EXPECT().GetOrderByID(gomock.Any(), orderID).Return(domain.Order{}, domain.ErrOrderNotFound)

		msg := paymentSucceededMsg(t, orderID)
		handler.Handle(msg)

		require.Equal(t, 0, msg.ackCount)
		require.Equal(t, 1, msg.termCount)
		require.Equal(t, 0, msg.nakCount)
	})

	t.Run("BUG: Pending order receiving payment.succeeded is silently Termed", func(t *testing.T) {
		handler, orderRepo, publisher := setupOrderSagaHandlerTest(t)

		orderRepo.EXPECT().GetOrderByID(gomock.Any(), orderID).Return(domain.Order{
			ID: orderID, Status: domain.StatusPending,
		}, nil)
		publisher.EXPECT().PublishOrderPaid(gomock.Any(), gomock.Any()).Times(0)

		msg := paymentSucceededMsg(t, orderID)
		handler.Handle(msg)

		require.Equal(t, 1, msg.termCount, "Pending triggers ErrInvalidTransition -> Term")
		t.Log("BUG: Pending order + payment.succeeded = Term without log. If Pending is transient (race), message lost forever. No DLQ, no visibility.")
	})

	t.Run("should Nak(5s) on ErrOrderAlreadyProcessing", func(t *testing.T) {
		handler, orderRepo, _ := setupOrderSagaHandlerTest(t)

		orderRepo.EXPECT().GetOrderByID(gomock.Any(), orderID).Return(domain.Order{
			ID: orderID, Status: domain.StatusProcessing,
		}, nil)
		orderRepo.EXPECT().TransitionOrderStatus(
			gomock.Any(), orderID, domain.StatusProcessing, domain.StatusPaid, gomock.Any(),
		).Return(false, nil)
		orderRepo.EXPECT().GetOrderByID(gomock.Any(), orderID).Return(domain.Order{
			ID: orderID, Status: domain.StatusProcessing,
		}, nil)

		msg := paymentSucceededMsg(t, orderID)
		handler.Handle(msg)

		require.Equal(t, 0, msg.ackCount)
		require.Equal(t, 0, msg.termCount)
		require.Equal(t, 1, msg.nakCount)
		require.Equal(t, 5*time.Second, msg.nakDelay)
	})

	t.Run("should Nak(10s) on generic error", func(t *testing.T) {
		handler, orderRepo, _ := setupOrderSagaHandlerTest(t)

		orderRepo.EXPECT().GetOrderByID(gomock.Any(), orderID).Return(domain.Order{
			ID: orderID, Status: domain.StatusProcessing,
		}, nil)
		orderRepo.EXPECT().TransitionOrderStatus(
			gomock.Any(), orderID, domain.StatusProcessing, domain.StatusPaid, gomock.Any(),
		).Return(false, errors.New("db deadlock"))

		msg := paymentSucceededMsg(t, orderID)
		handler.Handle(msg)

		require.Equal(t, 1, msg.nakCount)
		require.Equal(t, 10*time.Second, msg.nakDelay)
	})

	t.Run("should Term on unknown status (but sentinel is wrong)", func(t *testing.T) {
		handler, orderRepo, _ := setupOrderSagaHandlerTest(t)

		orderRepo.EXPECT().GetOrderByID(gomock.Any(), orderID).Return(domain.Order{
			ID: orderID, Status: domain.OrderStatus(99),
		}, nil)

		msg := paymentSucceededMsg(t, orderID)
		handler.Handle(msg)

		require.Equal(t, 0, msg.ackCount)
		require.Equal(t, 1, msg.termCount, "unknown status hits ErrInvalidTransition which handler Terms - functionally correct, no poison pill loop")
		require.Equal(t, 0, msg.nakCount)
		t.Log("DESIGN: service returns ErrInvalidTransition for unknown status - misleading sentinel. Should return ErrUnexpectedOrderStatus (like PaymentService should too). Debugging is harder because ErrInvalidTransition suggests known-status race, not corrupt data.")
	})
}

func TestOrderSagaHandler_Handle_PaymentFailed(t *testing.T) {
	orderID := uuid.New()
	reason := "card declined"

	t.Run("should Ack on happy path (processing -> failed -> publish with reason)", func(t *testing.T) {
		handler, orderRepo, publisher := setupOrderSagaHandlerTest(t)

		orderRepo.EXPECT().GetOrderByID(gomock.Any(), orderID).Return(domain.Order{
			ID: orderID, Status: domain.StatusProcessing,
		}, nil)
		orderRepo.EXPECT().TransitionOrderStatus(
			gomock.Any(), orderID, domain.StatusProcessing, domain.StatusFailed, gomock.Any(),
		).Return(true, nil)
		publisher.EXPECT().PublishOrderFailed(gomock.Any(), gomock.Any()).DoAndReturn(
			func(_ context.Context, evt domain.OrderFailed) error {
				require.Equal(t, orderID, evt.OrderID)
				require.Equal(t, reason, evt.Reason)
				return nil
			},
		)

		msg := paymentFailedMsg(t, orderID, reason)
		handler.Handle(msg)

		require.Equal(t, 1, msg.ackCount)
	})

	t.Run("should Ack when order is already Failed (idempotent republish)", func(t *testing.T) {
		handler, orderRepo, publisher := setupOrderSagaHandlerTest(t)

		orderRepo.EXPECT().GetOrderByID(gomock.Any(), orderID).Return(domain.Order{
			ID: orderID, Status: domain.StatusFailed,
		}, nil)
		publisher.EXPECT().PublishOrderFailed(gomock.Any(), gomock.Any()).Return(nil)

		msg := paymentFailedMsg(t, orderID, reason)
		handler.Handle(msg)

		require.Equal(t, 1, msg.ackCount)
	})

	t.Run("should Ack on silent no-op (order Paid, opposite terminal)", func(t *testing.T) {
		handler, orderRepo, publisher := setupOrderSagaHandlerTest(t)

		orderRepo.EXPECT().GetOrderByID(gomock.Any(), orderID).Return(domain.Order{
			ID: orderID, Status: domain.StatusPaid,
		}, nil)
		publisher.EXPECT().PublishOrderFailed(gomock.Any(), gomock.Any()).Times(0)
		publisher.EXPECT().PublishOrderPaid(gomock.Any(), gomock.Any()).Times(0)

		msg := paymentFailedMsg(t, orderID, reason)
		handler.Handle(msg)

		require.Equal(t, 1, msg.ackCount)
		t.Log("BUG: payment failed but order is Paid - silently Acked. Customer was charged (Paid), payment gateways says failed (e.g. webhook retry ordering). Money leak: no refund, no DLQ, no log.")
	})

	t.Run("should Term on ErrOrderNotFound", func(t *testing.T) {
		handler, orderRepo, _ := setupOrderSagaHandlerTest(t)

		orderRepo.EXPECT().GetOrderByID(gomock.Any(), orderID).Return(domain.Order{}, domain.ErrOrderNotFound)

		msg := paymentFailedMsg(t, orderID, reason)
		handler.Handle(msg)

		require.Equal(t, 1, msg.termCount)
	})

	t.Run("should Nak(5s) on ErrOrderAlreadyProcessing", func(t *testing.T) {
		handler, orderRepo, _ := setupOrderSagaHandlerTest(t)

		orderRepo.EXPECT().GetOrderByID(gomock.Any(), orderID).Return(domain.Order{
			ID: orderID, Status: domain.StatusProcessing,
		}, nil)
		orderRepo.EXPECT().TransitionOrderStatus(
			gomock.Any(), orderID, domain.StatusProcessing, domain.StatusFailed, gomock.Any(),
		).Return(false, nil)
		orderRepo.EXPECT().GetOrderByID(gomock.Any(), orderID).Return(domain.Order{
			ID: orderID, Status: domain.StatusProcessing,
		}, nil)

		msg := paymentFailedMsg(t, orderID, reason)
		handler.Handle(msg)

		require.Equal(t, 1, msg.nakCount)
		require.Equal(t, 5*time.Second, msg.nakDelay)
	})

	t.Run("should pass empty reason through", func(t *testing.T) {
		handler, orderRepo, publisher := setupOrderSagaHandlerTest(t)

		orderRepo.EXPECT().GetOrderByID(gomock.Any(), orderID).Return(domain.Order{
			ID: orderID, Status: domain.StatusProcessing,
		}, nil)
		orderRepo.EXPECT().TransitionOrderStatus(
			gomock.Any(), orderID, domain.StatusProcessing, domain.StatusFailed, gomock.Any(),
		).Return(true, nil)
		publisher.EXPECT().PublishOrderFailed(gomock.Any(), gomock.Any()).DoAndReturn(
			func(_ context.Context, evt domain.OrderFailed) error {
				require.Equal(t, "", evt.Reason)
				return nil
			},
		)

		msg := paymentFailedMsg(t, orderID, "")
		handler.Handle(msg)

		require.Equal(t, 1, msg.ackCount)
	})

	t.Run("should Nak(10s) on generic error", func(t *testing.T) {
		handler, orderRepo, _ := setupOrderSagaHandlerTest(t)

		orderRepo.EXPECT().GetOrderByID(gomock.Any(), orderID).Return(domain.Order{
			ID: orderID, Status: domain.StatusProcessing,
		}, nil)
		orderRepo.EXPECT().TransitionOrderStatus(
			gomock.Any(), orderID, domain.StatusProcessing, domain.StatusFailed, gomock.Any(),
		).Return(false, errors.New("network error"))

		msg := paymentFailedMsg(t, orderID, reason)
		handler.Handle(msg)

		require.Equal(t, 1, msg.nakCount)
		require.Equal(t, 10*time.Second, msg.nakDelay)
	})
	t.Run("should Term on unknown status (PoisonPill is not a problem here)", func(t *testing.T) {
		handler, orderRepo, _ := setupOrderSagaHandlerTest(t)

		orderRepo.EXPECT().GetOrderByID(gomock.Any(), orderID).Return(domain.Order{
			ID: orderID, Status: domain.OrderStatus(99),
		}, nil)

		msg := paymentFailedMsg(t, orderID, reason)
		handler.Handle(msg)

		require.Equal(t, 1, msg.termCount)
		require.Equal(t, 0, msg.nakCount)
	})
}

func TestOrderSagaHandler_Handle_JSONEdgeCases(t *testing.T) {
	t.Run("Term on malformed JSON for payment.succeeded", func(t *testing.T) {
		handler, _, _ := setupOrderSagaHandlerTest(t)

		msg := &sagaStubMsg{subject: "payment.succeeded", data: []byte(`{invalid`)}
		handler.Handle(msg)

		require.Equal(t, 1, msg.termCount)
	})

	t.Run("Term on malformed JSON for payment.failed", func(t *testing.T) {
		handler, _, _ := setupOrderSagaHandlerTest(t)

		msg := &sagaStubMsg{subject: "payment.failed", data: []byte(`not json`)}
		handler.Handle(msg)

		require.Equal(t, 1, msg.termCount)
	})

	t.Run("Term on empty payload for both subjects", func(t *testing.T) {
		for _, subj := range []string{"payment.succeeded", "payment.failed"} {
			t.Run(subj, func(t *testing.T) {
				handler, _, _ := setupOrderSagaHandlerTest(t)

				msg := &sagaStubMsg{subject: subj, data: []byte{}}
				handler.Handle(msg)

				require.Equal(t, 1, msg.termCount)
			})
		}
	})

	t.Run("Term on non-UUID order_id", func(t *testing.T) {
		handler, _, _ := setupOrderSagaHandlerTest(t)

		msg := &sagaStubMsg{subject: "payment.succeeded", data: []byte(`{"order_id":"not-a-uuid"}`)}
		handler.Handle(msg)

		require.Equal(t, 1, msg.termCount)
	})

	t.Run("Term on numeric order_id", func(t *testing.T) {
		handler, _, _ := setupOrderSagaHandlerTest(t)

		msg := &sagaStubMsg{subject: "payment.succeeded", data: []byte(`{"order_id":123}`)}
		handler.Handle(msg)

		require.Equal(t, 1, msg.termCount)
	})

	t.Run("array JSON is rejected", func(t *testing.T) {
		handler, _, _ := setupOrderSagaHandlerTest(t)

		msg := &sagaStubMsg{subject: "payment.succeeded", data: []byte(`[]`)}
		handler.Handle(msg)

		require.Equal(t, 1, msg.termCount)
	})

	t.Run("string JSON is rejected", func(t *testing.T) {
		handler, _, _ := setupOrderSagaHandlerTest(t)

		msg := &sagaStubMsg{subject: "payment.succeeded", data: []byte(`"hello"`)}
		handler.Handle(msg)

		require.Equal(t, 1, msg.termCount)
	})

	t.Run("null JSON unmarshals to zero UUID and hits ErrOrderNotFound", func(t *testing.T) {
		handler, orderRepo, _ := setupOrderSagaHandlerTest(t)

		orderRepo.EXPECT().GetOrderByID(gomock.Any(), uuid.Nil()).
			Return(domain.Order{}, domain.ErrOrderNotFound)

		msg := &sagaStubMsg{subject: "payment.succeeded", data: []byte(`null`)}
		handler.Handle(msg)

		require.Equal(t, 1, msg.termCount)
	})

	t.Run("empty object unmarshals to zero UUID and hits ErrOrderNotFound", func(t *testing.T) {
		handler, orderRepo, _ := setupOrderSagaHandlerTest(t)

		orderRepo.EXPECT().GetOrderByID(gomock.Any(), uuid.Nil()).
			Return(domain.Order{}, domain.ErrOrderNotFound)

		msg := &sagaStubMsg{subject: "payment.failed", data: []byte(`{}`)}
		handler.Handle(msg)

		require.Equal(t, 1, msg.termCount)
	})

	t.Run("extra unknown fields are ignored", func(t *testing.T) {
		orderID := uuid.New()
		handler, orderRepo, publisher := setupOrderSagaHandlerTest(t)

		orderRepo.EXPECT().GetOrderByID(gomock.Any(), orderID).Return(domain.Order{
			ID: orderID, Status: domain.StatusPaid,
		}, nil)
		publisher.EXPECT().PublishOrderPaid(gomock.Any(), gomock.Any()).Return(nil)

		msg := &sagaStubMsg{
			subject: "payment.succeeded",
			data:    []byte(`{"order_id":"` + orderID.String() + `","charge_id":"ch_x","extra":123,"nested":{"a":1}}`),
		}
		handler.Handle(msg)

		require.Equal(t, 1, msg.ackCount)
	})

	t.Run("payment.failed without reason field", func(t *testing.T) {
		orderID := uuid.New()
		handler, orderRepo, publisher := setupOrderSagaHandlerTest(t)

		orderRepo.EXPECT().GetOrderByID(gomock.Any(), orderID).Return(domain.Order{
			ID: orderID, Status: domain.StatusProcessing,
		}, nil)
		orderRepo.EXPECT().TransitionOrderStatus(
			gomock.Any(), orderID, domain.StatusProcessing, domain.StatusFailed, gomock.Any(),
		).Return(true, nil)
		publisher.EXPECT().PublishOrderFailed(gomock.Any(), gomock.Any()).DoAndReturn(
			func(_ context.Context, evt domain.OrderFailed) error {
				require.Equal(t, "", evt.Reason, "missing reason field becomes empty string")
				return nil
			},
		)

		msg := &sagaStubMsg{
			subject: "payment.failed",
			data:    []byte(`{"order_id":"` + orderID.String() + `"}`),
		}
		handler.Handle(msg)

		require.Equal(t, 1, msg.ackCount)
	})
}

func TestOrderSagaHandler_Handle_UnknownSubject(t *testing.T) {
	t.Run("should Term unknown subject silently", func(t *testing.T) {
		handler, orderRepo, publisher := setupOrderSagaHandlerTest(t)

		orderRepo.EXPECT().GetOrderByID(gomock.Any(), gomock.Any()).Times(0)
		publisher.EXPECT().PublishOrderPaid(gomock.Any(), gomock.Any()).Times(0)
		publisher.EXPECT().PublishOrderFailed(gomock.Any(), gomock.Any()).Times(0)

		msg := &sagaStubMsg{
			subject: "order.created",
			data:    []byte(`{"order_id":"00000000-0000-0000-0000-000000000000"}`),
		}
		handler.Handle(msg)

		require.Equal(t, 1, msg.termCount, "unknown subject must be Term'd, not retried")
		require.Equal(t, 0, msg.ackCount)
		require.Equal(t, 0, msg.nakCount)
		t.Log("BUG: unknown subject Term'd silently with NO log. If a new event type is added to the stream (e.g. payment.refunded) and no consumer handles it, message is lost with zero trace. No DLQ routing pattern.")
	})

	t.Run("should not match subject with prefix (strict equality)", func(t *testing.T) {
		handler, _, _ := setupOrderSagaHandlerTest(t)

		msg := &sagaStubMsg{
			subject: "payment.succeeded.v2",
			data:    []byte(`{"order_id":"00000000-0000-0000-0000-000000000000"}`),
		}
		handler.Handle(msg)

		require.Equal(t, 1, msg.termCount, "subject match is strict equality - payment.succeeded.v2 falls to default -> Term")
	})
}

func TestOrderSagaHandler_Handle_Invariants(t *testing.T) {
	orderID := uuid.New()

	t.Run("exactly one terminal action per message (happy path)", func(t *testing.T) {
		handler, orderRepo, publisher := setupOrderSagaHandlerTest(t)

		orderRepo.EXPECT().GetOrderByID(gomock.Any(), orderID).Return(domain.Order{
			ID: orderID, Status: domain.StatusPaid,
		}, nil)
		publisher.EXPECT().PublishOrderPaid(gomock.Any(), gomock.Any()).Return(nil)

		msg := paymentSucceededMsg(t, orderID)
		handler.Handle(msg)

		require.Equal(t, 1, msg.ackCount+msg.termCount+msg.nakCount,
			"handler must call exactly one of Ack/Term/NakWithDelay per message")
	})

	t.Run("exactly one terminal action on error path", func(t *testing.T) {
		handler, orderRepo, _ := setupOrderSagaHandlerTest(t)

		orderRepo.EXPECT().GetOrderByID(gomock.Any(), orderID).Return(domain.Order{}, domain.ErrOrderNotFound)

		msg := paymentSucceededMsg(t, orderID)
		handler.Handle(msg)

		require.Equal(t, 1, msg.ackCount+msg.termCount+msg.nakCount)
	})

	t.Run("exactly one terminal action on malformed JSON", func(t *testing.T) {
		handler, _, _ := setupOrderSagaHandlerTest(t)

		msg := &sagaStubMsg{subject: "payment.succeeded", data: []byte(`{bad`)}
		handler.Handle(msg)

		require.Equal(t, 1, msg.ackCount+msg.termCount+msg.nakCount)
	})

	t.Run("exactly one terminal action on unknown subject", func(t *testing.T) {
		handler, _, _ := setupOrderSagaHandlerTest(t)

		msg := &sagaStubMsg{subject: "other", data: []byte(`{}`)}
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
		svc := service.NewOrderSagaService(orderRepo, publisher)

		type ctxKey string
		baseCtx := context.WithValue(context.Background(), ctxKey("trace"), "saga-1")
		handler := paymentworker.NewOrderSagaHandler(svc, baseCtx)

		orderRepo.EXPECT().GetOrderByID(gomock.Any(), orderID).DoAndReturn(
			func(ctx context.Context, _ uuid.UUID) (domain.Order, error) {
				require.Equal(t, "saga-1", ctx.Value(ctxKey("trace")))
				_, hasDeadline := ctx.Deadline()
				require.True(t, hasDeadline, "20s timeout must be applied")
				return domain.Order{ID: orderID, Status: domain.StatusPaid}, nil
			},
		)
		publisher.EXPECT().PublishOrderPaid(gomock.Any(), gomock.Any()).Return(nil)

		msg := paymentSucceededMsg(t, orderID)
		handler.Handle(msg)

		require.Equal(t, 1, msg.ackCount)
	})

	t.Run("baseCtx canceled -> Nak(10s)", func(t *testing.T) {
		ctrl := gomock.NewController(t)
		orderRepo := mocks.NewMockOrderRepository(ctrl)
		publisher := mocks.NewMockEventPublisher(ctrl)
		svc := service.NewOrderSagaService(orderRepo, publisher)

		ctx, cancel := context.WithCancel(context.Background())
		cancel()
		handler := paymentworker.NewOrderSagaHandler(svc, ctx)

		orderRepo.EXPECT().GetOrderByID(gomock.Any(), orderID).Return(domain.Order{}, context.Canceled)

		msg := paymentSucceededMsg(t, orderID)
		handler.Handle(msg)

		require.Equal(t, 1, msg.nakCount)
		require.Equal(t, 10*time.Second, msg.nakDelay)
	})
}

func TestOrderSagaHandler_Handle_NilBaseCtxFootgun(t *testing.T) {
	t.Run("BUG: nil baseCtx panics in Handle", func(t *testing.T) {
		ctrl := gomock.NewController(t)
		orderRepo := mocks.NewMockOrderRepository(ctrl)
		publisher := mocks.NewMockEventPublisher(ctrl)
		svc := service.NewOrderSagaService(orderRepo, publisher)

		handler := paymentworker.NewOrderSagaHandler(svc, nil)

		msg := paymentSucceededMsg(t, uuid.New())

		require.Panics(t, func() { handler.Handle(msg) },
			"nil baseCtx -> context.WithTimeout(nil, ...) panics with 'cannot create context from nil parent'")
	})
}
