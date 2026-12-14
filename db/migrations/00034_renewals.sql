-- Renewals, past due, notices and retention (phase 11B, task 11B.3, ADR-0025, decisions of the
-- user 2026-11-28): the card is charged when the paid period ends; a failed charge leaves the
-- subscription PAST_DUE (still visible) and is retried once a day, 3 times; then it expires.
-- 30 days after expiring (or after its creation, for a business that never paid) the business
-- and all its data are deleted, with a notice 7 days before.

-- +goose Up
ALTER TABLE subscriptions
    -- Failed charges of the current renewal (0 while none failed) and when to try again.
    ADD COLUMN renewal_failures   integer NOT NULL DEFAULT 0,
    ADD COLUMN next_charge_at     timestamptz,
    -- When the notices were sent (each once per occasion).
    ADD COLUMN trial_notice_at    timestamptz,
    ADD COLUMN deletion_notice_at timestamptz,
    ADD CONSTRAINT subscriptions_renewal_failures_valid CHECK (renewal_failures BETWEEN 0 AND 10);

-- The hourly jobs scan by these dates.
CREATE INDEX subscriptions_renewal_idx ON subscriptions (period_end) WHERE status IN ('ACTIVE', 'PAST_DUE');
CREATE INDEX subscriptions_retention_idx ON subscriptions (expired_at) WHERE status = 'EXPIRED';

-- +goose Down
DROP INDEX subscriptions_retention_idx;
DROP INDEX subscriptions_renewal_idx;
ALTER TABLE subscriptions
    DROP CONSTRAINT subscriptions_renewal_failures_valid,
    DROP COLUMN deletion_notice_at,
    DROP COLUMN trial_notice_at,
    DROP COLUMN next_charge_at,
    DROP COLUMN renewal_failures;
