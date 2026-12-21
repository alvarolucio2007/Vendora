-- name: UpsertPending :one
INSERT INTO payment_attempts (
    id, order_id, idempotency_key, amount_cents, status, created_at, updated_at
) VALUES (
    $1, $2, $3, $4, $5, $6, $7
)
ON CONFLICT (idempotency_key) DO UPDATE
    SET updated_at = payment_attempts.updated_at
RETURNING *;

-- name: MarkSucceeded :execrows
UPDATE payment_attempts
SET status = 'succeeded',
    gateway_charge_id = $2,
    updated_at = $3
WHERE id = $1 AND status = 'pending';

-- name: MarkFailed :execrows
UPDATE payment_attempts
SET status = 'failed',
    failure_reason = $2,
    updated_at = $3
WHERE id = $1 AND status = 'pending';

-- name: GetPaymentByOrderID :one
SELECT * FROM payment_attempts WHERE order_id = $1;

-- name: GetPaymentByIdempotencyKey :one
SELECT * FROM payment_attempts
WHERE idempotency_key = $1 LIMIT 1;
