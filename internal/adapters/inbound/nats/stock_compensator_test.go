package nats_test

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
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

var _ jetstream.Msg = (*compensatorStubMsg)(nil)

type compensatorStubMsg struct {
	subject string
	data    []byte
	headers map[string][]string
	meta    *jetstream.MsgMetadata

	ackCount  int
	termCount int
	nakCount  int
	nakDelay  time.Duration
}

func (m *compensatorStubMsg) Subject() string { return m.subject }
func (m *compensatorStubMsg) Data() []byte    { return m.data }
func (m *compensatorStubMsg) Headers() natslib.Header {
	if m.headers == nil {
		return nil
	}
	h := natslib.Header{}
	maps.Copy(h, m.headers)
	return h
}
func (m *compensatorStubMsg) Metadata() (*jetstream.MsgMetadata, error) { return m.meta, nil }
func (m *compensatorStubMsg) Reply() string                             { return "" }
func (m *compensatorStubMsg) Ack() error                                { m.ackCount++; return nil }
func (m *compensatorStubMsg) DoubleAck(context.Context) error           { m.ackCount++; return nil }
func (m *compensatorStubMsg) Nak() error                                { m.nakCount++; return nil }
func (m *compensatorStubMsg) NakWithDelay(d time.Duration) error {
	m.nakCount++
	m.nakDelay = d
	return nil
}
func (m *compensatorStubMsg) InProgress() error           { return nil }
func (m *compensatorStubMsg) Term() error                 { m.termCount++; return nil }
func (m *compensatorStubMsg) TermWithReason(string) error { m.termCount++; return nil }

func orderFailedMsg(t *testing.T, orderID uuid.UUID, reason string, delivered uint64) *compensatorStubMsg {
	t.Helper()
	data, err := json.Marshal(natsAdapter.OrderFailed{OrderID: orderID, Reason: reason})
	require.NoError(t, err)
	return &compensatorStubMsg{
		subject: "order.failed",
		data:    data,
		meta:    &jetstream.MsgMetadata{NumDelivered: delivered},
	}
}

type compensatorDeps struct {
	handler     *paymentworker.StockCompensatorHandler
	orderRepo   *mocks.MockOrderRepository
	productRepo *mocks.MockProductRepository
	releaseRepo *mocks.MockStockReleaseRepository
	dlq         *mocks.MockDLQPublisher
}

func setupStockCompensatorHandlerTest(t *testing.T, baseCtx context.Context) compensatorDeps {
	t.Helper()
	ctrl := gomock.NewController(t)
	orderRepo := mocks.NewMockOrderRepository(ctrl)
	productRepo := mocks.NewMockProductRepository(ctrl)
	releaseRepo := mocks.NewMockStockReleaseRepository(ctrl)
	dlq := mocks.NewMockDLQPublisher(ctrl)

	svc := service.NewStockCompensatorService(orderRepo, productRepo, releaseRepo)
	handler := paymentworker.NewStockCompensatorHandler(svc, dlq, baseCtx)

	return compensatorDeps{
		handler:     handler,
		orderRepo:   orderRepo,
		productRepo: productRepo,
		releaseRepo: releaseRepo,
		dlq:         dlq,
	}
}

func TestStockCompensatorHandler_Handle_HappyPath(t *testing.T) {
	t.Run("should Ack on single-item compensation", func(t *testing.T) {
		deps := setupStockCompensatorHandlerTest(t, context.Background())

		orderID := uuid.New()
		productID := uuid.New()
		deps.orderRepo.EXPECT().GetOrderByID(gomock.Any(), orderID).Return(domain.Order{
			ID:     orderID,
			Status: domain.StatusFailed,
			Items:  []domain.OrderItem{{ProductID: productID, Quantity: 5}},
		}, nil)
		deps.releaseRepo.EXPECT().InsertIfAbsent(gomock.Any(), orderID, productID, gomock.Any()).Return(true, nil)
		deps.productRepo.EXPECT().IncrementStock(gomock.Any(), productID, int64(5)).Return(nil)
		deps.dlq.EXPECT().PublishDLQ(gomock.Any(), gomock.Any(), gomock.Any()).Times(0)

		msg := orderFailedMsg(t, orderID, "payment declined", 1)
		deps.handler.Handle(msg)

		require.Equal(t, 1, msg.ackCount)
		require.Equal(t, 0, msg.termCount)
		require.Equal(t, 0, msg.nakCount)
	})

	t.Run("should Ack on multi-item compensation", func(t *testing.T) {
		deps := setupStockCompensatorHandlerTest(t, context.Background())

		orderID := uuid.New()
		p1, p2, p3 := uuid.New(), uuid.New(), uuid.New()
		deps.orderRepo.EXPECT().GetOrderByID(gomock.Any(), orderID).Return(domain.Order{
			ID:     orderID,
			Status: domain.StatusFailed,
			Items: []domain.OrderItem{
				{ProductID: p1, Quantity: 1},
				{ProductID: p2, Quantity: 2},
				{ProductID: p3, Quantity: 3},
			},
		}, nil)
		deps.releaseRepo.EXPECT().InsertIfAbsent(gomock.Any(), orderID, p1, gomock.Any()).Return(true, nil)
		deps.releaseRepo.EXPECT().InsertIfAbsent(gomock.Any(), orderID, p2, gomock.Any()).Return(true, nil)
		deps.releaseRepo.EXPECT().InsertIfAbsent(gomock.Any(), orderID, p3, gomock.Any()).Return(true, nil)
		deps.productRepo.EXPECT().IncrementStock(gomock.Any(), p1, int64(1)).Return(nil)
		deps.productRepo.EXPECT().IncrementStock(gomock.Any(), p2, int64(2)).Return(nil)
		deps.productRepo.EXPECT().IncrementStock(gomock.Any(), p3, int64(3)).Return(nil)
		deps.dlq.EXPECT().PublishDLQ(gomock.Any(), gomock.Any(), gomock.Any()).Times(0)

		msg := orderFailedMsg(t, orderID, "payment declined", 1)
		deps.handler.Handle(msg)

		require.Equal(t, 1, msg.ackCount)
	})

	t.Run("should Ack on paid order (no-op compensation)", func(t *testing.T) {
		deps := setupStockCompensatorHandlerTest(t, context.Background())

		orderID := uuid.New()
		deps.orderRepo.EXPECT().GetOrderByID(gomock.Any(), orderID).Return(domain.Order{
			ID:     orderID,
			Status: domain.StatusPaid,
			Items:  []domain.OrderItem{{ProductID: uuid.New(), Quantity: 5}},
		}, nil)
		deps.releaseRepo.EXPECT().InsertIfAbsent(gomock.Any(), gomock.Any(), gomock.Any(), gomock.Any()).Times(0)
		deps.productRepo.EXPECT().IncrementStock(gomock.Any(), gomock.Any(), gomock.Any()).Times(0)
		deps.dlq.EXPECT().PublishDLQ(gomock.Any(), gomock.Any(), gomock.Any()).Times(0)

		msg := orderFailedMsg(t, orderID, "reason", 1)
		deps.handler.Handle(msg)

		require.Equal(t, 1, msg.ackCount)
	})

	t.Run("should Ack on idempotent retry (InsertIfAbsent false)", func(t *testing.T) {
		deps := setupStockCompensatorHandlerTest(t, context.Background())

		orderID := uuid.New()
		productID := uuid.New()
		deps.orderRepo.EXPECT().GetOrderByID(gomock.Any(), orderID).Return(domain.Order{
			ID:     orderID,
			Status: domain.StatusFailed,
			Items:  []domain.OrderItem{{ProductID: productID, Quantity: 5}},
		}, nil)
		deps.releaseRepo.EXPECT().InsertIfAbsent(gomock.Any(), orderID, productID, gomock.Any()).Return(false, nil)
		deps.productRepo.EXPECT().IncrementStock(gomock.Any(), gomock.Any(), gomock.Any()).Times(0)
		deps.dlq.EXPECT().PublishDLQ(gomock.Any(), gomock.Any(), gomock.Any()).Times(0)

		msg := orderFailedMsg(t, orderID, "reason", 1)
		deps.handler.Handle(msg)

		require.Equal(t, 1, msg.ackCount)
	})
}

func TestStockCompensatorHandler_Handle_ErrorAndDLQRouting(t *testing.T) {
	orderID := uuid.New()

	t.Run("should Term and publish DLQ on non-retryable domain errors", func(t *testing.T) {
		permanentErrs := []error{
			domain.ErrOrderNotFound,
			fmt.Errorf("compensate: %w", domain.ErrOrderNotFound),
			domain.ErrInvalidQuantity,
			domain.ErrInvalidStatus,
		}

		for _, targetErr := range permanentErrs {
			deps := setupStockCompensatorHandlerTest(t, context.Background())

			deps.orderRepo.EXPECT().GetOrderByID(gomock.Any(), orderID).Return(domain.Order{}, targetErr)
			deps.dlq.EXPECT().PublishDLQ(gomock.Any(), "order.failed", gomock.Any()).DoAndReturn(
				func(_ context.Context, _ string, env domain.DLQMessage) error {
					require.Equal(t, "order.failed", env.OriginalSubject)
					require.Equal(t, "stock-comp-worker", env.Consumer)
					require.Equal(t, uint64(2), env.DeliveryCount)
					require.False(t, env.FailedAt.IsZero())
					return nil
				},
			)

			msg := orderFailedMsg(t, orderID, "reason", 2)
			deps.handler.Handle(msg)

			require.Equal(t, 1, msg.termCount)
			require.Equal(t, 0, msg.ackCount)
			require.Equal(t, 0, msg.nakCount)
		}
	})

	t.Run("Term still happens if DLQ publish fails", func(t *testing.T) {
		deps := setupStockCompensatorHandlerTest(t, context.Background())

		deps.orderRepo.EXPECT().GetOrderByID(gomock.Any(), orderID).Return(domain.Order{}, domain.ErrOrderNotFound)
		deps.dlq.EXPECT().PublishDLQ(gomock.Any(), "order.failed", gomock.Any()).Return(errors.New("dlq unavailable"))

		msg := orderFailedMsg(t, orderID, "reason", 1)
		deps.handler.Handle(msg)

		require.Equal(t, 1, msg.termCount)
		require.Equal(t, 0, msg.nakCount)
	})

	t.Run("should Nak(5s) on ErrOrderAlreadyProcessing below threshold", func(t *testing.T) {
		deps := setupStockCompensatorHandlerTest(t, context.Background())

		deps.orderRepo.EXPECT().GetOrderByID(gomock.Any(), orderID).Return(
			domain.Order{}, fmt.Errorf("compensate: %w", domain.ErrOrderAlreadyProcessing),
		)
		deps.dlq.EXPECT().PublishDLQ(gomock.Any(), gomock.Any(), gomock.Any()).Times(0)

		msg := orderFailedMsg(t, orderID, "reason", 4)
		deps.handler.Handle(msg)

		require.Equal(t, 1, msg.nakCount)
		require.Equal(t, 5*time.Second, msg.nakDelay)
		require.Equal(t, 0, msg.termCount)
	})

	t.Run("should Term and DLQ on ErrOrderAlreadyProcessing at delivery >= 5", func(t *testing.T) {
		deps := setupStockCompensatorHandlerTest(t, context.Background())

		deps.orderRepo.EXPECT().GetOrderByID(gomock.Any(), orderID).Return(
			domain.Order{}, domain.ErrOrderAlreadyProcessing,
		)
		deps.dlq.EXPECT().PublishDLQ(gomock.Any(), "order.failed", gomock.Any()).DoAndReturn(
			func(_ context.Context, _ string, env domain.DLQMessage) error {
				require.Contains(t, env.Reason, "max deliveries exceeded")
				require.Equal(t, uint64(5), env.DeliveryCount)
				return nil
			},
		)

		msg := orderFailedMsg(t, orderID, "reason", 5)
		deps.handler.Handle(msg)

		require.Equal(t, 1, msg.termCount)
		require.Equal(t, 0, msg.nakCount)
	})

	t.Run("should Nak(10s) on transient errors below threshold", func(t *testing.T) {
		deps := setupStockCompensatorHandlerTest(t, context.Background())

		productID := uuid.New()
		deps.orderRepo.EXPECT().GetOrderByID(gomock.Any(), orderID).Return(domain.Order{
			ID:     orderID,
			Status: domain.StatusFailed,
			Items:  []domain.OrderItem{{ProductID: productID, Quantity: 5}},
		}, nil)
		deps.releaseRepo.EXPECT().InsertIfAbsent(gomock.Any(), orderID, productID, gomock.Any()).Return(true, nil)
		deps.productRepo.EXPECT().IncrementStock(gomock.Any(), productID, int64(5)).Return(errors.New("mongo timeout"))
		deps.dlq.EXPECT().PublishDLQ(gomock.Any(), gomock.Any(), gomock.Any()).Times(0)

		msg := orderFailedMsg(t, orderID, "reason", 1)
		deps.handler.Handle(msg)

		require.Equal(t, 1, msg.nakCount)
		require.Equal(t, 10*time.Second, msg.nakDelay)
	})

	t.Run("should Term and DLQ on transient error at delivery >= 5", func(t *testing.T) {
		deps := setupStockCompensatorHandlerTest(t, context.Background())

		deps.orderRepo.EXPECT().GetOrderByID(gomock.Any(), orderID).Return(domain.Order{}, errors.New("db deadlock"))
		deps.dlq.EXPECT().PublishDLQ(gomock.Any(), "order.failed", gomock.Any()).DoAndReturn(
			func(_ context.Context, _ string, env domain.DLQMessage) error {
				require.Contains(t, env.Reason, "max deliveries exceeded")
				require.Contains(t, env.Reason, "db deadlock")
				require.Equal(t, uint64(6), env.DeliveryCount)
				return nil
			},
		)

		msg := orderFailedMsg(t, orderID, "reason", 6)
		deps.handler.Handle(msg)

		require.Equal(t, 1, msg.termCount)
		require.Equal(t, 0, msg.nakCount)
	})
}

func TestStockCompensatorHandler_Handle_JSONAndHeaders(t *testing.T) {
	t.Run("malformed payloads Term and publish DLQ with flattened headers", func(t *testing.T) {
		payloads := [][]byte{
			[]byte(`{invalid`),
			[]byte{},
			[]byte(`[]`),
			[]byte(`"hello"`),
			[]byte(`{"order_id":"not-a-uuid"}`),
			[]byte(`{"order_id":123}`),
		}

		for _, payload := range payloads {
			deps := setupStockCompensatorHandlerTest(t, context.Background())

			deps.dlq.EXPECT().PublishDLQ(gomock.Any(), "order.failed", gomock.Any()).DoAndReturn(
				func(_ context.Context, _ string, env domain.DLQMessage) error {
					require.Contains(t, env.Reason, "invalid payload:")
					require.Equal(t, json.RawMessage(payload), env.Payload)
					require.Equal(t, map[string]string{"X-Trace": "trace-1"}, env.Headers)
					return nil
				},
			)

			msg := &compensatorStubMsg{
				subject: "order.failed",
				data:    payload,
				headers: map[string][]string{"X-Trace": {"trace-1", "trace-2"}},
				meta:    &jetstream.MsgMetadata{NumDelivered: 1},
			}
			deps.handler.Handle(msg)

			require.Equal(t, 1, msg.termCount)
		}
	})

	t.Run("nil metadata treated as delivery 0", func(t *testing.T) {
		deps := setupStockCompensatorHandlerTest(t, context.Background())

		orderID := uuid.New()
		deps.orderRepo.EXPECT().GetOrderByID(gomock.Any(), orderID).Return(domain.Order{}, errors.New("transient"))
		deps.dlq.EXPECT().PublishDLQ(gomock.Any(), gomock.Any(), gomock.Any()).Times(0)

		data, err := json.Marshal(natsAdapter.OrderFailed{OrderID: orderID, Reason: "x"})
		require.NoError(t, err)
		msg := &compensatorStubMsg{subject: "order.failed", data: data, meta: nil}
		deps.handler.Handle(msg)

		require.Equal(t, 1, msg.nakCount)
		require.Equal(t, 10*time.Second, msg.nakDelay)
	})
}

func TestStockCompensatorHandler_Handle_ContextAndReaperRedelivery(t *testing.T) {
	t.Run("propagates baseCtx values and 20s deadline", func(t *testing.T) {
		type ctxKey string
		baseCtx := context.WithValue(context.Background(), ctxKey("trace"), "comp-trace-1")
		deps := setupStockCompensatorHandlerTest(t, baseCtx)

		orderID := uuid.New()
		deps.orderRepo.EXPECT().GetOrderByID(gomock.Any(), orderID).DoAndReturn(
			func(ctx context.Context, _ uuid.UUID) (domain.Order, error) {
				require.Equal(t, "comp-trace-1", ctx.Value(ctxKey("trace")))
				deadline, ok := ctx.Deadline()
				require.True(t, ok)
				remaining := time.Until(deadline)
				require.Greater(t, remaining, 18*time.Second)
				require.LessOrEqual(t, remaining, 20*time.Second)
				return domain.Order{ID: orderID, Status: domain.StatusPaid}, nil
			},
		)
		deps.dlq.EXPECT().PublishDLQ(gomock.Any(), gomock.Any(), gomock.Any()).Times(0)

		msg := orderFailedMsg(t, orderID, "reason", 1)
		deps.handler.Handle(msg)

		require.Equal(t, 1, msg.ackCount)
	})

	t.Run("redelivery after reaper/crash stays idempotent and Acks", func(t *testing.T) {
		deps := setupStockCompensatorHandlerTest(t, context.Background())

		orderID := uuid.New()
		productID := uuid.New()
		order := domain.Order{
			ID:     orderID,
			Status: domain.StatusFailed,
			Items:  []domain.OrderItem{{ProductID: productID, Quantity: 5}},
		}

		deps.orderRepo.EXPECT().GetOrderByID(gomock.Any(), orderID).Return(order, nil).Times(2)
		deps.releaseRepo.EXPECT().InsertIfAbsent(gomock.Any(), orderID, productID, gomock.Any()).Return(true, nil)
		deps.releaseRepo.EXPECT().InsertIfAbsent(gomock.Any(), orderID, productID, gomock.Any()).Return(false, nil)
		deps.productRepo.EXPECT().IncrementStock(gomock.Any(), productID, int64(5)).Return(nil).Times(1)
		deps.dlq.EXPECT().PublishDLQ(gomock.Any(), gomock.Any(), gomock.Any()).Times(0)

		msg1 := orderFailedMsg(t, orderID, "reason", 1)
		msg2 := orderFailedMsg(t, orderID, "reason", 2)
		deps.handler.Handle(msg1)
		deps.handler.Handle(msg2)

		require.Equal(t, 1, msg1.ackCount)
		require.Equal(t, 1, msg2.ackCount)
	})

	t.Run("nil baseCtx panics", func(t *testing.T) {
		deps := setupStockCompensatorHandlerTest(t, nil)
		msg := orderFailedMsg(t, uuid.New(), "reason", 1)

		require.Panics(t, func() { deps.handler.Handle(msg) })
	})
}
