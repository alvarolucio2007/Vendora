package nats

import (
	"context"
	"encoding/json"
	"fmt"
	"uuid"

	"github.com/alvarolucio2007/vendora/internal/domain"
	ports "github.com/alvarolucio2007/vendora/internal/ports/outbound"
	"github.com/nats-io/nats.go/jetstream"
)

var _ ports.EventPublisher = (*Publisher)(nil)

type Publisher struct {
	js jetstream.JetStream
}

func NewPublisher(js jetstream.JetStream) *Publisher {
	return &Publisher{js: js}
}

type OrderCreated struct {
	OrderID uuid.UUID `json:"order_id"`
}

// PublishOrderCreated implements [ports.EventPublisher].
func (p *Publisher) PublishOrderCreated(ctx context.Context, evt domain.OrderCreated) error {
	order := OrderCreated(evt)
	data, err := json.Marshal(order)
	if err != nil {
		return fmt.Errorf("nats: marshal order created: %w", err)
	}
	ack, err := p.js.Publish(ctx,
		"order.created",
		data,
		jetstream.WithMsgID("order-created-"+order.OrderID.String()))
	if err != nil {
		return err
	}
	_ = ack
	return nil
}
