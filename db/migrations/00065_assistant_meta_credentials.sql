-- BOT7 M4 (ADR-0041): the Meta credentials of a business that connected its own number with
-- Embedded Signup. The business token (and the two-step PIN Booka set when it registered a new
-- number) are sealed with AES-256-GCM (ASSISTANT_META_TOKEN_KEY) bound to the business id; the
-- plaintext is never stored nor logged. A number of Booka's own account (linked by the platform
-- admin) has no row here: it is served with Booka's system token. Unlinking deletes the row.

-- +goose Up
CREATE TABLE assistant_meta_credentials (
    business_id  uuid        PRIMARY KEY REFERENCES businesses (id) ON DELETE CASCADE,
    token        bytea       NOT NULL,
    pin          bytea,
    key_version  smallint    NOT NULL DEFAULT 1,
    created_at   timestamptz NOT NULL,
    updated_at   timestamptz NOT NULL,
    CONSTRAINT assistant_meta_credentials_token_size CHECK (octet_length(token) BETWEEN 29 AND 4096),
    CONSTRAINT assistant_meta_credentials_pin_size CHECK (pin IS NULL OR octet_length(pin) BETWEEN 29 AND 64),
    CONSTRAINT assistant_meta_credentials_key_version CHECK (key_version >= 1)
);

-- +goose Down
DROP TABLE assistant_meta_credentials;
