-- +goose Up
-- The free service of a loyalty reward (FID-3, ADR-0043): the appointment costs 0 and keeps the
-- service's list price (to show what the customer saved and to measure the program).
ALTER TABLE appointments
    ADD COLUMN loyalty_reward boolean NOT NULL DEFAULT false,
    DROP CONSTRAINT appointments_discount_valid,
    ADD CONSTRAINT appointments_discount_valid CHECK (
        discount_percent BETWEEN 0 AND 90 AND list_price_minor >= price_minor
        AND (discount_percent > 0 OR list_price_minor = price_minor OR loyalty_reward)),
    ADD CONSTRAINT appointments_loyalty_reward_free CHECK (
        NOT loyalty_reward OR (price_minor = 0 AND discount_percent = 0));

-- +goose Down
UPDATE appointments SET list_price_minor = price_minor WHERE loyalty_reward;
ALTER TABLE appointments
    DROP CONSTRAINT appointments_loyalty_reward_free,
    DROP CONSTRAINT appointments_discount_valid,
    ADD CONSTRAINT appointments_discount_valid CHECK (
        discount_percent BETWEEN 0 AND 90 AND list_price_minor >= price_minor
        AND (discount_percent > 0 OR list_price_minor = price_minor)),
    DROP COLUMN loyalty_reward;
