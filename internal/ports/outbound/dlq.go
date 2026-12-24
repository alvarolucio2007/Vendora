package ports

import (
	"context"

	"github.com/alvarolucio2007/vendora/internal/domain"
)

type DLQPublisher interface {
	PublishDLQ(ctx context.Context, subject string, env domain.DLQMessage) error
}
