-- name: InsertStockRelease :execrows
INSERT INTO stock_releases (order_id,product_id,created_at)
VALUES ($1,$2,$3)
ON CONFLICT (order_id,product_id) DO NOTHING;
