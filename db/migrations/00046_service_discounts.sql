-- Discounts on services (ADR-0032, decisions of the user 2026-11-30): the OWNER sets a percentage
-- off some services for the appointments whose local date falls in a period, optionally on some
-- weekdays. The price is fixed when booked: the appointment keeps its list price, the percentage
-- and the price paid. At most one discount per service and date: the exclusion constraint of
-- service_discount_services (period copied from its discount) rejects overlaps.

-- +goose Up
CREATE TABLE service_discounts (
    id          uuid        PRIMARY KEY,
    business_id uuid        NOT NULL REFERENCES businesses (id) ON DELETE CASCADE,
    name        text        NOT NULL,
    percent     smallint    NOT NULL,
    starts_on   date        NOT NULL,
    ends_on     date        NOT NULL,
    -- Bit n = weekday n (Sunday = 0); 127 = every day.
    weekdays    smallint    NOT NULL DEFAULT 127,
    ended_at    timestamptz,
    created_at  timestamptz NOT NULL,
    updated_at  timestamptz NOT NULL,
    CONSTRAINT service_discounts_business_id_unique UNIQUE (business_id, id),
    CONSTRAINT service_discounts_name_length CHECK (char_length(name) BETWEEN 2 AND 60),
    CONSTRAINT service_discounts_percent_range CHECK (percent BETWEEN 1 AND 90),
    CONSTRAINT service_discounts_period_valid CHECK (ends_on >= starts_on AND ends_on - starts_on <= 365),
    CONSTRAINT service_discounts_weekdays_valid CHECK (weekdays BETWEEN 1 AND 127)
);
CREATE INDEX service_discounts_business_idx ON service_discounts (business_id, starts_on DESC);

CREATE TABLE service_discount_services (
    business_id uuid      NOT NULL,
    discount_id uuid      NOT NULL,
    service_id  uuid      NOT NULL,
    -- Copies of the discount's [starts_on, ends_on] and ended_at IS NOT NULL, for the constraint.
    period      daterange NOT NULL,
    ended       boolean   NOT NULL DEFAULT false,
    PRIMARY KEY (discount_id, service_id),
    CONSTRAINT service_discount_services_discount_fk FOREIGN KEY (business_id, discount_id)
        REFERENCES service_discounts (business_id, id) ON DELETE CASCADE,
    CONSTRAINT service_discount_services_service_fk FOREIGN KEY (business_id, service_id)
        REFERENCES services (business_id, id) ON DELETE CASCADE,
    CONSTRAINT service_discount_services_no_overlap
        EXCLUDE USING gist (service_id WITH =, period WITH &&) WHERE (NOT ended)
);
CREATE INDEX service_discount_services_service_idx ON service_discount_services (business_id, service_id);

-- The price of an appointment: list_price_minor before the discount, discount_percent (0 without
-- one) and price_minor, what the customer pays. Existing appointments had no discount.
ALTER TABLE appointments
    ADD COLUMN list_price_minor bigint,
    ADD COLUMN discount_percent smallint NOT NULL DEFAULT 0;
UPDATE appointments SET list_price_minor = price_minor;
ALTER TABLE appointments
    ALTER COLUMN list_price_minor SET NOT NULL,
    ADD CONSTRAINT appointments_discount_valid CHECK (
        discount_percent BETWEEN 0 AND 90 AND list_price_minor >= price_minor
        AND (discount_percent > 0 OR list_price_minor = price_minor));

-- +goose Down
ALTER TABLE appointments
    DROP CONSTRAINT appointments_discount_valid,
    DROP COLUMN discount_percent,
    DROP COLUMN list_price_minor;
DROP TABLE service_discount_services;
DROP TABLE service_discounts;
