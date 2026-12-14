-- The indicators of the task M3 (ADR-0028, decisions of the user 2026-11-29):
-- * businesses.setup_completed_at: when the business was first ready to take bookings (an ACTIVE
--   service performed by a bookable professional with working hours, and its coordinates). The
--   worker stamps it hourly; it never goes back to NULL.
-- * business_acquisitions: the channel through which each business arrived ("how did you hear
--   about us?"), and acquisition_spend: what the platform spent per month, channel and currency.
--   Together they give the CAC per channel. Owned by the subscriptions module, like the history
--   of 00037: no foreign key to businesses (they survive the purge) and no personal data.

-- +goose Up
ALTER TABLE businesses ADD COLUMN setup_completed_at timestamptz;
CREATE INDEX businesses_setup_completed_idx ON businesses (setup_completed_at) WHERE setup_completed_at IS NOT NULL;

-- The businesses already ready: approximately when the last piece appeared (the creation of the
-- business, of the service or of the professional; the working hours and the coordinates carry no
-- date). The membership of the professional is checked by the worker from now on.
WITH ready AS (
    SELECT b.id, greatest(b.created_at, min(greatest(s.created_at, p.created_at))) AS at
    FROM businesses b
    JOIN service_professionals sp ON sp.business_id = b.id
    JOIN services s ON s.business_id = sp.business_id AND s.id = sp.service_id AND s.status = 'ACTIVE'
    JOIN professionals p ON p.business_id = sp.business_id AND p.id = sp.professional_id AND p.status = 'ACTIVE'
    WHERE b.latitude IS NOT NULL
      AND EXISTS (SELECT 1 FROM professional_working_hours h WHERE h.business_id = p.business_id AND h.professional_id = p.id)
    GROUP BY b.id, b.created_at
)
UPDATE businesses b SET setup_completed_at = ready.at FROM ready WHERE b.id = ready.id;

CREATE TABLE business_acquisitions (
    business_id   uuid        PRIMARY KEY,
    channel       text        NOT NULL,
    registered_at timestamptz NOT NULL,
    CONSTRAINT business_acquisitions_channel_valid CHECK (channel IN
        ('INSTAGRAM', 'FACEBOOK', 'TIKTOK', 'GOOGLE', 'WHATSAPP', 'REFERRAL', 'EVENT', 'OTHER', 'UNKNOWN'))
);

CREATE TABLE acquisition_spend (
    id           uuid        PRIMARY KEY,
    month        date        NOT NULL,
    channel      text        NOT NULL,
    currency     char(3)     NOT NULL,
    amount_minor bigint      NOT NULL,
    note         text        NOT NULL DEFAULT '',
    created_at   timestamptz NOT NULL,
    updated_at   timestamptz NOT NULL,
    CONSTRAINT acquisition_spend_unique UNIQUE (month, channel, currency),
    CONSTRAINT acquisition_spend_month_valid CHECK (extract(day FROM month) = 1),
    CONSTRAINT acquisition_spend_channel_valid CHECK (channel IN
        ('INSTAGRAM', 'FACEBOOK', 'TIKTOK', 'GOOGLE', 'WHATSAPP', 'REFERRAL', 'EVENT', 'OTHER')),
    CONSTRAINT acquisition_spend_currency_valid CHECK (currency ~ '^[A-Z]{3}$'),
    CONSTRAINT acquisition_spend_amount_valid CHECK (amount_minor BETWEEN 0 AND 100000000000000),
    CONSTRAINT acquisition_spend_note_length CHECK (char_length(note) <= 200)
);

-- +goose Down
DROP TABLE acquisition_spend;
DROP TABLE business_acquisitions;
DROP INDEX businesses_setup_completed_idx;
ALTER TABLE businesses DROP COLUMN setup_completed_at;
