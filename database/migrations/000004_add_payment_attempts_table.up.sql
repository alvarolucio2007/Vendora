CREATE TABLE payment_attempts (
    id                UUID PRIMARY KEY,
    order_id          UUID NOT NULL REFERENCES orders(id) ON DELETE CASCADE,
    idempotency_key   UUID NOT NULL UNIQUE,
    amount_cents      BIGINT NOT NULL,
    status            TEXT NOT NULL,
    gateway_charge_id TEXT,
    failure_reason    TEXT,
    created_at        TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at        TIMESTAMPTZ NOT NULL DEFAULT NOW(),

    CONSTRAINT payment_attempts_amount_cents_gte_zero CHECK (amount_cents >= 0),
    CONSTRAINT payment_attempts_status_valid CHECK (status IN ('pending', 'succeeded', 'failed'))
);

CREATE INDEX idx_payment_attempts_order_id ON payment_attempts (order_id);
