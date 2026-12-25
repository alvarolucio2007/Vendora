-- name: CreateOrder :exec
INSERT INTO orders(
    id,user_id,status,total_cents,created_at
) VALUES (
    $1,$2,$3,$4,$5
);

-- name: GetOrderByID :one
SELECT * FROM orders
WHERE id = $1 LIMIT 1;

-- name: GetOrdersByUserID :many
SELECT * FROM orders
WHERE user_id = $1;

-- name: UpdateOrder :exec
UPDATE orders
SET
    user_id = COALESCE(NULLIF($1::uuid,'00000000-0000-0000-0000-000000000000'::uuid),user_id),
    status = COALESCE(NULLIF($2,''),status),
    total_cents = COALESCE($3::bigint,total_cents),
    updated_at = $4
WHERE id = $5;

-- name: DeleteOrder :exec
DELETE FROM orders
WHERE id = $1;

-- name: UpdateStatusOrder :exec
UPDATE orders
SET
    status = $1
WHERE id = $2;

-- name: TransitionOrderStatus :execrows
UPDATE orders
SET status = $1, updated_at = $2
WHERE id = $3 AND status = $4;

-- name: FindStaleProcessingOrders :many
SELECT * FROM orders
WHERE status = 'processing'
  AND updated_at < $1
ORDER BY updated_at ASC
LIMIT $2;

-- name: FindStalePendingOrders :many
SELECT * FROM orders
WHERE status = 'pending'
  AND created_at < $1
ORDER BY created_at ASC
LIMIT $2;
