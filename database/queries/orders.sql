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
    user_id = $1,
    status = $2,
    total_cents = $3,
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
