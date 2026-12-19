-- The assistant follows the plan of the business (phase PG, PG-B4, ADR-0042; caps approved by the
-- user on 2026-12-18). assistant_usage.messages counts the customer messages the assistant
-- answered in the month (a voice note one per started 30 seconds), against the plan's cap;
-- limit_notified_at claims the owners' email when the cap is reached (once a month).
-- assistant_contacts.limit_reply_at: the last time a customer got the booking link instead of an
-- answer, at most once a day.

-- +goose Up
ALTER TABLE assistant_usage
    ADD COLUMN messages          integer NOT NULL DEFAULT 0 CHECK (messages >= 0),
    ADD COLUMN limit_notified_at timestamptz;

ALTER TABLE assistant_contacts ADD COLUMN limit_reply_at timestamptz;

-- +goose Down
ALTER TABLE assistant_contacts DROP COLUMN limit_reply_at;
ALTER TABLE assistant_usage
    DROP COLUMN limit_notified_at,
    DROP COLUMN messages;
