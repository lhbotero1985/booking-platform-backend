-- The administrator's metrics of professionals (phase 12, ADR-0027).

-- name: ProfessionalCounts :one
SELECT count(*)::bigint AS total, count(*) FILTER (WHERE status = 'ACTIVE')::bigint AS active FROM professionals;

-- name: NewProfessionalsByPeriod :many
SELECT to_char(date_trunc(sqlc.arg(unit)::text, created_at AT TIME ZONE sqlc.arg(tz)::text), sqlc.arg(format)::text)::text AS period, count(*)::bigint AS professionals
FROM professionals
WHERE created_at >= sqlc.arg(start_at)::timestamptz AND created_at < sqlc.arg(end_at)::timestamptz
GROUP BY 1;
