-- Business inactivated by its owner (ADR-0029, task T1, decisions of the user 2026-11-29): a pause
-- the owner undoes while the business has a paid period or a valid demo. Hidden and not bookable,
-- like SUSPENDED (which only the administrator sets). Its subscription is not renewed; unpaid, the
-- retention of ADR-0025 deletes it.

-- +goose Up
ALTER TABLE businesses DROP CONSTRAINT businesses_status_valid;
ALTER TABLE businesses ADD CONSTRAINT businesses_status_valid
    CHECK (status IN ('PENDING_REVIEW', 'ACTIVE', 'SUSPENDED', 'INACTIVE'));

-- +goose Down
UPDATE businesses SET status = 'SUSPENDED' WHERE status = 'INACTIVE';
ALTER TABLE businesses DROP CONSTRAINT businesses_status_valid;
ALTER TABLE businesses ADD CONSTRAINT businesses_status_valid
    CHECK (status IN ('PENDING_REVIEW', 'ACTIVE', 'SUSPENDED'));
