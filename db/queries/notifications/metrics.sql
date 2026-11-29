-- The administrator's metrics of the messages of the appointments (phase 12, ADR-0027), by the
-- day they were planned, channel and status.

-- name: MessagesByPeriod :many
SELECT to_char(date_trunc(sqlc.arg(unit)::text, created_at AT TIME ZONE sqlc.arg(tz)::text), sqlc.arg(format)::text)::text AS period, channel, status, count(*)::bigint AS messages
FROM notification_messages
WHERE created_at >= sqlc.arg(start_at)::timestamptz AND created_at < sqlc.arg(end_at)::timestamptz
GROUP BY 1, channel, status;
