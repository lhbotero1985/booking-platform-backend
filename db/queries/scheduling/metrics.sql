-- The administrator's metrics of the activity (ADR-0027): appointments by the day they
-- take place, customers and reviews, across every business.

-- name: AppointmentsByPeriod :many
SELECT to_char(date_trunc(sqlc.arg(unit)::text, start_at AT TIME ZONE sqlc.arg(tz)::text), sqlc.arg(format)::text)::text AS period, status, count(*)::bigint AS appointments
FROM appointments
WHERE start_at >= sqlc.arg(start_at)::timestamptz AND start_at < sqlc.arg(end_at)::timestamptz
GROUP BY 1, status;

-- name: TopBusinessesByAppointments :many
-- The businesses with the most appointments (not canceled) in the range.
SELECT business_id, count(*) FILTER (WHERE status <> 'CANCELLED')::bigint AS appointments,
    count(*) FILTER (WHERE status = 'COMPLETED')::bigint AS completed
FROM appointments
WHERE start_at >= sqlc.arg(start_at)::timestamptz AND start_at < sqlc.arg(end_at)::timestamptz
GROUP BY business_id
HAVING count(*) FILTER (WHERE status <> 'CANCELLED') > 0
ORDER BY 2 DESC, 3 DESC, business_id
LIMIT sqlc.arg(max_rows);

-- name: CustomerTotal :one
SELECT count(*)::bigint FROM customers;

-- name: NewCustomersByPeriod :many
SELECT to_char(date_trunc(sqlc.arg(unit)::text, created_at AT TIME ZONE sqlc.arg(tz)::text), sqlc.arg(format)::text)::text AS period, count(*)::bigint AS customers
FROM customers
WHERE created_at >= sqlc.arg(start_at)::timestamptz AND created_at < sqlc.arg(end_at)::timestamptz
GROUP BY 1;

-- name: ReviewsByPeriod :many
-- Visible reviews (not hidden by the administrator).
SELECT to_char(date_trunc(sqlc.arg(unit)::text, created_at AT TIME ZONE sqlc.arg(tz)::text), sqlc.arg(format)::text)::text AS period, count(*)::bigint AS reviews,
    coalesce(sum(business_rating), 0)::bigint AS business_rating_sum,
    coalesce(sum(professional_rating), 0)::bigint AS professional_rating_sum
FROM appointment_reviews
WHERE hidden_at IS NULL AND created_at >= sqlc.arg(start_at)::timestamptz AND created_at < sqlc.arg(end_at)::timestamptz
GROUP BY 1;

-- name: BookedByPeriod :many
-- Appointments by the day they were booked (task M3), not canceled.
SELECT to_char(date_trunc(sqlc.arg(unit)::text, created_at AT TIME ZONE sqlc.arg(tz)::text), sqlc.arg(format)::text)::text AS period, count(*)::bigint AS appointments
FROM appointments
WHERE status <> 'CANCELLED' AND created_at >= sqlc.arg(start_at)::timestamptz AND created_at < sqlc.arg(end_at)::timestamptz
GROUP BY 1;

-- name: FirstBookingsInRange :many
-- The businesses whose first real booking (the first appointment booked that was not canceled,
-- by the customer or by the business) was booked in the range (task M3).
WITH firsts AS (
    SELECT business_id, min(created_at) AS first_at FROM appointments WHERE status <> 'CANCELLED' GROUP BY business_id
)
SELECT business_id, first_at::timestamptz AS first_at FROM firsts
WHERE first_at >= sqlc.arg(start_at)::timestamptz AND first_at < sqlc.arg(end_at)::timestamptz;

-- name: BusinessesWithBookings :one
SELECT count(DISTINCT business_id)::bigint FROM appointments WHERE status <> 'CANCELLED';
