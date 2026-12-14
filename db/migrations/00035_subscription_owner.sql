-- Paid businesses without limit (phase 11B, decision of the user 2026-11-28, ADR-0023): an account
-- gets one demo and may own as many paid businesses as it wants, but it cannot create another
-- business while one of its businesses is still PENDING_PAYMENT. owner_id is the account that
-- created the business (the one whose pending payment blocks new ones).

-- +goose Up
ALTER TABLE subscriptions ADD COLUMN owner_id uuid;

UPDATE subscriptions s
SET owner_id = (
    SELECT m.user_id FROM memberships m
    WHERE m.business_id = s.business_id AND m.role = 'OWNER'
    ORDER BY m.status = 'ACTIVE' DESC, m.created_at
    LIMIT 1);

CREATE INDEX subscriptions_pending_owner_idx ON subscriptions (owner_id) WHERE status = 'PENDING_PAYMENT';

-- +goose Down
DROP INDEX subscriptions_pending_owner_idx;
ALTER TABLE subscriptions DROP COLUMN owner_id;
