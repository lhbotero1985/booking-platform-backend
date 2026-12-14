-- Addresses of an account (ADR-0030, decisions of the user 2026-11-29): a customer keeps up to 10
-- (one HOME, one WORK, any OTHER) and searches businesses near one of them. Personal data owned by
-- the identity module: deleted with the account, never shown to businesses nor logged. The
-- coordinates are the pin the customer confirms on the map; the place id is Google's.

-- +goose Up
CREATE TABLE customer_addresses (
    id           uuid             PRIMARY KEY,
    user_id      uuid             NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    kind         text             NOT NULL,
    label        text             NOT NULL DEFAULT '',
    address_line text             NOT NULL,
    details      text             NOT NULL DEFAULT '',
    latitude     double precision NOT NULL,
    longitude    double precision NOT NULL,
    -- Derived from latitude/longitude, like businesses.location.
    location     geography(Point, 4326) GENERATED ALWAYS AS (
        ST_SetSRID(ST_MakePoint(longitude, latitude), 4326)::geography) STORED,
    place_id     text,
    is_default   boolean          NOT NULL DEFAULT false,
    created_at   timestamptz      NOT NULL,
    updated_at   timestamptz      NOT NULL,
    CONSTRAINT customer_addresses_kind_valid CHECK (kind IN ('HOME', 'WORK', 'OTHER')),
    -- OTHER needs its own name; HOME and WORK have none.
    CONSTRAINT customer_addresses_label_valid CHECK (
        (kind = 'OTHER' AND char_length(label) BETWEEN 1 AND 40) OR (kind <> 'OTHER' AND label = '')),
    CONSTRAINT customer_addresses_line_length CHECK (char_length(address_line) BETWEEN 1 AND 200),
    CONSTRAINT customer_addresses_details_length CHECK (char_length(details) <= 100),
    CONSTRAINT customer_addresses_coordinates CHECK (latitude BETWEEN -90 AND 90 AND longitude BETWEEN -180 AND 180),
    CONSTRAINT customer_addresses_place_id_length CHECK (place_id IS NULL OR char_length(place_id) BETWEEN 1 AND 255)
);
CREATE INDEX customer_addresses_user_idx ON customer_addresses (user_id, created_at);
-- One default, one HOME and one WORK per account.
CREATE UNIQUE INDEX customer_addresses_one_default ON customer_addresses (user_id) WHERE is_default;
CREATE UNIQUE INDEX customer_addresses_one_home ON customer_addresses (user_id) WHERE kind = 'HOME';
CREATE UNIQUE INDEX customer_addresses_one_work ON customer_addresses (user_id) WHERE kind = 'WORK';

-- +goose Down
DROP TABLE customer_addresses;
