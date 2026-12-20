-- Waitlist (LE-1, ADR-0044). waitlist_entries: a customer waits for a free time of a service on a
-- local day of the business, with a professional or any of those who do the service, in a part of
-- the day (window_start_at/window_end_at: the same part in UTC). A customer who joined is an
-- account (user_id); one the staff added is a customer of the business (customer_id); both may
-- be set. ACTIVE until it is BOOKED (an appointment of the service in the window), EXPIRED (the day
-- ended) or CANCELLED (customer or staff). waitlist_offers: each free time offered to an entry
-- (LE-2), at most once per entry, professional and start; the notices of an offer are in
-- notification_messages (LE-3).

-- +goose Up
CREATE TABLE waitlist_entries (
    id              uuid        PRIMARY KEY,
    business_id     uuid        NOT NULL REFERENCES businesses (id) ON DELETE CASCADE,
    user_id         uuid        REFERENCES users (id) ON DELETE CASCADE,
    customer_id     uuid,
    service_id      uuid        NOT NULL,
    professional_id uuid,
    local_date      date        NOT NULL,
    time_window     text        NOT NULL,
    window_start_at timestamptz NOT NULL,
    window_end_at   timestamptz NOT NULL,
    status          text        NOT NULL,
    source          text        NOT NULL,
    created_by      uuid        REFERENCES users (id) ON DELETE SET NULL,
    appointment_id  uuid,
    created_at      timestamptz NOT NULL,
    updated_at      timestamptz NOT NULL,
    closed_at       timestamptz,
    CONSTRAINT waitlist_entries_business_id_unique UNIQUE (business_id, id),
    CONSTRAINT waitlist_entries_customer_fk FOREIGN KEY (business_id, customer_id)
        REFERENCES customers (business_id, id) ON DELETE CASCADE,
    CONSTRAINT waitlist_entries_service_fk FOREIGN KEY (business_id, service_id)
        REFERENCES services (business_id, id) ON DELETE CASCADE,
    CONSTRAINT waitlist_entries_professional_fk FOREIGN KEY (business_id, professional_id)
        REFERENCES professionals (business_id, id) ON DELETE CASCADE,
    CONSTRAINT waitlist_entries_appointment_fk FOREIGN KEY (business_id, appointment_id)
        REFERENCES appointments (business_id, id) ON DELETE SET NULL (appointment_id),
    CONSTRAINT waitlist_entries_who CHECK (user_id IS NOT NULL OR customer_id IS NOT NULL),
    CONSTRAINT waitlist_entries_window_valid CHECK (time_window IN ('MORNING', 'AFTERNOON', 'EVENING', 'ALL_DAY')),
    CONSTRAINT waitlist_entries_range_valid CHECK (window_end_at > window_start_at),
    CONSTRAINT waitlist_entries_source_valid CHECK (source IN ('CUSTOMER', 'STAFF', 'ASSISTANT')),
    CONSTRAINT waitlist_entries_status_valid CHECK (
        (status = 'ACTIVE' AND closed_at IS NULL)
        OR (status IN ('BOOKED', 'EXPIRED', 'CANCELLED') AND closed_at IS NOT NULL))
);
CREATE INDEX waitlist_entries_active_idx ON waitlist_entries (business_id, local_date, created_at)
    WHERE status = 'ACTIVE';
CREATE INDEX waitlist_entries_user_idx ON waitlist_entries (user_id, created_at DESC) WHERE user_id IS NOT NULL;
CREATE INDEX waitlist_entries_customer_idx ON waitlist_entries (business_id, customer_id) WHERE customer_id IS NOT NULL;
CREATE INDEX waitlist_entries_closed_idx ON waitlist_entries (closed_at) WHERE closed_at IS NOT NULL;

CREATE TABLE waitlist_offers (
    id              uuid        PRIMARY KEY,
    business_id     uuid        NOT NULL,
    entry_id        uuid        NOT NULL,
    professional_id uuid        NOT NULL,
    start_at        timestamptz NOT NULL,
    created_at      timestamptz NOT NULL,
    CONSTRAINT waitlist_offers_business_id_unique UNIQUE (business_id, id),
    CONSTRAINT waitlist_offers_entry_fk FOREIGN KEY (business_id, entry_id)
        REFERENCES waitlist_entries (business_id, id) ON DELETE CASCADE,
    CONSTRAINT waitlist_offers_once UNIQUE (entry_id, professional_id, start_at)
);
CREATE INDEX waitlist_offers_business_idx ON waitlist_offers (business_id, created_at);

-- +goose Down
DROP TABLE waitlist_offers;
DROP TABLE waitlist_entries;
