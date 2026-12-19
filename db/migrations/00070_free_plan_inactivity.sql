-- Inactivity of Booka Gratis (phase PG, PG-B6, ADR-0042, decision D10): when no member of a
-- business on the free plan enters Booka for 6 months its owners get a notice; at 12 months (and
-- at least 30 days after the notice) the business is archived: not entitled, so it leaves the
-- search and its page. Nothing is deleted; a member entering Booka brings it back.
-- Existing businesses start counting at this migration.

-- +goose Up
ALTER TABLE subscriptions
    ADD COLUMN last_member_access_at timestamptz NOT NULL DEFAULT now(),
    ADD COLUMN inactivity_notice_at  timestamptz,
    ADD COLUMN archived_at           timestamptz;
CREATE INDEX subscriptions_free_access_idx ON subscriptions (last_member_access_at)
    WHERE status = 'ACTIVE' AND plan_key = 'gratis';

-- +goose Down
DROP INDEX subscriptions_free_access_idx;
ALTER TABLE subscriptions
    DROP COLUMN archived_at,
    DROP COLUMN inactivity_notice_at,
    DROP COLUMN last_member_access_at;
