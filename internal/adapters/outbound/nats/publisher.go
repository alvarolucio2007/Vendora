package nats

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"time"
	"uuid"

	"github.com/alvarolucio2007/vendora/internal/domain"
	ports "github.com/alvarolucio2007/vendora/internal/ports/outbound"
	"github.com/nats-io/nats.go/jetstream"
)

var _ ports.EventPublisher = (*Publisher)(nil)
var _ ports.DLQPublisher = (*Publisher)(nil)

// Publisher is the outbound NATS JetStream adapter implementing
// [ports.EventPublisher].
type Publisher struct {
	js jetstream.JetStream
}

// NewPublisher constructs a [Publisher] backed by the given JetStream
// context.
func NewPublisher(js jetstream.JetStream) *Publisher {
	return &Publisher{js: js}
}

// OrderCreated is the JSON wire payload published on the "order.created"
// JetStream subject.
type OrderCreated struct {
	OrderID uuid.UUID `json:"order_id"`
}

// PublishOrderCreated implements [ports.EventPublisher].
//
// PublishOrderCreated serializes evt as [OrderCreated] and publishes it to the
// "order.created" subject with a deduplication message ID derived from the
// order ID.
//
// Returns a wrapped marshaling error if JSON encoding fails, or any error
// returned by [jetstream.JetStream.Publish].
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
	log.Printf("nats: published order.created stream=%s seq=%d dup=%v", ack.Stream, ack.Sequence, ack.Duplicate)
	return nil
}

// PaymentFailed is the JSON wire payload published on the "payment.failed"
// JetStream subject.
type PaymentFailed struct {
	OrderID uuid.UUID `json:"order_id"`
	Reason  string    `json:"reason"`
}

// PublishPaymentFailed implements [ports.EventPublisher].
//
// PublishPaymentFailed serializes evt as [PaymentFailed] and publishes it to the
// "payment.failed" subject with a deduplication message ID derived from the
// order ID.
//
// Returns a wrapped marshaling error if JSON encoding fails, or any error
// returned by [jetstream.JetStream.Publish].
func (p *Publisher) PublishPaymentFailed(ctx context.Context, evt domain.PaymentFailed) error {
	failPay := PaymentFailed(evt)
	data, err := json.Marshal(failPay)
	if err != nil {
		return fmt.Errorf("nats: marshal payment failed: %w", err)
	}
	_, err = p.js.Publish(ctx,
		"payment.failed",
		data,
		jetstream.WithMsgID("payment-failed-"+failPay.OrderID.String()))
	if err != nil {
		return err
	}
	return nil
}

// PaymentSucceeded is the JSON wire payload published on the
// "payment.succeeded" JetStream subject.
type PaymentSucceeded struct {
	OrderID  uuid.UUID `json:"order_id"`
	ChargeID string    `json:"charge_id"`
}

// PublishPaymentSucceeded implements [ports.EventPublisher].
//
// PublishPaymentSucceeded serializes evt as [PaymentSucceeded] and publishes it
// to the "payment.succeeded" subject with a deduplication message ID derived
// from the order ID.
//
// Returns a wrapped marshaling error if JSON encoding fails, or any error
// returned by [jetstream.JetStream.Publish].
func (p *Publisher) PublishPaymentSucceeded(ctx context.Context, evt domain.PaymentSucceeded) error {
	successPay := PaymentSucceeded(evt)
	data, err := json.Marshal(successPay)
	if err != nil {
		return fmt.Errorf("nats: marshal payment succeeded: %w", err)
	}
	_, err = p.js.Publish(ctx,
		"payment.succeeded",
		data,
		jetstream.WithMsgID("payment-succeeded-"+successPay.OrderID.String()))
	if err != nil {
		return err
	}
	return nil
}

// OrderFailed is the JSON wire payload published on the "order.failed"
// JetStream subject.
type OrderFailed struct {
	OrderID uuid.UUID `json:"order_id"`
	Reason  string    `json:"reason,omitempty"`
}

// PublishOrderFailed implements [ports.EventPublisher].
//
// PublishOrderFailed serializes evt as [OrderFailed] and publishes it to the
// "order.failed" subject with a deduplication message ID derived from the
// order ID.
//
// Returns a wrapped marshaling error if JSON encoding fails, or any error
// returned by [jetstream.JetStream.Publish].
func (p *Publisher) PublishOrderFailed(ctx context.Context, evt domain.OrderFailed) error {
	orderFail := OrderFailed(evt)
	data, err := json.Marshal(orderFail)
	if err != nil {
		return fmt.Errorf("nats: marshal order failed: %w", err)
	}
	_, err = p.js.Publish(ctx,
		"order.failed",
		data,
		jetstream.WithMsgID("order-failed-"+orderFail.OrderID.String()))
	if err != nil {
		return err
	}
	return nil
}

// OrderPaid is the JSON wire payload published on the "order.paid" JetStream
// subject.
type OrderPaid struct {
	OrderID uuid.UUID `json:"order_id"`
}

// PublishOrderPaid implements [ports.EventPublisher].
//
// PublishOrderPaid serializes evt as [OrderPaid] and publishes it to the
// "order.paid" subject with a deduplication message ID derived from the order
// ID.
//
// Returns a wrapped marshaling error if JSON encoding fails, or any error
// returned by [jetstream.JetStream.Publish].
func (p *Publisher) PublishOrderPaid(ctx context.Context, evt domain.OrderPaid) error {
	orderPaid := OrderPaid(evt)
	data, err := json.Marshal(orderPaid)
	if err != nil {
		return fmt.Errorf("nats: marshal order paid: %w", err)
	}
	_, err = p.js.Publish(ctx,
		"order.paid",
		data,
		jetstream.WithMsgID("order-paid-"+orderPaid.OrderID.String()))
	if err != nil {
		return err
	}
	return nil
}

// DLQMessage is the JSON wire envelope published to dead letter queue
// subjects ("dlq." + subject) for unrecoverable JetStream failures.
type DLQMessage struct {
	OriginalSubject string            `json:"original_subject"`
	Consumer        string            `json:"consumer"`
	Reason          string            `json:"reason"`
	DeliveryCount   uint64            `json:"delivery_count"`
	FailedAt        time.Time         `json:"failed_at"`
	Payload         json.RawMessage   `json:"payload"`
	Headers         map[string]string `json:"headers"`
}

// PublishDLQ implements [ports.DLQPublisher].
//
// PublishDLQ serializes env as [DLQMessage] and publishes it to the
// "dlq." + subject JetStream subject with a deduplication message ID derived
// from env.Consumer.
//
// Returns a wrapped marshaling error if JSON encoding fails, or any error
// returned by [jetstream.JetStream.Publish].
func (p *Publisher) PublishDLQ(ctx context.Context, subject string, env domain.DLQMessage) error {
	message := DLQMessage(env)
	data, err := json.Marshal(message)
	if err != nil {
		return fmt.Errorf("nats: marshal publish dlq: %w", err)
	}
	_, err = p.js.Publish(ctx,
		"dlq."+subject,
		data,
		jetstream.WithMsgID("dlq-"+env.Consumer),
	)
	return err
}
