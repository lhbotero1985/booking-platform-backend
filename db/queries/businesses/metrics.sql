-- The administrator's metrics of businesses (ADR-0027): what exists now.

-- name: BusinessesByStatus :many
SELECT status, count(*)::bigint AS businesses FROM businesses GROUP BY status;

-- name: BusinessesByType :many
-- Every type (active or not) with its businesses; a business counts in each of its types.
SELECT t.key, t.name, t.active, count(b.id)::bigint AS businesses
FROM business_types t
LEFT JOIN businesses b ON t.key = ANY(b.type_keys)
GROUP BY t.key, t.name, t.active, t.sort_order
ORDER BY t.sort_order, t.name;

-- name: ActiveBusinessCities :many
-- The city of every ACTIVE business (the public cities; entitlement and offering are filtered by
-- the application, as in the public search).
SELECT id, city_id FROM businesses WHERE status = 'ACTIVE' ORDER BY city_id, id;

-- name: BusinessesByCity :many
SELECT country_code::text AS country_code, city_id, count(*)::bigint AS businesses,
    count(*) FILTER (WHERE status = 'ACTIVE')::bigint AS active
FROM businesses
GROUP BY country_code, city_id
ORDER BY count(*) DESC, city_id;

-- The setup of the businesses (task M3, ADR-0028).

-- name: PendingSetups :many
SELECT id FROM businesses
WHERE setup_completed_at IS NULL AND latitude IS NOT NULL AND id > sqlc.arg(after)::uuid
ORDER BY id
LIMIT sqlc.arg(max_rows);

-- name: MarkSetupCompleted :execrows
-- Only the date of the setup: it is not a change of the business (updated_at stays).
UPDATE businesses SET setup_completed_at = sqlc.arg(at)::timestamptz
WHERE id = ANY(sqlc.arg(ids)::uuid[]) AND setup_completed_at IS NULL;

-- name: SetupCounts :one
SELECT count(*)::bigint AS total, count(*) FILTER (WHERE setup_completed_at IS NOT NULL)::bigint AS completed
FROM businesses;

-- name: SetupCompletedByPeriod :many
SELECT to_char(date_trunc(sqlc.arg(unit)::text, setup_completed_at AT TIME ZONE sqlc.arg(tz)::text), sqlc.arg(format)::text)::text AS period,
    count(*)::bigint AS completed,
    coalesce(sum(extract(epoch FROM setup_completed_at - created_at)), 0)::bigint AS seconds
FROM businesses
WHERE setup_completed_at >= sqlc.arg(start_at)::timestamptz AND setup_completed_at < sqlc.arg(end_at)::timestamptz
GROUP BY 1;

-- name: SetupCohortsByPeriod :many
-- The businesses registered in each period and how many of them have completed their setup.
SELECT to_char(date_trunc(sqlc.arg(unit)::text, created_at AT TIME ZONE sqlc.arg(tz)::text), sqlc.arg(format)::text)::text AS period,
    count(*)::bigint AS registered, count(*) FILTER (WHERE setup_completed_at IS NOT NULL)::bigint AS completed
FROM businesses
WHERE created_at >= sqlc.arg(start_at)::timestamptz AND created_at < sqlc.arg(end_at)::timestamptz
GROUP BY 1;
