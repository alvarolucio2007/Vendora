package ports

import (
	"context"
	"time"
	"uuid"
)

// StockReleaseRepository is the outbound port for tracking idempotent stock
// release markers per order item during compensation.
//
// Implementations live in the adapters layer and must honor the caller's
// [context.Context]: cancellation must abort the underlying operation and
// leave storage in a consistent state.
type StockReleaseRepository interface {
	// InsertIfAbsent records a stock release marker for (orderID, productID)
	// if no marker already exists.
	//
	// Returns true when the marker was newly inserted, or false when a marker
	// for the pair already exists. Returns a non-nil error if the lookup or
	// insertion fails.
	InsertIfAbsent(ctx context.Context, orderID, productID uuid.UUID, createdAt time.Time) (bool, error)
}
