-- The administrator's metrics of accounts (phase 12, ADR-0027).

-- name: UserCounts :one
-- Owners and professionals: accounts with an active membership of that role; without business:
-- the rest but the platform administrators (the customers of the app).
SELECT count(*)::bigint AS total,
    count(*) FILTER (WHERE EXISTS (
        SELECT 1 FROM memberships m WHERE m.user_id = u.id AND m.role = 'OWNER' AND m.status = 'ACTIVE'))::bigint AS owners,
    count(*) FILTER (WHERE EXISTS (
        SELECT 1 FROM memberships m WHERE m.user_id = u.id AND m.role = 'PROFESSIONAL' AND m.status = 'ACTIVE'))::bigint AS professionals,
    count(*) FILTER (WHERE NOT u.is_platform_admin AND NOT EXISTS (
        SELECT 1 FROM memberships m WHERE m.user_id = u.id AND m.status = 'ACTIVE'))::bigint AS without_business
FROM users u;

-- name: NewUsersByPeriod :many
SELECT to_char(date_trunc(sqlc.arg(unit)::text, created_at AT TIME ZONE sqlc.arg(tz)::text), sqlc.arg(format)::text)::text AS period, count(*)::bigint AS users
FROM users
WHERE created_at >= sqlc.arg(start_at)::timestamptz AND created_at < sqlc.arg(end_at)::timestamptz
GROUP BY 1;
