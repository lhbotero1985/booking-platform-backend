-- The acquisition of businesses (task M3, ADR-0028): the channel of each business and the spend
-- per month, channel and currency, which give the CAC. Also the history the MRR series reads.

-- name: InsertAcquisition :exec
INSERT INTO business_acquisitions (business_id, channel, registered_at)
VALUES (@business_id, @channel, @registered_at)
ON CONFLICT (business_id) DO NOTHING;

-- name: UpsertSpend :one
-- One entry per month, channel and currency: recording it again replaces the amount and note.
INSERT INTO acquisition_spend (id, month, channel, currency, amount_minor, note, created_at, updated_at)
VALUES (@id, @month, @channel, @currency, @amount_minor, @note, @now, @now)
ON CONFLICT (month, channel, currency) DO UPDATE
SET amount_minor = EXCLUDED.amount_minor, note = EXCLUDED.note, updated_at = EXCLUDED.updated_at
RETURNING id, month, channel, currency::text AS currency, amount_minor, note, created_at, updated_at;

-- name: DeleteSpend :execrows
DELETE FROM acquisition_spend WHERE id = @id;

-- name: SpendBetween :many
-- The entries of the months from–to (first days, inclusive).
SELECT id, month, channel, currency::text AS currency, amount_minor, note, created_at, updated_at
FROM acquisition_spend
WHERE month >= sqlc.arg(from_month)::date AND month <= sqlc.arg(to_month)::date
ORDER BY month, channel, currency;

-- name: NewBusinessesByChannel :many
-- The businesses registered in the range per channel (UNKNOWN: created before 00039 or without
-- answering).
SELECT to_char(date_trunc(sqlc.arg(unit)::text, c.occurred_at AT TIME ZONE sqlc.arg(tz)::text), sqlc.arg(format)::text)::text AS period,
    coalesce(a.channel, 'UNKNOWN')::text AS channel, count(*)::bigint AS businesses
FROM subscription_status_changes c
LEFT JOIN business_acquisitions a ON a.business_id = c.business_id
WHERE c.from_status IS NULL AND c.occurred_at >= sqlc.arg(start_at)::timestamptz AND c.occurred_at < sqlc.arg(end_at)::timestamptz
GROUP BY 1, 2;

-- name: FirstPaymentsByChannel :many
-- The businesses whose first approved payment fell in the range, per currency of that payment
-- and channel of the business.
WITH firsts AS (
    SELECT DISTINCT ON (business_id) business_id, decided_at, currency
    FROM billing_ledger WHERE status = 'APPROVED'
    ORDER BY business_id, decided_at, payment_id
)
SELECT to_char(date_trunc(sqlc.arg(unit)::text, f.decided_at AT TIME ZONE sqlc.arg(tz)::text), sqlc.arg(format)::text)::text AS period,
    f.currency, coalesce(a.channel, 'UNKNOWN')::text AS channel, count(*)::bigint AS businesses
FROM firsts f
LEFT JOIN business_acquisitions a ON a.business_id = f.business_id
WHERE f.decided_at >= sqlc.arg(start_at)::timestamptz AND f.decided_at < sqlc.arg(end_at)::timestamptz
GROUP BY 1, 2, 3;

-- name: ApprovedLedgerBefore :many
-- The approved payments decided before an instant, per business in order (the MRR series).
SELECT business_id, decided_at, billing_period, price_minor, currency
FROM billing_ledger
WHERE status = 'APPROVED' AND decided_at < sqlc.arg(end_at)::timestamptz
ORDER BY business_id, decided_at, payment_id;

-- name: StatusChangesBefore :many
-- The changes of status before an instant, per business in order (the MRR series).
SELECT business_id, to_status, occurred_at
FROM subscription_status_changes
WHERE occurred_at < sqlc.arg(end_at)::timestamptz
ORDER BY business_id, occurred_at, id;
