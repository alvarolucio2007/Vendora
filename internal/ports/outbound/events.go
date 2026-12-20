package ports

import (
	"context"

	"github.com/alvarolucio2007/vendora/internal/domain"
)

type EventPublisher interface {
	PublishOrderCreated(ctx context.Context, evt domain.OrderCreated) error
}
