package nats_test

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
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

type compensatorStubMsg struct {
	jetstream.Msg

	subject string
	data    []byte

	ackCount  int
	termCount int
	nakCount  int
	nakDelay  time.Duration
}

func (m *compensatorStubMsg) Subject() string { return m.subject }
func (m *compensatorStubMsg) Data() []byte    { return m.data }
func (m *compensatorStubMsg) Ack() error      { m.ackCount++; return nil }
func (m *compensatorStubMsg) Term() error     { m.termCount++; return nil }
func (m *compensatorStubMsg) NakWithDelay(d time.Duration) error {
	m.nakCount++
	m.nakDelay = d
	return nil
}

func orderFailedMsg(t *testing.T, orderID uuid.UUID, reason string) *compensatorStubMsg {
	t.Helper()
	data, err := json.Marshal(natsAdapter.OrderFailed{OrderID: orderID, Reason: reason})
	require.NoError(t, err)
	return &compensatorStubMsg{subject: "order.failed", data: data}
}

func setupStockCompensatorHandlerTest(t *testing.T) (
	*paymentworker.StockCompensatorHandler,
	*mocks.MockOrderRepository,
	*mocks.MockProductRepository,
	*mocks.MockStockReleaseRepository,
) {
	t.Helper()
	ctrl := gomock.NewController(t)
	orderRepo := mocks.NewMockOrderRepository(ctrl)
	productRepo := mocks.NewMockProductRepository(ctrl)
	releaseRepo := mocks.NewMockStockReleaseRepository(ctrl)
	svc := service.NewStockCompensatorService(orderRepo, productRepo, releaseRepo)
	handler := paymentworker.NewStockCompensatorHandler(svc, context.Background())
	return handler, orderRepo, productRepo, releaseRepo
}

func TestStockCompensatorHandler_Handle_HappyPath(t *testing.T) {
	t.Run("should Ack on single-item compensation", func(t *testing.T) {
		handler, orderRepo, productRepo, releaseRepo := setupStockCompensatorHandlerTest(t)

		orderID := uuid.New()
		productID := uuid.New()
		orderRepo.EXPECT().GetOrderByID(gomock.Any(), orderID).Return(domain.Order{
			ID:     orderID,
			Status: domain.StatusFailed,
			Items:  []domain.OrderItem{{ProductID: productID, Quantity: 5}},
		}, nil)
		releaseRepo.EXPECT().InsertIfAbsent(gomock.Any(), orderID, productID, gomock.Any()).Return(true, nil)
		productRepo.EXPECT().IncrementStock(gomock.Any(), productID, int64(5)).Return(nil)

		msg := orderFailedMsg(t, orderID, "payment declined")
		handler.Handle(msg)

		require.Equal(t, 1, msg.ackCount)
		require.Equal(t, 0, msg.termCount)
		require.Equal(t, 0, msg.nakCount)
	})

	t.Run("should Ack on multi-item compensation", func(t *testing.T) {
		handler, orderRepo, productRepo, releaseRepo := setupStockCompensatorHandlerTest(t)

		orderID := uuid.New()
		p1, p2, p3 := uuid.New(), uuid.New(), uuid.New()
		orderRepo.EXPECT().GetOrderByID(gomock.Any(), orderID).Return(domain.Order{
			ID:     orderID,
			Status: domain.StatusFailed,
			Items: []domain.OrderItem{
				{ProductID: p1, Quantity: 1},
				{ProductID: p2, Quantity: 2},
				{ProductID: p3, Quantity: 3},
			},
		}, nil)
		releaseRepo.EXPECT().InsertIfAbsent(gomock.Any(), orderID, p1, gomock.Any()).Return(true, nil)
		releaseRepo.EXPECT().InsertIfAbsent(gomock.Any(), orderID, p2, gomock.Any()).Return(true, nil)
		releaseRepo.EXPECT().InsertIfAbsent(gomock.Any(), orderID, p3, gomock.Any()).Return(true, nil)
		productRepo.EXPECT().IncrementStock(gomock.Any(), p1, int64(1)).Return(nil)
		productRepo.EXPECT().IncrementStock(gomock.Any(), p2, int64(2)).Return(nil)
		productRepo.EXPECT().IncrementStock(gomock.Any(), p3, int64(3)).Return(nil)

		msg := orderFailedMsg(t, orderID, "payment declined")
		handler.Handle(msg)

		require.Equal(t, 1, msg.ackCount)
	})

	t.Run("should Ack on paid order (no-op compensation)", func(t *testing.T) {
		handler, orderRepo, productRepo, releaseRepo := setupStockCompensatorHandlerTest(t)

		orderID := uuid.New()
		orderRepo.EXPECT().GetOrderByID(gomock.Any(), orderID).Return(domain.Order{
			ID:     orderID,
			Status: domain.StatusPaid,
			Items:  []domain.OrderItem{{ProductID: uuid.New(), Quantity: 5}},
		}, nil)
		releaseRepo.EXPECT().InsertIfAbsent(gomock.Any(), gomock.Any(), gomock.Any(), gomock.Any()).Times(0)
		productRepo.EXPECT().IncrementStock(gomock.Any(), gomock.Any(), gomock.Any()).Times(0)

		msg := orderFailedMsg(t, orderID, "reason")
		handler.Handle(msg)

		require.Equal(t, 1, msg.ackCount)
	})

	t.Run("should Ack on idempotent retry (all InsertIfAbsent false)", func(t *testing.T) {
		handler, orderRepo, productRepo, releaseRepo := setupStockCompensatorHandlerTest(t)

		orderID := uuid.New()
		productID := uuid.New()
		orderRepo.EXPECT().GetOrderByID(gomock.Any(), orderID).Return(domain.Order{
			ID:     orderID,
			Status: domain.StatusFailed,
			Items:  []domain.OrderItem{{ProductID: productID, Quantity: 5}},
		}, nil)
		releaseRepo.EXPECT().InsertIfAbsent(gomock.Any(), orderID, productID, gomock.Any()).Return(false, nil)
		productRepo.EXPECT().IncrementStock(gomock.Any(), gomock.Any(), gomock.Any()).Times(0)

		msg := orderFailedMsg(t, orderID, "reason")
		handler.Handle(msg)

		require.Equal(t, 1, msg.ackCount)
	})
}

func TestStockCompensatorHandler_Handle_ErrorRouting(t *testing.T) {
	orderID := uuid.New()

	t.Run("should Term on ErrOrderNotFound", func(t *testing.T) {
		handler, orderRepo, _, _ := setupStockCompensatorHandlerTest(t)

		orderRepo.EXPECT().GetOrderByID(gomock.Any(), orderID).
			Return(domain.Order{}, domain.ErrOrderNotFound)

		msg := orderFailedMsg(t, orderID, "reason")
		handler.Handle(msg)

		require.Equal(t, 0, msg.ackCount)
		require.Equal(t, 1, msg.termCount)
		require.Equal(t, 0, msg.nakCount)
	})

	t.Run("should Term on wrapped ErrOrderNotFound (errors.Is through wrapping)", func(t *testing.T) {
		handler, orderRepo, _, _ := setupStockCompensatorHandlerTest(t)

		orderRepo.EXPECT().GetOrderByID(gomock.Any(), orderID).Return(
			domain.Order{}, fmt.Errorf("compensate: load order: %w", domain.ErrOrderNotFound),
		)

		msg := orderFailedMsg(t, orderID, "reason")
		handler.Handle(msg)

		require.Equal(t, 1, msg.termCount, "errors.Is must unwrap to detect ErrOrderNotFound")
	})

	t.Run("should Nak(5s) on ErrOrderAlreadyProcessing", func(t *testing.T) {
		handler, orderRepo, _, _ := setupStockCompensatorHandlerTest(t)

		orderRepo.EXPECT().GetOrderByID(gomock.Any(), orderID).Return(domain.Order{
			ID:     orderID,
			Status: domain.StatusProcessing,
			Items:  []domain.OrderItem{{ProductID: uuid.New(), Quantity: 5}},
		}, nil)

		msg := orderFailedMsg(t, orderID, "reason")
		handler.Handle(msg)

		require.Equal(t, 0, msg.ackCount)
		require.Equal(t, 0, msg.termCount)
		require.Equal(t, 1, msg.nakCount)
		require.Equal(t, 5*time.Second, msg.nakDelay)
	})

	t.Run("should Nak(5s) on wrapped ErrOrderAlreadyProcessing", func(t *testing.T) {
		handler, orderRepo, _, _ := setupStockCompensatorHandlerTest(t)

		orderRepo.EXPECT().GetOrderByID(gomock.Any(), orderID).Return(
			domain.Order{}, fmt.Errorf("compensate: %w", domain.ErrOrderAlreadyProcessing),
		)

		msg := orderFailedMsg(t, orderID, "reason")
		handler.Handle(msg)

		require.Equal(t, 1, msg.nakCount)
		require.Equal(t, 5*time.Second, msg.nakDelay)
	})

	t.Run("should Nak(10s) on generic transient error", func(t *testing.T) {
		handler, orderRepo, _, _ := setupStockCompensatorHandlerTest(t)

		orderRepo.EXPECT().GetOrderByID(gomock.Any(), orderID).
			Return(domain.Order{}, errors.New("db connection lost"))

		msg := orderFailedMsg(t, orderID, "reason")
		handler.Handle(msg)

		require.Equal(t, 0, msg.ackCount)
		require.Equal(t, 0, msg.termCount)
		require.Equal(t, 1, msg.nakCount)
		require.Equal(t, 10*time.Second, msg.nakDelay)
	})

	t.Run("should Nak(10s) on postgres InsertIfAbsent failure", func(t *testing.T) {
		handler, orderRepo, productRepo, releaseRepo := setupStockCompensatorHandlerTest(t)

		productID := uuid.New()
		orderRepo.EXPECT().GetOrderByID(gomock.Any(), orderID).Return(domain.Order{
			ID:     orderID,
			Status: domain.StatusFailed,
			Items:  []domain.OrderItem{{ProductID: productID, Quantity: 5}},
		}, nil)
		releaseRepo.EXPECT().InsertIfAbsent(gomock.Any(), orderID, productID, gomock.Any()).
			Return(false, errors.New("postgres deadlock"))
		productRepo.EXPECT().IncrementStock(gomock.Any(), gomock.Any(), gomock.Any()).Times(0)

		msg := orderFailedMsg(t, orderID, "reason")
		handler.Handle(msg)

		require.Equal(t, 1, msg.nakCount)
		require.Equal(t, 10*time.Second, msg.nakDelay)
	})

	t.Run("should Nak(10s) on transient IncrementStock error", func(t *testing.T) {
		handler, orderRepo, productRepo, releaseRepo := setupStockCompensatorHandlerTest(t)

		productID := uuid.New()
		orderRepo.EXPECT().GetOrderByID(gomock.Any(), orderID).Return(domain.Order{
			ID:     orderID,
			Status: domain.StatusFailed,
			Items:  []domain.OrderItem{{ProductID: productID, Quantity: 5}},
		}, nil)
		releaseRepo.EXPECT().InsertIfAbsent(gomock.Any(), orderID, productID, gomock.Any()).Return(true, nil)
		productRepo.EXPECT().IncrementStock(gomock.Any(), productID, int64(5)).
			Return(errors.New("mongo timeout"))

		msg := orderFailedMsg(t, orderID, "reason")
		handler.Handle(msg)

		require.Equal(t, 1, msg.nakCount)
		require.Equal(t, 10*time.Second, msg.nakDelay)
	})

	t.Run("should not Ack when ErrProductNotFound is swallowed by service", func(t *testing.T) {
		handler, orderRepo, productRepo, releaseRepo := setupStockCompensatorHandlerTest(t)

		productID := uuid.New()
		orderRepo.EXPECT().GetOrderByID(gomock.Any(), orderID).Return(domain.Order{
			ID:     orderID,
			Status: domain.StatusFailed,
			Items:  []domain.OrderItem{{ProductID: productID, Quantity: 5}},
		}, nil)
		releaseRepo.EXPECT().InsertIfAbsent(gomock.Any(), orderID, productID, gomock.Any()).Return(true, nil)
		productRepo.EXPECT().IncrementStock(gomock.Any(), productID, int64(5)).
			Return(domain.ErrProductNotFound)

		msg := orderFailedMsg(t, orderID, "reason")
		handler.Handle(msg)

		require.Equal(t, 0, msg.ackCount)
	})

	t.Run("ErrInvalidQuantity is permanent and should be termed", func(t *testing.T) {
		handler, orderRepo, productRepo, releaseRepo := setupStockCompensatorHandlerTest(t)

		productID := uuid.New()
		orderRepo.EXPECT().GetOrderByID(gomock.Any(), orderID).Return(domain.Order{
			ID:     orderID,
			Status: domain.StatusFailed,
			Items:  []domain.OrderItem{{ProductID: productID, Quantity: 0}},
		}, nil)
		releaseRepo.EXPECT().InsertIfAbsent(gomock.Any(), orderID, productID, gomock.Any()).Return(true, nil)
		productRepo.EXPECT().IncrementStock(gomock.Any(), productID, int64(0)).
			Return(domain.ErrInvalidQuantity)

		msg := orderFailedMsg(t, orderID, "reason")
		handler.Handle(msg)

		require.Equal(t, 1, msg.termCount,
			"ErrInvalidQuantity is a permanent error (item qty=0 is corrupt data - retry will never fix it). Handler falls to default -> Nak(10s) forever = poison pill. Fix: add case errors.Is(err, domain.ErrInvalidQuantity): _ = msg.Term() (with log).")
	})

	t.Run("ErrInvalidStatus from Compensate should term", func(t *testing.T) {
		handler, orderRepo, productRepo, releaseRepo := setupStockCompensatorHandlerTest(t)

		orderRepo.EXPECT().GetOrderByID(gomock.Any(), orderID).Return(domain.Order{
			ID:     orderID,
			Status: domain.OrderStatus(99),
			Items:  []domain.OrderItem{{ProductID: uuid.New(), Quantity: 5}},
		}, nil)
		releaseRepo.EXPECT().InsertIfAbsent(gomock.Any(), gomock.Any(), gomock.Any(), gomock.Any()).Times(0)
		productRepo.EXPECT().IncrementStock(gomock.Any(), gomock.Any(), gomock.Any()).Times(0)

		msg := orderFailedMsg(t, orderID, "reason")
		handler.Handle(msg)

		require.Equal(t, 1, msg.termCount,
			"Unknown order status currently silently compensates (Compensate has no default in its switch). Once Compensate is fixed to return ErrInvalidStatus, handler will fall to default -> Nak(10s) forever. Handler must add case errors.Is(err, domain.ErrInvalidStatus): _ = msg.Term() preemptively.")
	})
}

func TestStockCompensatorHandler_Handle_JSONEdgeCases(t *testing.T) {
	t.Run("Term on malformed JSON", func(t *testing.T) {
		handler, _, _, _ := setupStockCompensatorHandlerTest(t)

		msg := &compensatorStubMsg{subject: "order.failed", data: []byte(`{invalid`)}
		handler.Handle(msg)

		require.Equal(t, 1, msg.termCount)
		t.Log("DESIGN: malformed JSON is Term'd silently - no log. Unlike PaymentHandler which logs the subject. Diagnostic gap on poison pills.")
	})

	t.Run("Term on empty payload", func(t *testing.T) {
		handler, _, _, _ := setupStockCompensatorHandlerTest(t)

		msg := &compensatorStubMsg{subject: "order.failed", data: []byte{}}
		handler.Handle(msg)

		require.Equal(t, 1, msg.termCount)
	})

	t.Run("Term on array JSON", func(t *testing.T) {
		handler, _, _, _ := setupStockCompensatorHandlerTest(t)

		msg := &compensatorStubMsg{subject: "order.failed", data: []byte(`[]`)}
		handler.Handle(msg)

		require.Equal(t, 1, msg.termCount)
	})

	t.Run("Term on string JSON", func(t *testing.T) {
		handler, _, _, _ := setupStockCompensatorHandlerTest(t)

		msg := &compensatorStubMsg{subject: "order.failed", data: []byte(`"hello"`)}
		handler.Handle(msg)

		require.Equal(t, 1, msg.termCount)
	})

	t.Run("Term on non-UUID order_id", func(t *testing.T) {
		handler, _, _, _ := setupStockCompensatorHandlerTest(t)

		msg := &compensatorStubMsg{subject: "order.failed", data: []byte(`{"order_id":"not-a-uuid"}`)}
		handler.Handle(msg)

		require.Equal(t, 1, msg.termCount)
	})

	t.Run("Term on numeric order_id", func(t *testing.T) {
		handler, _, _, _ := setupStockCompensatorHandlerTest(t)

		msg := &compensatorStubMsg{subject: "order.failed", data: []byte(`{"order_id":123}`)}
		handler.Handle(msg)

		require.Equal(t, 1, msg.termCount)
	})

	t.Run("null JSON unmarshals to zero UUID, hits ErrOrderNotFound, Terms", func(t *testing.T) {
		handler, orderRepo, _, _ := setupStockCompensatorHandlerTest(t)

		orderRepo.EXPECT().GetOrderByID(gomock.Any(), uuid.Nil()).
			Return(domain.Order{}, domain.ErrOrderNotFound)

		msg := &compensatorStubMsg{subject: "order.failed", data: []byte(`null`)}
		handler.Handle(msg)

		require.Equal(t, 1, msg.termCount)
	})

	t.Run("empty object unmarshals to zero UUID, hits ErrOrderNotFound, Terms", func(t *testing.T) {
		handler, orderRepo, _, _ := setupStockCompensatorHandlerTest(t)

		orderRepo.EXPECT().GetOrderByID(gomock.Any(), uuid.Nil()).
			Return(domain.Order{}, domain.ErrOrderNotFound)

		msg := &compensatorStubMsg{subject: "order.failed", data: []byte(`{}`)}
		handler.Handle(msg)

		require.Equal(t, 1, msg.termCount)
	})

	t.Run("missing order_id field becomes zero UUID -> NotFound -> Term", func(t *testing.T) {
		handler, orderRepo, _, _ := setupStockCompensatorHandlerTest(t)

		orderRepo.EXPECT().GetOrderByID(gomock.Any(), uuid.Nil()).
			Return(domain.Order{}, domain.ErrOrderNotFound)

		msg := &compensatorStubMsg{subject: "order.failed", data: []byte(`{"reason":"x"}`)}
		handler.Handle(msg)

		require.Equal(t, 1, msg.termCount)
	})

	t.Run("camelCase orderID is not recognized (uses snake_case tag)", func(t *testing.T) {
		handler, orderRepo, _, _ := setupStockCompensatorHandlerTest(t)

		orderRepo.EXPECT().GetOrderByID(gomock.Any(), uuid.Nil()).
			Return(domain.Order{}, domain.ErrOrderNotFound)

		msg := &compensatorStubMsg{
			subject: "order.failed",
			data:    []byte(`{"orderID":"11111111-1111-1111-1111-111111111111"}`),
		}
		handler.Handle(msg)

		require.Equal(t, 1, msg.termCount, "unknown field name -> zero UUID -> NotFound")
	})

	t.Run("extra unknown fields are ignored", func(t *testing.T) {
		handler, orderRepo, productRepo, releaseRepo := setupStockCompensatorHandlerTest(t)

		orderID := uuid.New()
		productID := uuid.New()
		orderRepo.EXPECT().GetOrderByID(gomock.Any(), orderID).Return(domain.Order{
			ID:     orderID,
			Status: domain.StatusFailed,
			Items:  []domain.OrderItem{{ProductID: productID, Quantity: 5}},
		}, nil)
		releaseRepo.EXPECT().InsertIfAbsent(gomock.Any(), orderID, productID, gomock.Any()).Return(true, nil)
		productRepo.EXPECT().IncrementStock(gomock.Any(), productID, int64(5)).Return(nil)

		msg := &compensatorStubMsg{
			subject: "order.failed",
			data:    []byte(`{"order_id":"` + orderID.String() + `","reason":"x","extra":"ignored","nested":{"a":1}}`),
		}
		handler.Handle(msg)

		require.Equal(t, 1, msg.ackCount)
	})

	t.Run("missing reason (omitempty) -> empty string passed to Compensate", func(t *testing.T) {
		handler, orderRepo, productRepo, releaseRepo := setupStockCompensatorHandlerTest(t)

		orderID := uuid.New()
		productID := uuid.New()
		orderRepo.EXPECT().GetOrderByID(gomock.Any(), orderID).Return(domain.Order{
			ID:     orderID,
			Status: domain.StatusFailed,
			Items:  []domain.OrderItem{{ProductID: productID, Quantity: 5}},
		}, nil)
		releaseRepo.EXPECT().InsertIfAbsent(gomock.Any(), orderID, productID, gomock.Any()).Return(true, nil)
		productRepo.EXPECT().IncrementStock(gomock.Any(), productID, int64(5)).Return(nil)

		msg := &compensatorStubMsg{
			subject: "order.failed",
			data:    []byte(`{"order_id":"` + orderID.String() + `"}`),
		}
		handler.Handle(msg)

		require.Equal(t, 1, msg.ackCount)
	})

	t.Run("very long reason does not break parsing", func(t *testing.T) {
		handler, orderRepo, productRepo, releaseRepo := setupStockCompensatorHandlerTest(t)

		orderID := uuid.New()
		productID := uuid.New()
		longReason := string(make([]byte, 10000))
		orderRepo.EXPECT().GetOrderByID(gomock.Any(), orderID).Return(domain.Order{
			ID:     orderID,
			Status: domain.StatusFailed,
			Items:  []domain.OrderItem{{ProductID: productID, Quantity: 5}},
		}, nil)
		releaseRepo.EXPECT().InsertIfAbsent(gomock.Any(), orderID, productID, gomock.Any()).Return(true, nil)
		productRepo.EXPECT().IncrementStock(gomock.Any(), productID, int64(5)).Return(nil)

		msg := orderFailedMsg(t, orderID, longReason)
		handler.Handle(msg)

		require.Equal(t, 1, msg.ackCount)
	})

	t.Run("unicode reason does not break parsing", func(t *testing.T) {
		handler, orderRepo, productRepo, releaseRepo := setupStockCompensatorHandlerTest(t)

		orderID := uuid.New()
		productID := uuid.New()
		orderRepo.EXPECT().GetOrderByID(gomock.Any(), orderID).Return(domain.Order{
			ID:     orderID,
			Status: domain.StatusFailed,
			Items:  []domain.OrderItem{{ProductID: productID, Quantity: 5}},
		}, nil)
		releaseRepo.EXPECT().InsertIfAbsent(gomock.Any(), orderID, productID, gomock.Any()).Return(true, nil)
		productRepo.EXPECT().IncrementStock(gomock.Any(), productID, int64(5)).Return(nil)

		msg := orderFailedMsg(t, orderID, "cartão recusado 🚫 日本語")
		handler.Handle(msg)

		require.Equal(t, 1, msg.ackCount)
	})
}

func TestStockCompensatorHandler_Handle_Invariants(t *testing.T) {
	orderID := uuid.New()

	t.Run("exactly one terminal action on happy path", func(t *testing.T) {
		handler, orderRepo, productRepo, releaseRepo := setupStockCompensatorHandlerTest(t)

		productID := uuid.New()
		orderRepo.EXPECT().GetOrderByID(gomock.Any(), orderID).Return(domain.Order{
			ID:     orderID,
			Status: domain.StatusFailed,
			Items:  []domain.OrderItem{{ProductID: productID, Quantity: 5}},
		}, nil)
		releaseRepo.EXPECT().InsertIfAbsent(gomock.Any(), orderID, productID, gomock.Any()).Return(true, nil)
		productRepo.EXPECT().IncrementStock(gomock.Any(), productID, int64(5)).Return(nil)

		msg := orderFailedMsg(t, orderID, "reason")
		handler.Handle(msg)

		require.Equal(t, 1, msg.ackCount+msg.termCount+msg.nakCount)
	})

	t.Run("exactly one terminal action on error path", func(t *testing.T) {
		handler, orderRepo, _, _ := setupStockCompensatorHandlerTest(t)

		orderRepo.EXPECT().GetOrderByID(gomock.Any(), orderID).
			Return(domain.Order{}, domain.ErrOrderNotFound)

		msg := orderFailedMsg(t, orderID, "reason")
		handler.Handle(msg)

		require.Equal(t, 1, msg.ackCount+msg.termCount+msg.nakCount)
	})

	t.Run("exactly one terminal action on malformed JSON", func(t *testing.T) {
		handler, _, _, _ := setupStockCompensatorHandlerTest(t)

		msg := &compensatorStubMsg{subject: "order.failed", data: []byte(`{bad`)}
		handler.Handle(msg)

		require.Equal(t, 1, msg.ackCount+msg.termCount+msg.nakCount)
	})

	t.Run("exactly one terminal action on generic error", func(t *testing.T) {
		handler, orderRepo, _, _ := setupStockCompensatorHandlerTest(t)

		orderRepo.EXPECT().GetOrderByID(gomock.Any(), orderID).
			Return(domain.Order{}, errors.New("boom"))

		msg := orderFailedMsg(t, orderID, "reason")
		handler.Handle(msg)

		require.Equal(t, 1, msg.ackCount+msg.termCount+msg.nakCount)
	})
}

func TestStockCompensatorHandler_Handle_ContextPropagation(t *testing.T) {
	orderID := uuid.New()

	t.Run("baseCtx values propagate to service context", func(t *testing.T) {
		ctrl := gomock.NewController(t)
		orderRepo := mocks.NewMockOrderRepository(ctrl)
		productRepo := mocks.NewMockProductRepository(ctrl)
		releaseRepo := mocks.NewMockStockReleaseRepository(ctrl)
		svc := service.NewStockCompensatorService(orderRepo, productRepo, releaseRepo)

		type ctxKey string
		baseCtx := context.WithValue(context.Background(), ctxKey("trace"), "compensator-trace-1")
		handler := paymentworker.NewStockCompensatorHandler(svc, baseCtx)

		orderRepo.EXPECT().GetOrderByID(gomock.Any(), orderID).DoAndReturn(
			func(ctx context.Context, _ uuid.UUID) (domain.Order, error) {
				require.Equal(t, "compensator-trace-1", ctx.Value(ctxKey("trace")))
				_, hasDeadline := ctx.Deadline()
				require.True(t, hasDeadline, "20s timeout must be applied")
				return domain.Order{
					ID:     orderID,
					Status: domain.StatusPaid,
				}, nil
			},
		)

		msg := orderFailedMsg(t, orderID, "reason")
		handler.Handle(msg)

		require.Equal(t, 1, msg.ackCount)
	})

	t.Run("baseCtx canceled -> Nak(10s)", func(t *testing.T) {
		ctrl := gomock.NewController(t)
		orderRepo := mocks.NewMockOrderRepository(ctrl)
		productRepo := mocks.NewMockProductRepository(ctrl)
		releaseRepo := mocks.NewMockStockReleaseRepository(ctrl)
		svc := service.NewStockCompensatorService(orderRepo, productRepo, releaseRepo)

		ctx, cancel := context.WithCancel(context.Background())
		cancel()
		handler := paymentworker.NewStockCompensatorHandler(svc, ctx)

		orderRepo.EXPECT().GetOrderByID(gomock.Any(), orderID).Return(domain.Order{}, context.Canceled)

		msg := orderFailedMsg(t, orderID, "reason")
		handler.Handle(msg)

		require.Equal(t, 1, msg.nakCount)
		require.Equal(t, 10*time.Second, msg.nakDelay)
	})
}

func TestStockCompensatorHandler_Handle_NilBaseCtxFootgun(t *testing.T) {
	t.Run("BUG: nil baseCtx panics in Handle", func(t *testing.T) {
		ctrl := gomock.NewController(t)
		orderRepo := mocks.NewMockOrderRepository(ctrl)
		productRepo := mocks.NewMockProductRepository(ctrl)
		releaseRepo := mocks.NewMockStockReleaseRepository(ctrl)
		svc := service.NewStockCompensatorService(orderRepo, productRepo, releaseRepo)

		handler := paymentworker.NewStockCompensatorHandler(svc, nil)

		msg := orderFailedMsg(t, uuid.New(), "reason")

		require.Panics(t, func() { handler.Handle(msg) },
			"nil baseCtx -> context.WithTimeout(nil, ...) panics with 'cannot create context from nil parent'")
	})
}

func TestStockCompensatorHandler_Handle_Concurrency(t *testing.T) {
	t.Run("two Handle calls for same message: both invoke Compensate, both Ack", func(t *testing.T) {
		handler, orderRepo, productRepo, releaseRepo := setupStockCompensatorHandlerTest(t)

		orderID := uuid.New()
		productID := uuid.New()
		orderRepo.EXPECT().GetOrderByID(gomock.Any(), orderID).Return(domain.Order{
			ID:     orderID,
			Status: domain.StatusFailed,
			Items:  []domain.OrderItem{{ProductID: productID, Quantity: 5}},
		}, nil).Times(2)
		releaseRepo.EXPECT().InsertIfAbsent(gomock.Any(), orderID, productID, gomock.Any()).Return(true, nil)
		releaseRepo.EXPECT().InsertIfAbsent(gomock.Any(), orderID, productID, gomock.Any()).Return(false, nil)
		productRepo.EXPECT().IncrementStock(gomock.Any(), productID, int64(5)).Return(nil).Times(1)

		msg1 := orderFailedMsg(t, orderID, "reason")
		msg2 := orderFailedMsg(t, orderID, "reason")
		handler.Handle(msg1)
		handler.Handle(msg2)

		require.Equal(t, 1, msg1.ackCount)
		require.Equal(t, 1, msg2.ackCount)
		require.Equal(t, 2, msg1.ackCount+msg2.ackCount,
			"both redeliveries succeed (second is idempotent no-op via InsertIfAbsent=false)")
	})
}
