-- Prospecting (ADR-0045): businesses found on Google Places that could use Booka, seen only by the
-- platform administrator. These are platform data, not data of a business: no business_id.
-- prospects: one row per Google place (place_id); the details come from Place Details and are
-- scored by the application. prospect_notes: the administrator's notes. prospect_sweeps: each
-- search of the cities. prospect_usage: Place Details calls per month (the budget, D6).

-- +goose Up
CREATE TABLE prospects (
    id             uuid             PRIMARY KEY,
    place_id       text             NOT NULL,
    city           text             NOT NULL,
    category       text             NOT NULL,
    name           text             NOT NULL DEFAULT '',
    address        text             NOT NULL DEFAULT '',
    phone          text,
    website        text             NOT NULL DEFAULT '',
    website_kind   text             NOT NULL DEFAULT 'UNKNOWN',
    rating_x10     smallint         NOT NULL DEFAULT 0,
    ratings_count  integer          NOT NULL DEFAULT 0,
    has_hours      boolean          NOT NULL DEFAULT false,
    google_status  text             NOT NULL DEFAULT '',
    maps_url       text             NOT NULL DEFAULT '',
    primary_type   text             NOT NULL DEFAULT '',
    lat            double precision,
    lng            double precision,
    in_booka       boolean          NOT NULL DEFAULT false,
    score          smallint         NOT NULL DEFAULT 0,
    score_reasons  text[]           NOT NULL DEFAULT '{}',
    status         text             NOT NULL DEFAULT 'NEW',
    ai_use         text             NOT NULL DEFAULT 'UNKNOWN',
    first_seen_at  timestamptz      NOT NULL,
    last_seen_at   timestamptz      NOT NULL,
    details_at     timestamptz,
    updated_at     timestamptz      NOT NULL,
    updated_by     uuid             REFERENCES users (id) ON DELETE SET NULL,
    CONSTRAINT prospects_place_id_unique UNIQUE (place_id),
    CONSTRAINT prospects_place_id_length CHECK (char_length(place_id) BETWEEN 1 AND 300),
    CONSTRAINT prospects_city CHECK (city IN ('cali', 'jamundi', 'yumbo', 'palmira')),
    CONSTRAINT prospects_category CHECK (category IN ('barber', 'hair', 'beauty', 'nails', 'spa', 'aesthetics')),
    CONSTRAINT prospects_phone_e164 CHECK (phone IS NULL OR phone ~ '^\+[1-9][0-9]{6,14}$'),
    CONSTRAINT prospects_website_kind CHECK (website_kind IN ('UNKNOWN', 'NONE', 'SOCIAL', 'WHATSAPP', 'COMPETITOR', 'BOOKA', 'OWN')),
    CONSTRAINT prospects_rating CHECK (rating_x10 BETWEEN 0 AND 50),
    CONSTRAINT prospects_ratings_count CHECK (ratings_count >= 0),
    CONSTRAINT prospects_score CHECK (score BETWEEN 0 AND 100),
    CONSTRAINT prospects_status CHECK (status IN ('NEW', 'INTERESTING', 'CONTACTED', 'CUSTOMER', 'DISCARDED', 'DO_NOT_CONTACT')),
    CONSTRAINT prospects_ai_use CHECK (ai_use IN ('UNKNOWN', 'YES', 'NO'))
);
-- The list: detailed, open, not in Booka, by score.
CREATE INDEX prospects_list_idx ON prospects (score DESC, ratings_count DESC)
    WHERE details_at IS NOT NULL AND NOT in_booka AND google_status <> 'CLOSED_PERMANENTLY';
-- The places waiting for details, oldest first.
CREATE INDEX prospects_pending_idx ON prospects (first_seen_at) WHERE details_at IS NULL;

CREATE TABLE prospect_notes (
    id          uuid        PRIMARY KEY,
    prospect_id uuid        NOT NULL REFERENCES prospects (id) ON DELETE CASCADE,
    body        text        NOT NULL,
    author_id   uuid        REFERENCES users (id) ON DELETE SET NULL,
    created_at  timestamptz NOT NULL,
    CONSTRAINT prospect_notes_body_length CHECK (char_length(body) BETWEEN 1 AND 2000)
);
CREATE INDEX prospect_notes_prospect_idx ON prospect_notes (prospect_id, created_at);

CREATE TABLE prospect_sweeps (
    id           uuid        PRIMARY KEY,
    trigger      text        NOT NULL,
    status       text        NOT NULL,
    cities       text[]      NOT NULL,
    started_at   timestamptz NOT NULL,
    finished_at  timestamptz,
    started_by   uuid        REFERENCES users (id) ON DELETE SET NULL,
    search_calls integer     NOT NULL DEFAULT 0,
    detail_calls integer     NOT NULL DEFAULT 0,
    found        integer     NOT NULL DEFAULT 0,
    new_places   integer     NOT NULL DEFAULT 0,
    detailed     integer     NOT NULL DEFAULT 0,
    pending      integer     NOT NULL DEFAULT 0,
    cost_micros  bigint      NOT NULL DEFAULT 0,
    error        text        NOT NULL DEFAULT '',
    CONSTRAINT prospect_sweeps_trigger CHECK (trigger IN ('SCHEDULED', 'MANUAL')),
    CONSTRAINT prospect_sweeps_status CHECK (status IN ('RUNNING', 'DONE', 'FAILED')),
    CONSTRAINT prospect_sweeps_finished CHECK ((status = 'RUNNING') = (finished_at IS NULL))
);
-- One sweep at a time.
CREATE UNIQUE INDEX prospect_sweeps_one_running ON prospect_sweeps ((true)) WHERE status = 'RUNNING';
CREATE INDEX prospect_sweeps_started_idx ON prospect_sweeps (started_at DESC);

CREATE TABLE prospect_usage (
    month        date    PRIMARY KEY,
    detail_calls integer NOT NULL DEFAULT 0,
    CONSTRAINT prospect_usage_first_day CHECK (extract(day FROM month) = 1),
    CONSTRAINT prospect_usage_calls CHECK (detail_calls >= 0)
);

-- +goose Down
DROP TABLE prospect_usage;
DROP TABLE prospect_sweeps;
DROP TABLE prospect_notes;
DROP TABLE prospects;
