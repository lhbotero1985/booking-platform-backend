-- name: ListAppVersions :many
SELECT app, platform, min_version, latest_version, store_url, updated_at, updated_by
FROM app_versions
ORDER BY app, platform;

-- name: AppVersionForUpdate :one
-- Locks the row so concurrent changes of the same app and platform apply one after the other.
SELECT app, platform, min_version, latest_version, store_url, updated_at, updated_by
FROM app_versions
WHERE app = $1 AND platform = $2
FOR UPDATE;

-- name: UpsertAppVersion :exec
INSERT INTO app_versions (app, platform, min_version, latest_version, store_url, updated_at, updated_by)
VALUES ($1, $2, $3, $4, $5, $6, $7)
ON CONFLICT (app, platform) DO UPDATE
SET min_version = EXCLUDED.min_version,
    latest_version = EXCLUDED.latest_version,
    store_url = EXCLUDED.store_url,
    updated_at = EXCLUDED.updated_at,
    updated_by = EXCLUDED.updated_by;
