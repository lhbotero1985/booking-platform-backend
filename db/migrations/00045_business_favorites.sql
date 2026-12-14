-- Favorite businesses of an account (ADR-0031, decisions of the user 2026-11-30): a customer marks
-- up to 100 businesses and the web and the app show them on the home page. Personal data: the
-- business only sees how many accounts marked it (its OWNER), never which. A favorite goes with its
-- business (retention, ADR-0025) and with the anonymized account (ADR-0029).

-- +goose Up
CREATE TABLE business_favorites (
    user_id     uuid        NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    business_id uuid        NOT NULL REFERENCES businesses (id) ON DELETE CASCADE,
    created_at  timestamptz NOT NULL,
    PRIMARY KEY (user_id, business_id)
);
-- The account's list, newest first; the count of a business.
CREATE INDEX business_favorites_user_idx ON business_favorites (user_id, created_at DESC);
CREATE INDEX business_favorites_business_idx ON business_favorites (business_id);

-- +goose Down
DROP TABLE business_favorites;
