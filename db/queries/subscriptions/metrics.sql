-- The administrator's metrics (ADR-0027): the history that survives the purge
-- (billing_ledger, subscription_status_changes) and the aggregates over it. Periods are labeled
-- in the calendar of the query (unit and format of period.Range).

-- name: InsertLedgerEntry :exec
-- A decided payment; deciding it again (a retried webhook) inserts nothing.
INSERT INTO billing_ledger (payment_id, business_id, kind, plan_key, billing_period, price_minor, credit_applied_minor,
    amount_minor, currency, status, decided_at)
VALUES (@payment_id, @business_id, @kind, @plan_key, @billing_period, @price_minor, @credit_applied_minor,
    @amount_minor, @currency, @status, @decided_at)
ON CONFLICT (payment_id) DO NOTHING;

-- name: InsertStatusChange :exec
INSERT INTO subscription_status_changes (id, business_id, from_status, to_status, occurred_at)
VALUES (@id, @business_id, @from_status, @to_status, @occurred_at);

-- name: AllSubscriptions :many
SELECT business_id, status, trial_ends_at, expired_at, plan_key, trial_owner_id, billing_period, period_start,
    period_end, period_amount_minor, credit_minor, payment_token, payment_method_label, renewal_failures, next_charge_at,
    trial_notice_at, deletion_notice_at, cancel_at_period_end, created_at, updated_at, owner_id,
    last_member_access_at, inactivity_notice_at, archived_at
FROM subscriptions;

-- name: LedgerByPeriod :many
SELECT to_char(date_trunc(sqlc.arg(unit)::text, decided_at AT TIME ZONE sqlc.arg(tz)::text), sqlc.arg(format)::text)::text AS period,
    currency, kind, status, count(*)::bigint AS payments, coalesce(sum(amount_minor), 0)::bigint AS amount_minor
FROM billing_ledger
WHERE decided_at >= sqlc.arg(start_at)::timestamptz AND decided_at < sqlc.arg(end_at)::timestamptz
GROUP BY 1, currency, kind, status;

-- name: RevenueByPlan :many
SELECT currency, plan_key, billing_period, count(*)::bigint AS payments, coalesce(sum(amount_minor), 0)::bigint AS amount_minor
FROM billing_ledger
WHERE status = 'APPROVED' AND decided_at >= sqlc.arg(start_at)::timestamptz AND decided_at < sqlc.arg(end_at)::timestamptz
GROUP BY currency, plan_key, billing_period;

-- name: StatusChangesByPeriod :many
SELECT to_char(date_trunc(sqlc.arg(unit)::text, occurred_at AT TIME ZONE sqlc.arg(tz)::text), sqlc.arg(format)::text)::text AS period,
    coalesce(from_status, '')::text AS from_status, to_status, count(*)::bigint AS changes
FROM subscription_status_changes
WHERE occurred_at >= sqlc.arg(start_at)::timestamptz AND occurred_at < sqlc.arg(end_at)::timestamptz
GROUP BY 1, from_status, to_status;

-- name: FirstPaymentsByPeriod :many
-- Businesses whose first approved payment fell in the range (they became paying customers).
WITH firsts AS (
    SELECT business_id, min(decided_at) AS first_at FROM billing_ledger WHERE status = 'APPROVED' GROUP BY business_id
)
SELECT to_char(date_trunc(sqlc.arg(unit)::text, first_at AT TIME ZONE sqlc.arg(tz)::text), sqlc.arg(format)::text)::text AS period,
    count(*)::bigint AS businesses
FROM firsts
WHERE first_at >= sqlc.arg(start_at)::timestamptz AND first_at < sqlc.arg(end_at)::timestamptz
GROUP BY 1;

-- name: TrialCohortsByPeriod :many
-- The demos started in the range and how many of those businesses ever paid.
WITH trials AS (
    SELECT business_id, min(occurred_at) AS started_at FROM subscription_status_changes
    WHERE from_status IS NULL AND to_status = 'TRIALING' GROUP BY business_id
)
SELECT to_char(date_trunc(sqlc.arg(unit)::text, t.started_at AT TIME ZONE sqlc.arg(tz)::text), sqlc.arg(format)::text)::text AS period,
    count(*)::bigint AS trials,
    count(*) FILTER (WHERE EXISTS (
        SELECT 1 FROM billing_ledger l WHERE l.business_id = t.business_id AND l.status = 'APPROVED'))::bigint AS converted
FROM trials t
WHERE t.started_at >= sqlc.arg(start_at)::timestamptz AND t.started_at < sqlc.arg(end_at)::timestamptz
GROUP BY 1;

-- name: PayingAt :one
-- Businesses whose subscription was ACTIVE or PAST_DUE at an instant (the base of the churn rate).
SELECT count(*)::bigint FROM (
    SELECT DISTINCT ON (business_id) to_status FROM subscription_status_changes
    WHERE occurred_at < sqlc.arg(at)::timestamptz
    ORDER BY business_id, occurred_at DESC, id DESC
) last
WHERE to_status IN ('ACTIVE', 'PAST_DUE');
