-- Accounts deactivated for 24 months (ADR-0029, task T4, decision F): the hourly job finds them by
-- deactivated_at, warns them and starts their 30 days before the deletion (PENDING_DELETION).

-- +goose Up
CREATE INDEX users_deactivated_idx ON users (deactivated_at) WHERE status = 'DEACTIVATED';

-- +goose Down
DROP INDEX users_deactivated_idx;
