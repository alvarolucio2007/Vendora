package payment

import (
	"context"
	"sync"
	"time"
	"uuid"

	ports "github.com/alvarolucio2007/vendora/internal/ports/outbound"
)

var _ ports.PaymentGateway = (*FakeGateway)(nil)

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
	g.SetDelay(5 * time.Second)
	if g.delay > 0 {
		select {
		case <-time.After(g.delay):
		case <-ctx.Done():
			return "", ctx.Err()
		}
	}

	g.mu.Lock()
	defer g.mu.Unlock()

	if chargeID, ok := g.charges[idempotencyKey]; ok {
		return chargeID, nil
	}

	if err, ok := g.failKeys[idempotencyKey]; ok {
		return "", err
	}

	chargeID := "ch_" + uuid.New().String()
	g.charges[idempotencyKey] = chargeID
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
