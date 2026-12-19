-- Booka Gratis caps the online appointments of a month (phase PG, PG-B2, ADR-0042): the booking
-- counts the business's appointments created from the app or the assistant (not the staff's) since
-- the start of the business's month, under a per-business lock. This index serves that count.

-- +goose Up
CREATE INDEX appointments_online_created_idx ON appointments (business_id, created_at) WHERE created_via <> 'STAFF';

-- +goose Down
DROP INDEX appointments_online_created_idx;
