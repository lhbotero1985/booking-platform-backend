-- Accounts their owner deactivated (ADR-0029, task T2, decisions of the user 2026-11-29): a pause
-- undone by signing in and confirming ("reactivate"). deactivated_at dates it: after 24 months
-- without coming back the account is deleted (task T4).

-- +goose Up
ALTER TABLE users ADD COLUMN deactivated_at timestamptz;
ALTER TABLE users DROP CONSTRAINT users_status_valid;
ALTER TABLE users ADD CONSTRAINT users_status_valid
    CHECK (status IN ('PENDING_VERIFICATION', 'ACTIVE', 'SUSPENDED', 'DEACTIVATED'));
ALTER TABLE users ADD CONSTRAINT users_deactivated_at CHECK ((status = 'DEACTIVATED') = (deactivated_at IS NOT NULL));

-- +goose Down
UPDATE users SET status = 'ACTIVE' WHERE status = 'DEACTIVATED';
ALTER TABLE users DROP CONSTRAINT users_deactivated_at;
ALTER TABLE users DROP CONSTRAINT users_status_valid;
ALTER TABLE users ADD CONSTRAINT users_status_valid
    CHECK (status IN ('PENDING_VERIFICATION', 'ACTIVE', 'SUSPENDED'));
ALTER TABLE users DROP COLUMN deactivated_at;
