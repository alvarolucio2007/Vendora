CREATE TABLE orders (
    id UUID PRIMARY KEY,
    user_id UUID NOT NULL REFERENCES users(id),
    status TEXT NOT NULL,
    total_cents BIGINT NOT NULL,
    created_at TIMESTAMPTZ NOT NULL,
    updated_at TIMESTAMPTZ,

    CONSTRAINT orders_status_valid CHECK (
        status IN ('pending', 'paid', 'cancelled', 'failed')
    ),
    CONSTRAINT orders_total_cents_non_negative CHECK (
        total_cents >= 0
    )
);

CREATE INDEX idx_orders_user_id_created_at ON orders (user_id, created_at DESC);
