-- Cancel the automatic renewal (phase 11B, P-15 of the frontend, ADR-0026): the owner may stop
-- the renewal; the plan stays until the end of the paid period and then expires (with the usual
-- notices and the 30-day retention). Removing the card cancels it too.

-- +goose Up
ALTER TABLE subscriptions ADD COLUMN cancel_at_period_end boolean NOT NULL DEFAULT false;

-- +goose Down
ALTER TABLE subscriptions DROP COLUMN cancel_at_period_end;
