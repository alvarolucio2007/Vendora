CREATE TABLE users (
    id UUID PRIMARY KEY,
    name TEXT NOT NULL,
    cpf VARCHAR(11) UNIQUE,
    email TEXT NOT NULL,
    password_hash BYTEA NOT NULL,
    created_at TIMESTAMPTZ NOT NULL,
    updated_at TIMESTAMPTZ,

    CONSTRAINT users_name_not_empty CHECK (LENGTH(TRIM(name)) > 0),
    CONSTRAINT users_cpf_format CHECK (cpf IS NULL OR cpf ~ '^\d{11}$'),
    CONSTRAINT users_email_not_empty CHECK (LENGTH(TRIM(email)) > 0)
);

CREATE UNIQUE INDEX idx_users_email_lower ON users (LOWER(email));
