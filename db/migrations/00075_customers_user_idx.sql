-- +goose Up
-- The customer records of an account in every business: its loyalty cards (FID-4, ADR-0043).
CREATE INDEX customers_user_idx ON customers (user_id) WHERE user_id IS NOT NULL;

-- +goose Down
DROP INDEX customers_user_idx;
