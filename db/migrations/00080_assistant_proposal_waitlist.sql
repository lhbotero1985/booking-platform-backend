-- LE-5 (ADR-0044): el asistente de WhatsApp puede proponer anotar al cliente en la lista de
-- espera de un día lleno; solo el botón del cliente lo anota.
-- +goose Up
ALTER TABLE assistant_proposals
    ADD COLUMN waitlist_date date,
    ADD COLUMN waitlist_window text,
    DROP CONSTRAINT assistant_proposals_kind_valid,
    ADD CONSTRAINT assistant_proposals_kind_valid CHECK (kind IN ('BOOK', 'CANCEL', 'RESCHEDULE', 'WAITLIST')),
    ADD CONSTRAINT assistant_proposals_waitlist CHECK (kind <> 'WAITLIST' OR
        (service_id IS NOT NULL AND waitlist_date IS NOT NULL AND waitlist_window IN ('MORNING', 'AFTERNOON', 'EVENING', 'ALL_DAY'))),
    ADD CONSTRAINT assistant_proposals_waitlist_only CHECK (kind = 'WAITLIST' OR (waitlist_date IS NULL AND waitlist_window IS NULL));

-- +goose Down
DELETE FROM assistant_proposals WHERE kind = 'WAITLIST';
ALTER TABLE assistant_proposals
    DROP CONSTRAINT assistant_proposals_waitlist_only,
    DROP CONSTRAINT assistant_proposals_waitlist,
    DROP CONSTRAINT assistant_proposals_kind_valid,
    ADD CONSTRAINT assistant_proposals_kind_valid CHECK (kind IN ('BOOK', 'CANCEL', 'RESCHEDULE')),
    DROP COLUMN waitlist_window,
    DROP COLUMN waitlist_date;
