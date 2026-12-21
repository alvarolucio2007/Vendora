ALTER TABLE orders DROP CONSTRAINT orders_status_valid;
ALTER TABLE orders ADD CONSTRAINT orders_status_valid CHECK (status IN ('pending', 'processing', 'paid', 'failed', 'cancelled'));
