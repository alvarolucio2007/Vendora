-- name: CreateOrderItem :exec
INSERT INTO order_items (id, order_id, product_id, product_name, sku, quantity, unit_price_cents, created_at)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8);

-- name: GetOrderItemsByOrderID :many
SELECT * FROM order_items WHERE order_id = $1;
