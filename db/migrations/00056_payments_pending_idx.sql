-- ADR-0036: the reconciliation of Wompi payments reads the PENDING payments of a gateway by age.

-- +goose Up
CREATE INDEX payments_pending_idx ON payments (gateway, created_at) WHERE status = 'PENDING';

-- +goose Down
DROP INDEX payments_pending_idx;
