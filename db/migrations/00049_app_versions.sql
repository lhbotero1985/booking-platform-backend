-- +goose Up
-- G-17: minimum and latest version of each mobile app per platform. A request from an app below
-- the minimum gets 426 UPGRADE_REQUIRED (the app shows the "update" screen with store_url).
-- Without a row for an app and platform nothing is blocked, so the table starts empty.
CREATE TABLE app_versions (
    app            text        NOT NULL,
    platform       text        NOT NULL,
    min_version    text        NOT NULL,
    latest_version text        NOT NULL,
    store_url      text        NOT NULL,
    updated_at     timestamptz NOT NULL,
    -- The administrator who made the last change (accounts are anonymized, never deleted).
    updated_by     uuid,
    PRIMARY KEY (app, platform),
    CONSTRAINT app_versions_app_valid CHECK (app IN ('customer', 'specialist')),
    CONSTRAINT app_versions_platform_valid CHECK (platform IN ('android', 'ios')),
    CONSTRAINT app_versions_min_format CHECK (min_version ~ '^(0|[1-9][0-9]{0,3})\.(0|[1-9][0-9]{0,3})\.(0|[1-9][0-9]{0,3})$'),
    CONSTRAINT app_versions_latest_format CHECK (latest_version ~ '^(0|[1-9][0-9]{0,3})\.(0|[1-9][0-9]{0,3})\.(0|[1-9][0-9]{0,3})$'),
    -- Compared numerically (1.10.0 > 1.9.0), not as text.
    CONSTRAINT app_versions_min_not_above_latest CHECK (
        string_to_array(min_version, '.')::int[] <= string_to_array(latest_version, '.')::int[]),
    CONSTRAINT app_versions_store_url_https CHECK (store_url ~ '^https://' AND length(store_url) <= 500)
);

-- +goose Down
DROP TABLE app_versions;
