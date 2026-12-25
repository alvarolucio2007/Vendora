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
	"github.com/nats-io/nats.go"
	"github.com/nats-io/nats.go/jetstream"
	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/codes"
	"go.opentelemetry.io/otel/propagation"
	"go.opentelemetry.io/otel/trace"
)

var _ ports.EventPublisher = (*Publisher)(nil)
var _ ports.DLQPublisher = (*Publisher)(nil)
var tracer = otel.Tracer("vendora/internal/outbound/nats")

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
	ctx, span := tracer.Start(ctx, "Publisher.PublishOrderCreated",
		trace.WithAttributes(
			attribute.String("messaging.system", "nats"),
			attribute.String("messaging.destination.name", "order.created"),
			attribute.String("order.id", evt.OrderID.String()),
		),
	)
	defer span.End()

	order := OrderCreated(evt)
	data, err := json.Marshal(order)
	if err != nil {
		err = fmt.Errorf("nats: marshal order created: %w", err)
		span.RecordError(err)
		span.SetStatus(codes.Error, err.Error())
		return err
	}
	ack, err := p.publishWithTrace(ctx,
		"order.created",
		"order-created-"+order.OrderID.String(),
		data,
	)
	if err != nil {
		span.RecordError(err)
		span.SetStatus(codes.Error, err.Error())
		return err
	}
	span.SetAttributes(
		attribute.String("messaging.nats.stream", ack.Stream),
		attribute.Int64("messaging.nats.sequence", int64(ack.Sequence)),
		attribute.Bool("messaging.nats.duplicate", ack.Duplicate),
	)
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
	ctx, span := tracer.Start(ctx, "Publisher.PublishPaymentFailed",
		trace.WithAttributes(
			attribute.String("messaging.system", "nats"),
			attribute.String("messaging.destination.name", "payment.failed"),
			attribute.String("order.id", evt.OrderID.String()),
		),
	)
	defer span.End()

	failPay := PaymentFailed(evt)
	data, err := json.Marshal(failPay)
	if err != nil {
		err = fmt.Errorf("nats: marshal payment failed: %w", err)
		span.RecordError(err)
		span.SetStatus(codes.Error, err.Error())
		return err
	}
	ack, err := p.publishWithTrace(ctx,
		"payment.failed",
		"payment-failed-"+failPay.OrderID.String(),
		data,
	)
	if err != nil {
		span.RecordError(err)
		span.SetStatus(codes.Error, err.Error())
		return err
	}
	span.SetAttributes(
		attribute.String("messaging.nats.stream", ack.Stream),
		attribute.Int64("messaging.nats.sequence", int64(ack.Sequence)),
		attribute.Bool("messaging.nats.duplicate", ack.Duplicate),
	)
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
	ctx, span := tracer.Start(ctx, "Publisher.PublishPaymentSucceeded",
		trace.WithAttributes(
			attribute.String("messaging.system", "nats"),
			attribute.String("messaging.destination.name", "payment.succeeded"),
			attribute.String("order.id", evt.OrderID.String()),
			attribute.String("payment.charge_id", evt.ChargeID),
		),
	)
	defer span.End()

	successPay := PaymentSucceeded(evt)
	data, err := json.Marshal(successPay)
	if err != nil {
		err = fmt.Errorf("nats: marshal payment succeeded: %w", err)
		span.RecordError(err)
		span.SetStatus(codes.Error, err.Error())
		return err
	}
	ack, err := p.publishWithTrace(ctx,
		"payment.succeeded",
		"payment-succeeded-"+successPay.OrderID.String(),
		data,
	)
	if err != nil {
		span.RecordError(err)
		span.SetStatus(codes.Error, err.Error())
		return err
	}
	span.SetAttributes(
		attribute.String("messaging.nats.stream", ack.Stream),
		attribute.Int64("messaging.nats.sequence", int64(ack.Sequence)),
		attribute.Bool("messaging.nats.duplicate", ack.Duplicate),
	)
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
	ctx, span := tracer.Start(ctx, "Publisher.PublishOrderFailed",
		trace.WithAttributes(
			attribute.String("messaging.system", "nats"),
			attribute.String("messaging.destination.name", "order.failed"),
			attribute.String("order.id", evt.OrderID.String()),
		),
	)
	defer span.End()

	orderFail := OrderFailed(evt)
	data, err := json.Marshal(orderFail)
	if err != nil {
		err = fmt.Errorf("nats: marshal order failed: %w", err)
		span.RecordError(err)
		span.SetStatus(codes.Error, err.Error())
		return err
	}
	ack, err := p.publishWithTrace(ctx,
		"order.failed",
		"order-failed-"+orderFail.OrderID.String(),
		data,
	)
	if err != nil {
		span.RecordError(err)
		span.SetStatus(codes.Error, err.Error())
		return err
	}
	span.SetAttributes(
		attribute.String("messaging.nats.stream", ack.Stream),
		attribute.Int64("messaging.nats.sequence", int64(ack.Sequence)),
		attribute.Bool("messaging.nats.duplicate", ack.Duplicate),
	)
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
	ctx, span := tracer.Start(ctx, "Publisher.PublishOrderPaid",
		trace.WithAttributes(
			attribute.String("messaging.system", "nats"),
			attribute.String("messaging.destination.name", "order.paid"),
			attribute.String("order.id", evt.OrderID.String()),
		),
	)
	defer span.End()

	orderPaid := OrderPaid(evt)
	data, err := json.Marshal(orderPaid)
	if err != nil {
		err = fmt.Errorf("nats: marshal order paid: %w", err)
		span.RecordError(err)
		span.SetStatus(codes.Error, err.Error())
		return err
	}
	ack, err := p.publishWithTrace(ctx,
		"order.paid",
		"order-paid-"+orderPaid.OrderID.String(),
		data,
	)
	if err != nil {
		span.RecordError(err)
		span.SetStatus(codes.Error, err.Error())
		return err
	}
	span.SetAttributes(
		attribute.String("messaging.nats.stream", ack.Stream),
		attribute.Int64("messaging.nats.sequence", int64(ack.Sequence)),
		attribute.Bool("messaging.nats.duplicate", ack.Duplicate),
	)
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
	dlqSubject := "dlq." + subject
	ctx, span := tracer.Start(ctx, "Publisher.PublishDLQ",
		trace.WithAttributes(
			attribute.String("messaging.system", "nats"),
			attribute.String("messaging.destination.name", dlqSubject),
			attribute.String("messaging.dlq.original_subject", subject),
			attribute.String("messaging.consumer", env.Consumer),
			attribute.Int64("messaging.delivery_count", int64(env.DeliveryCount)),
		),
	)
	defer span.End()

	message := DLQMessage(env)
	data, err := json.Marshal(message)
	if err != nil {
		err = fmt.Errorf("nats: marshal publish dlq: %w", err)
		span.RecordError(err)
		span.SetStatus(codes.Error, err.Error())
		return err
	}
	ack, err := p.publishWithTrace(ctx,
		dlqSubject,
		"dlq-"+env.Consumer,
		data,
	)
	if err != nil {
		span.RecordError(err)
		span.SetStatus(codes.Error, err.Error())
		return err
	}
	span.SetAttributes(
		attribute.String("messaging.nats.stream", ack.Stream),
		attribute.Int64("messaging.nats.sequence", int64(ack.Sequence)),
		attribute.Bool("messaging.nats.duplicate", ack.Duplicate),
	)
	return nil
}

func injectTraceContext(ctx context.Context, headers nats.Header) {
	if headers == nil {
		return
	}
	carrier := propagation.MapCarrier{}
	otel.GetTextMapPropagator().Inject(ctx, carrier)
	for k, v := range carrier {
		headers.Set(k, v)
	}
}

func (p *Publisher) publishWithTrace(ctx context.Context, subject, msgID string, data []byte) (*jetstream.PubAck, error) {
	msg := nats.NewMsg(subject)
	msg.Data = data
	msg.Header = make(nats.Header)
	injectTraceContext(ctx, msg.Header)

	return p.js.PublishMsg(ctx, msg, jetstream.WithMsgID(msgID))
}
