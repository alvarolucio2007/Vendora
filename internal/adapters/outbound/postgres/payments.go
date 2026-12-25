package postgres

import (
	"context"
	"errors"
	"time"
	"uuid"

	"github.com/alvarolucio2007/vendora/internal/adapters/outbound/postgres/postgresdb"
	"github.com/alvarolucio2007/vendora/internal/domain"
	"github.com/alvarolucio2007/vendora/internal/platform"
	ports "github.com/alvarolucio2007/vendora/internal/ports/outbound"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/codes"
	"go.opentelemetry.io/otel/trace"
)

var _ ports.PaymentRepository = (*PaymentRepo)(nil)

// PaymentRepo is the PostgreSQL outbound adapter implementing
// [ports.PaymentRepository].
type PaymentRepo struct {
	pool    *pgxpool.Pool
	queries *postgresdb.Queries
}

// NewPaymentRepo constructs a [PaymentRepo] backed by pool and an
// initialized sqlc query runner.
func NewPaymentRepo(pool *pgxpool.Pool) *PaymentRepo {
	return &PaymentRepo{
		pool:    pool,
		queries: postgresdb.New(pool),
	}
}

// GetByIdempotencyKey implements [ports.PaymentRepository].
//
// GetByIdempotencyKey loads the [domain.PaymentAttempt] matching key from
// PostgreSQL within [platform.PostgresQueryTimeout].
//
// Returns [domain.ErrPaymentAttemptNotFound] if no row exists.
// Returns [domain.ErrInvalidPaymentAttemptStatus] if the persisted status
// cannot be parsed.
// Returns any underlying database error otherwise.
func (p *PaymentRepo) GetByIdempotencyKey(ctx context.Context, key uuid.UUID) (domain.PaymentAttempt, error) {
	ctx, cancel := context.WithTimeout(ctx, platform.PostgresQueryTimeout)
	defer cancel()
	ctx, span := tracer.Start(ctx, "PaymentRepo.GetByIdempotencyKey",
		trace.WithAttributes(attribute.String("payment.idempotency_key", key.String())),
	)
	defer span.End()

	pgPayAtt, err := p.queries.GetPaymentByIdempotencyKey(ctx, key)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return domain.PaymentAttempt{}, domain.ErrPaymentAttemptNotFound
		}
		span.RecordError(err)
		span.SetStatus(codes.Error, err.Error())
		return domain.PaymentAttempt{}, err
	}
	var updatedAt *time.Time
	if pgPayAtt.UpdatedAt.Valid {
		t := pgPayAtt.UpdatedAt.Time
		updatedAt = &t
	}
	payAtt := domain.PaymentAttempt{
		ID:              pgPayAtt.ID,
		OrderID:         pgPayAtt.OrderID,
		IdempotencyKey:  pgPayAtt.IdempotencyKey,
		AmountCents:     pgPayAtt.AmountCents,
		GatewayChargeID: pgPayAtt.GatewayChargeID.String,
		FailureReason:   pgPayAtt.FailureReason.String,
		CreatedAt:       pgPayAtt.CreatedAt.Time,
		UpdatedAt:       updatedAt,
	}
	status, err := domain.ToPaymentAttemptStatus(pgPayAtt.Status)
	if err != nil {
		span.RecordError(err)
		span.SetStatus(codes.Error, err.Error())
		return domain.PaymentAttempt{}, domain.ErrInvalidPaymentAttemptStatus
	}
	payAtt.Status = status
	return payAtt, nil
}

// GetByOrderID implements [ports.PaymentRepository].
//
// GetByOrderID loads the [domain.PaymentAttempt] associated with orderID from
// PostgreSQL within [platform.PostgresQueryTimeout].
//
// Returns [domain.ErrPaymentAttemptNotFound] if no row exists.
// Returns [domain.ErrInvalidPaymentAttemptStatus] if the persisted status
// cannot be parsed.
// Returns any underlying database error otherwise.
func (p *PaymentRepo) GetByOrderID(ctx context.Context, orderID uuid.UUID) (domain.PaymentAttempt, error) {
	ctx, cancel := context.WithTimeout(ctx, platform.PostgresQueryTimeout)
	defer cancel()
	pgPayAtt, err := p.queries.GetPaymentByOrderID(ctx, orderID)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return domain.PaymentAttempt{}, domain.ErrPaymentAttemptNotFound
		}
		return domain.PaymentAttempt{}, err
	}
	var updatedAt *time.Time
	if pgPayAtt.UpdatedAt.Valid {
		t := pgPayAtt.UpdatedAt.Time
		updatedAt = &t
	}
	payAtt := domain.PaymentAttempt{
		ID:              pgPayAtt.ID,
		OrderID:         pgPayAtt.OrderID,
		IdempotencyKey:  pgPayAtt.IdempotencyKey,
		AmountCents:     pgPayAtt.AmountCents,
		GatewayChargeID: pgPayAtt.GatewayChargeID.String,
		FailureReason:   pgPayAtt.FailureReason.String,
		CreatedAt:       pgPayAtt.CreatedAt.Time,
		UpdatedAt:       updatedAt,
	}
	status, err := domain.ToPaymentAttemptStatus(pgPayAtt.Status)
	if err != nil {
		return domain.PaymentAttempt{}, domain.ErrInvalidPaymentAttemptStatus
	}
	payAtt.Status = status
	return payAtt, nil
}

// MarkFailed implements [ports.PaymentRepository].
//
// MarkFailed records reason and updatedAt for attemptID in PostgreSQL within
// [platform.PostgresQueryTimeout].
//
// Returns true, nil if a row was updated, false, nil if no row matched, or
// the underlying database error.
func (p *PaymentRepo) MarkFailed(ctx context.Context, attemptID uuid.UUID, reason string, updatedAt time.Time) (bool, error) {
	ctx, cancel := context.WithTimeout(ctx, platform.PostgresQueryTimeout)
	defer cancel()
	ctx, span := tracer.Start(ctx, "PaymentRepo.MarkFailed",
		trace.WithAttributes(attribute.String("payment.attempt_id", attemptID.String())),
	)
	defer span.End()

	params := postgresdb.MarkFailedParams{
		ID: attemptID,
		FailureReason: pgtype.Text{
			String: reason,
			Valid:  true,
		},
		UpdatedAt: pgtype.Timestamptz{
			Time:             updatedAt,
			InfinityModifier: 0,
			Valid:            true,
		},
	}
	res, err := p.queries.MarkFailed(ctx, params)
	if err != nil {
		span.RecordError(err)
		span.SetStatus(codes.Error, err.Error())
		return false, err
	}
	updated := res != 0
	span.SetAttributes(attribute.Bool("db.updated", updated))
	return updated, nil
}

// MarkSucceeded implements [ports.PaymentRepository].
//
// MarkSucceeded records chargeID and updatedAt for attemptID in PostgreSQL
// within [platform.PostgresQueryTimeout].
//
// Returns true, nil if a row was updated, false, nil if no row matched, or
// the underlying database error.
func (p *PaymentRepo) MarkSucceeded(ctx context.Context, attemptID uuid.UUID, chargeID string, updatedAt time.Time) (bool, error) {
	ctx, cancel := context.WithTimeout(ctx, platform.PostgresQueryTimeout)
	defer cancel()
	ctx, span := tracer.Start(ctx, "PaymentRepo.MarkSucceeded",
		trace.WithAttributes(attribute.String("payment.attempt_id", attemptID.String())),
	)
	defer span.End()

	params := postgresdb.MarkSucceededParams{
		ID: attemptID,
		GatewayChargeID: pgtype.Text{
			String: chargeID,
			Valid:  true,
		},
		UpdatedAt: pgtype.Timestamptz{
			Time:             updatedAt,
			InfinityModifier: 0,
			Valid:            true,
		},
	}
	res, err := p.queries.MarkSucceeded(ctx, params)
	if err != nil {
		span.RecordError(err)
		span.SetStatus(codes.Error, err.Error())
		return false, err
	}
	updated := res != 0
	span.SetAttributes(attribute.Bool("db.updated", updated))
	return updated, nil
}

// UpsertPending implements [ports.PaymentRepository].
//
// UpsertPending inserts or updates the pending [domain.PaymentAttempt] row
// in PostgreSQL within [platform.PostgresQueryTimeout] and returns the
// persisted record.
//
// Returns [domain.ErrInvalidPaymentAttemptStatus] if the returned status
// cannot be parsed, or any underlying database error.
func (p *PaymentRepo) UpsertPending(ctx context.Context, payAtt domain.PaymentAttempt) (domain.PaymentAttempt, error) {
	ctx, cancel := context.WithTimeout(ctx, platform.PostgresQueryTimeout)
	defer cancel()
	ctx, span := tracer.Start(ctx, "PaymentRepo.UpsertPending",
		trace.WithAttributes(
			attribute.String("payment.attempt_id", payAtt.ID.String()),
			attribute.String("order.id", payAtt.OrderID.String()),
		),
	)
	defer span.End()

	params := postgresdb.UpsertPendingParams{
		ID:             payAtt.ID,
		OrderID:        payAtt.OrderID,
		IdempotencyKey: payAtt.IdempotencyKey,
		AmountCents:    payAtt.AmountCents,
		Status:         payAtt.Status.String(),
		CreatedAt: pgtype.Timestamptz{
			Time:             payAtt.CreatedAt,
			InfinityModifier: 0,
			Valid:            true,
		},
	}
	if payAtt.UpdatedAt != nil {
		params.UpdatedAt = pgtype.Timestamptz{
			Time:             *payAtt.UpdatedAt,
			InfinityModifier: 0,
			Valid:            true,
		}
	}
	res, err := p.queries.UpsertPending(ctx, params)
	if err != nil {
		span.RecordError(err)
		span.SetStatus(codes.Error, err.Error())
		return domain.PaymentAttempt{}, err
	}

	var updatedAt *time.Time
	if res.UpdatedAt.Valid {
		t := res.UpdatedAt.Time
		updatedAt = &t
	}
	payRes := domain.PaymentAttempt{
		ID:              res.ID,
		OrderID:         res.OrderID,
		IdempotencyKey:  res.IdempotencyKey,
		AmountCents:     res.AmountCents,
		GatewayChargeID: res.GatewayChargeID.String,
		FailureReason:   res.FailureReason.String,
		CreatedAt:       res.CreatedAt.Time,
		UpdatedAt:       updatedAt,
	}
	status, err := domain.ToPaymentAttemptStatus(res.Status)
	if err != nil {
		span.RecordError(err)
		span.SetStatus(codes.Error, err.Error())
		return domain.PaymentAttempt{}, domain.ErrInvalidPaymentAttemptStatus
	}
	payRes.Status = status
	return payRes, nil
}
