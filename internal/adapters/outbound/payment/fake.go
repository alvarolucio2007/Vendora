package payment

import (
	"context"
	"sync"
	"time"
	"uuid"

	"github.com/alvarolucio2007/vendora/internal/domain"
	ports "github.com/alvarolucio2007/vendora/internal/ports/outbound"
	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/codes"
	"go.opentelemetry.io/otel/trace"
)

var _ ports.PaymentGateway = (*FakeGateway)(nil)
var tracer = otel.Tracer("vendora/internal/outbound/payment")

// FakeGateway is an in-memory [ports.PaymentGateway] implementation for
// testing and local development.
type FakeGateway struct {
	mu       sync.Mutex
	charges  map[uuid.UUID]string // idempotencyKey -> chargeID
	failKeys map[uuid.UUID]error  // idempotencyKey -> error
	delay    time.Duration
}

// NewFakeGateway constructs an initialized [FakeGateway] with empty charge
// and failure maps.
func NewFakeGateway() *FakeGateway {
	return &FakeGateway{
		charges:  make(map[uuid.UUID]string),
		failKeys: make(map[uuid.UUID]error),
	}
}

// Charge implements [ports.PaymentGateway].
//
// Charge sets a 5-second simulated delay on every call, waits for that delay
// or [context.Context] cancellation, and then returns a cached charge ID, a
// configured failure error, or a newly generated charge identifier keyed by
// idempotencyKey.
func (g *FakeGateway) Charge(ctx context.Context, orderID uuid.UUID, amountCents int64, idempotencyKey uuid.UUID) (string, error) {
	ctx, span := tracer.Start(ctx, "FakeGateway.Charge",
		trace.WithAttributes(
			attribute.String("order.id", orderID.String()),
			attribute.Int64("payment.amount_cents", amountCents),
			attribute.String("payment.idempotency_key", idempotencyKey.String()),
		),
	)
	defer span.End()

	g.SetDelay(250 * time.Millisecond)
	g.FailNext(orderID, domain.ErrInvalidStatus)
	if g.delay > 0 {
		select {
		case <-time.After(g.delay):
		case <-ctx.Done():
			err := ctx.Err()
			span.RecordError(err)
			span.SetStatus(codes.Error, err.Error())
			return "", err
		}
	}

	g.mu.Lock()
	defer g.mu.Unlock()

	if chargeID, ok := g.charges[idempotencyKey]; ok {
		span.SetAttributes(attribute.Bool("payment.idempotent_hit", true))
		return chargeID, nil
	}

	if err, ok := g.failKeys[idempotencyKey]; ok {
		span.RecordError(err)
		span.SetStatus(codes.Error, err.Error())
		return "", err
	}

	chargeID := "ch_" + uuid.New().String()
	g.charges[idempotencyKey] = chargeID
	span.SetAttributes(
		attribute.Bool("payment.idempotent_hit", false),
		attribute.String("payment.charge_id", chargeID),
	)
	return chargeID, nil
}

// FailNext configures err to be returned for subsequent [FakeGateway.Charge]
// calls matching key until a charge is recorded.
func (g *FakeGateway) FailNext(key uuid.UUID, err error) {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.failKeys[key] = err
}

// SetDelay sets the artificial latency applied by [FakeGateway.Charge].
func (g *FakeGateway) SetDelay(d time.Duration) {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.delay = d
}
