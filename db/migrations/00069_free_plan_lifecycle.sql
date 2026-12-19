-- Booka Gratis instead of expiring (phase PG, PG-B3, ADR-0042): when a demo or a paid plan ends the
-- business goes down to the free plan (ACTIVE on 'gratis') and keeps its data. The history of the
-- metrics (ADR-0027) records that state as FREE, so a business on Booka Gratis is not counted as a
-- paying one and its arrival is a churn or an ended demo.

-- +goose Up
ALTER TABLE subscription_status_changes DROP CONSTRAINT subscription_status_changes_status_valid;
ALTER TABLE subscription_status_changes ADD CONSTRAINT subscription_status_changes_status_valid CHECK (
    (from_status IS NULL OR from_status IN ('TRIALING', 'PENDING_PAYMENT', 'ACTIVE', 'PAST_DUE', 'EXPIRED', 'CANCELED', 'FREE'))
    AND to_status IN ('TRIALING', 'PENDING_PAYMENT', 'ACTIVE', 'PAST_DUE', 'EXPIRED', 'CANCELED', 'PURGED', 'FREE'));

-- +goose Down
DELETE FROM subscription_status_changes WHERE from_status = 'FREE' OR to_status = 'FREE';
ALTER TABLE subscription_status_changes DROP CONSTRAINT subscription_status_changes_status_valid;
ALTER TABLE subscription_status_changes ADD CONSTRAINT subscription_status_changes_status_valid CHECK (
    (from_status IS NULL OR from_status IN ('TRIALING', 'PENDING_PAYMENT', 'ACTIVE', 'PAST_DUE', 'EXPIRED', 'CANCELED'))
    AND to_status IN ('TRIALING', 'PENDING_PAYMENT', 'ACTIVE', 'PAST_DUE', 'EXPIRED', 'CANCELED', 'PURGED'));
