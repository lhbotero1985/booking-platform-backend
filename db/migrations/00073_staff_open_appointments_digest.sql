-- Daily notice of the appointments left open (FID-2, ADR-0043, P80): at 20:00 in the business's
-- time zone each professional (or the owners, when the professional has no account) gets one
-- email with the appointments of that day that already ended and were neither completed nor
-- marked as no-show. staff_digests records each one sent: at most one per professional and day.

-- +goose Up
CREATE TABLE staff_digests (
    business_id     uuid        NOT NULL,
    professional_id uuid        NOT NULL,
    local_date      date        NOT NULL,
    appointments    integer     NOT NULL,
    sent_at         timestamptz NOT NULL,
    PRIMARY KEY (business_id, professional_id, local_date),
    CONSTRAINT staff_digests_professional_fk FOREIGN KEY (business_id, professional_id)
        REFERENCES professionals (business_id, id) ON DELETE CASCADE,
    CONSTRAINT staff_digests_appointments_valid CHECK (appointments > 0)
);

-- The hourly search of the open appointments that already ended.
CREATE INDEX appointments_open_end_idx ON appointments (end_at)
    WHERE status IN ('PENDING_CONFIRMATION', 'CONFIRMED', 'IN_PROGRESS');

-- +goose Down
DROP INDEX appointments_open_end_idx;
DROP TABLE staff_digests;
