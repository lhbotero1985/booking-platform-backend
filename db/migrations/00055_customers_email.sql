-- PC-C17: the patient token of Booka Clinical lists the customer records whose email is the
-- account's verified email (in any business), looked up by that email.

-- +goose Up
CREATE INDEX customers_email_idx ON customers (lower(email)) WHERE email IS NOT NULL;

-- +goose Down
DROP INDEX customers_email_idx;
