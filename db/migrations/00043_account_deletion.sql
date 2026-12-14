-- Accounts their owner deletes (ADR-0029, task T3, decisions of the user 2026-11-29): 30 days to
-- come back (PENDING_DELETION, signing in and reactivating), then the account is anonymized
-- (DELETED): no name, email, phone nor password; the businesses' history stays without them.

-- +goose Up
ALTER TABLE users ADD COLUMN deletion_requested_at timestamptz;
ALTER TABLE users DROP CONSTRAINT users_status_valid;
ALTER TABLE users ADD CONSTRAINT users_status_valid
    CHECK (status IN ('PENDING_VERIFICATION', 'ACTIVE', 'SUSPENDED', 'DEACTIVATED', 'PENDING_DELETION', 'DELETED'));
ALTER TABLE users ADD CONSTRAINT users_deletion_requested_at
    CHECK ((status = 'PENDING_DELETION') = (deletion_requested_at IS NOT NULL));
-- The anonymization job looks for the requests older than 30 days.
CREATE INDEX users_deletion_requested_idx ON users (deletion_requested_at) WHERE status = 'PENDING_DELETION';

-- +goose Down
UPDATE users SET status = 'ACTIVE', deletion_requested_at = NULL WHERE status = 'PENDING_DELETION';
DROP INDEX users_deletion_requested_idx;
ALTER TABLE users DROP CONSTRAINT users_deletion_requested_at;
ALTER TABLE users DROP CONSTRAINT users_status_valid;
ALTER TABLE users ADD CONSTRAINT users_status_valid
    CHECK (status IN ('PENDING_VERIFICATION', 'ACTIVE', 'SUSPENDED', 'DEACTIVATED', 'DELETED'));
ALTER TABLE users DROP COLUMN deletion_requested_at;
