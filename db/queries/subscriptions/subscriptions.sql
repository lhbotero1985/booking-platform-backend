-- Subscriptions module (T4.3b, ADR-0018). One row per business.

-- name: InsertSubscription :exec
INSERT INTO subscriptions (business_id, status, trial_ends_at, expired_at, plan_key, trial_owner_id, owner_id, created_at, updated_at,
    last_member_access_at)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $8, $8);

-- name: SubscriptionByBusiness :one
SELECT business_id, status, trial_ends_at, expired_at, plan_key, trial_owner_id, billing_period, period_start,
    period_end, period_amount_minor, credit_minor, payment_token, payment_method_label, renewal_failures, next_charge_at,
    trial_notice_at, deletion_notice_at, cancel_at_period_end, created_at, updated_at, owner_id,
    last_member_access_at, inactivity_notice_at, archived_at
FROM subscriptions
WHERE business_id = $1;

-- name: SubscriptionByBusinessForUpdate :one
SELECT business_id, status, trial_ends_at, expired_at, plan_key, trial_owner_id, billing_period, period_start,
    period_end, period_amount_minor, credit_minor, payment_token, payment_method_label, renewal_failures, next_charge_at,
    trial_notice_at, deletion_notice_at, cancel_at_period_end, created_at, updated_at, owner_id,
    last_member_access_at, inactivity_notice_at, archived_at
FROM subscriptions
WHERE business_id = $1
FOR UPDATE;

-- name: UpdateSubscription :one
-- Returns the status and plan before the update (the history of the metrics, ADR-0027); no row
-- if the subscription does not exist.
WITH prev AS (SELECT p.business_id, p.status, p.plan_key FROM subscriptions p WHERE p.business_id = @business_id FOR UPDATE)
UPDATE subscriptions
SET status = @status, trial_ends_at = @trial_ends_at, expired_at = @expired_at, plan_key = @plan_key,
    billing_period = @billing_period, period_start = @period_start, period_end = @period_end,
    period_amount_minor = @period_amount_minor, credit_minor = @credit_minor, payment_token = @payment_token,
    payment_method_label = @payment_method_label, renewal_failures = @renewal_failures,
    next_charge_at = @next_charge_at, trial_notice_at = @trial_notice_at, deletion_notice_at = @deletion_notice_at,
    cancel_at_period_end = @cancel_at_period_end,
    updated_at = @updated_at
FROM prev
WHERE subscriptions.business_id = prev.business_id
RETURNING prev.status AS previous_status, prev.plan_key AS previous_plan_key;

-- name: ExpireDueTrials :many
-- Batch for the hourly job; SKIP LOCKED lets two workers run without blocking each other. Phase
-- PG (PG-B3): an ended demo goes down to Booka Gratis (domain.DowngradeToFree), not EXPIRED.
UPDATE subscriptions s
SET status = 'ACTIVE', plan_key = 'gratis', trial_ends_at = NULL, expired_at = NULL, trial_notice_at = NULL,
    deletion_notice_at = NULL, updated_at = sqlc.arg(now)::timestamptz
WHERE s.business_id IN (
    SELECT business_id FROM subscriptions
    WHERE status = 'TRIALING' AND trial_ends_at <= sqlc.arg(now)::timestamptz
    ORDER BY trial_ends_at
    LIMIT sqlc.arg(max_rows)
    FOR UPDATE SKIP LOCKED)
RETURNING s.business_id;

-- name: SubscriptionsOf :many
SELECT business_id, status, trial_ends_at, expired_at, plan_key, trial_owner_id, billing_period, period_start,
    period_end, period_amount_minor, credit_minor, payment_token, payment_method_label, renewal_failures, next_charge_at,
    trial_notice_at, deletion_notice_at, cancel_at_period_end, created_at, updated_at, owner_id,
    last_member_access_at, inactivity_notice_at, archived_at
FROM subscriptions
WHERE business_id = ANY(sqlc.arg(business_ids)::uuid[]);

-- One demo per account (ADR-0023).

-- name: LockOwnerTrial :exec
-- Serializes the creations of one account's businesses (transaction-scoped advisory lock).
SELECT pg_advisory_xact_lock(hashtextextended('subscriptions.trial:' || sqlc.arg(owner_id)::uuid::text, 0));

-- name: OwnerHadTrial :one
SELECT EXISTS (SELECT 1 FROM subscriptions WHERE trial_owner_id = $1);

-- name: OwnerHasPendingPayment :one
-- Whether one of the account's businesses was never paid (it blocks creating another): pending
-- payment (before phase PG) or started on Booka Gratis and still on it (PG-B3; the business of
-- the account's demo, trial_owner_id set, does not count).
SELECT EXISTS (SELECT 1 FROM subscriptions WHERE owner_id = $1
    AND (status = 'PENDING_PAYMENT' OR (status = 'ACTIVE' AND plan_key = 'gratis' AND trial_owner_id IS NULL)));

-- Plans (ADR-0023).

-- name: ListPlans :many
SELECT key, name, max_professionals, monthly_price_minor, annual_price_minor, currency, sort_order, active,
    created_at, updated_at, monthly_appointments, whatsapp_messages, assistant_messages, powered_by_booka
FROM plans
WHERE active OR NOT sqlc.arg(only_active)::boolean
ORDER BY sort_order, name;

-- name: PlanByKey :one
SELECT key, name, max_professionals, monthly_price_minor, annual_price_minor, currency, sort_order, active,
    created_at, updated_at, monthly_appointments, whatsapp_messages, assistant_messages, powered_by_booka
FROM plans
WHERE key = $1;

-- name: PlanByKeyForUpdate :one
SELECT key, name, max_professionals, monthly_price_minor, annual_price_minor, currency, sort_order, active,
    created_at, updated_at, monthly_appointments, whatsapp_messages, assistant_messages, powered_by_booka
FROM plans
WHERE key = $1
FOR UPDATE;

-- name: UpdatePlan :exec
UPDATE plans
SET name = $2, max_professionals = $3, monthly_price_minor = $4, annual_price_minor = $5, sort_order = $6,
    active = $7, updated_at = $8, monthly_appointments = $9, whatsapp_messages = $10,
    assistant_messages = $11, powered_by_booka = $12
WHERE key = $1;

-- Payments (11B.2, ADR-0024).

-- name: InsertPayment :exec
INSERT INTO payments (id, business_id, reference, kind, plan_key, billing_period, price_minor, credit_applied_minor,
    amount_minor, currency, status, gateway, gateway_transaction, checkout_url, payment_method_label, created_by,
    created_at, updated_at, decided_at)
VALUES (@id, @business_id, @reference, @kind, @plan_key, @billing_period, @price_minor, @credit_applied_minor,
    @amount_minor, @currency, @status, @gateway, @gateway_transaction, @checkout_url, @payment_method_label, @created_by,
    @created_at, @updated_at, @decided_at);

-- name: UpdatePayment :exec
UPDATE payments
SET status = @status, gateway_transaction = @gateway_transaction, checkout_url = @checkout_url,
    payment_method_label = @payment_method_label, updated_at = @updated_at, decided_at = @decided_at
WHERE id = @id;

-- name: PaymentByReference :one
SELECT id, business_id, reference, kind, plan_key, billing_period, price_minor, credit_applied_minor, amount_minor,
    currency, status, gateway, gateway_transaction, checkout_url, payment_method_label, created_by, created_at,
    updated_at, decided_at
FROM payments
WHERE reference = $1;

-- name: PaymentByReferenceForUpdate :one
SELECT id, business_id, reference, kind, plan_key, billing_period, price_minor, credit_applied_minor, amount_minor,
    currency, status, gateway, gateway_transaction, checkout_url, payment_method_label, created_by, created_at,
    updated_at, decided_at
FROM payments
WHERE reference = $1
FOR UPDATE;

-- name: PaymentOfBusiness :one
SELECT id, business_id, reference, kind, plan_key, billing_period, price_minor, credit_applied_minor, amount_minor,
    currency, status, gateway, gateway_transaction, checkout_url, payment_method_label, created_by, created_at,
    updated_at, decided_at
FROM payments
WHERE business_id = $1 AND id = $2;

-- name: PaymentsOfBusiness :many
SELECT id, business_id, reference, kind, plan_key, billing_period, price_minor, credit_applied_minor, amount_minor,
    currency, status, gateway, gateway_transaction, checkout_url, payment_method_label, created_by, created_at,
    updated_at, decided_at
FROM payments
WHERE business_id = $1
ORDER BY created_at DESC, id DESC
LIMIT $2;

-- name: PendingGatewayPayments :many
-- The reconciliation (ADR-0036): PENDING payments of a gateway created between two instants.
SELECT reference FROM payments
WHERE status = 'PENDING' AND gateway = @gateway
  AND created_at >= sqlc.arg(created_from)::timestamptz AND created_at <= sqlc.arg(created_to)::timestamptz
ORDER BY created_at
LIMIT sqlc.arg(max_rows);

-- name: InsertPaymentEvent :execrows
-- Webhooks are retried: an event already received inserts nothing.
INSERT INTO payment_events (gateway, event_id, reference, status, received_at)
VALUES ($1, $2, $3, $4, $5)
ON CONFLICT (gateway, event_id) DO NOTHING;

-- Renewals, notices and retention (11B.3, ADR-0025): the hourly job's batches.

-- name: DueRenewals :many
SELECT business_id FROM subscriptions
WHERE billing_period IS NOT NULL AND period_end <= sqlc.arg(now)::timestamptz
  AND ((status = 'ACTIVE' AND (next_charge_at IS NULL OR next_charge_at <= sqlc.arg(now)::timestamptz))
    OR (status = 'PAST_DUE' AND next_charge_at <= sqlc.arg(now)::timestamptz))
ORDER BY period_end
LIMIT sqlc.arg(max_rows);

-- name: TrialsEndingBy :many
SELECT business_id FROM subscriptions
WHERE status = 'TRIALING' AND trial_notice_at IS NULL AND trial_ends_at <= sqlc.arg(until)::timestamptz
ORDER BY trial_ends_at
LIMIT sqlc.arg(max_rows);

-- name: DeletionNoticesDue :many
-- Businesses whose data is deleted within the notice lead (expired, or never paid). A business
-- that ever had Booka Clínica is never deleted (C1.5).
SELECT business_id FROM subscriptions
WHERE deletion_notice_at IS NULL
  AND ((status = 'EXPIRED' AND expired_at <= sqlc.arg(since)::timestamptz)
    OR (status = 'PENDING_PAYMENT' AND created_at <= sqlc.arg(since)::timestamptz))
  AND NOT EXISTS (SELECT 1 FROM clinical_products c WHERE c.business_id = subscriptions.business_id)
ORDER BY created_at
LIMIT sqlc.arg(max_rows);

-- name: PurgesDue :many
SELECT business_id FROM subscriptions
WHERE ((status = 'EXPIRED' AND expired_at <= sqlc.arg(cutoff)::timestamptz)
    OR (status = 'PENDING_PAYMENT' AND created_at <= sqlc.arg(cutoff)::timestamptz))
  AND NOT EXISTS (SELECT 1 FROM clinical_products c WHERE c.business_id = subscriptions.business_id)
ORDER BY created_at
LIMIT sqlc.arg(max_rows);

-- name: LegacyEndedSubscriptions :many
-- Phase PG (PG-B3): the businesses left EXPIRED or PENDING_PAYMENT from before Booka Gratis (the
-- one-off conversion command).
SELECT business_id FROM subscriptions WHERE status IN ('EXPIRED', 'PENDING_PAYMENT') ORDER BY business_id;

-- name: InactivityNoticesDue :many
-- PG-B6: businesses on Booka Gratis no member entered since @before, not noticed yet.
SELECT business_id FROM subscriptions
WHERE status = 'ACTIVE' AND plan_key = 'gratis' AND archived_at IS NULL AND inactivity_notice_at IS NULL
  AND last_member_access_at <= @before
ORDER BY last_member_access_at
LIMIT @max_rows;

-- name: MarkInactivityNotice :one
-- PG-B6: records the notice if the business still qualifies; returns its last member access.
UPDATE subscriptions SET inactivity_notice_at = sqlc.arg(at)::timestamptz
WHERE business_id = @business_id AND status = 'ACTIVE' AND plan_key = 'gratis' AND archived_at IS NULL
  AND inactivity_notice_at IS NULL AND last_member_access_at <= @before
RETURNING last_member_access_at;

-- name: ArchivesDue :many
-- PG-B6: noticed businesses on Booka Gratis no member entered since @before.
SELECT business_id FROM subscriptions
WHERE status = 'ACTIVE' AND plan_key = 'gratis' AND archived_at IS NULL
  AND inactivity_notice_at <= sqlc.arg(noticed_before)::timestamptz AND last_member_access_at <= @before
ORDER BY last_member_access_at
LIMIT @max_rows;

-- name: ArchiveInactive :execrows
UPDATE subscriptions SET archived_at = sqlc.arg(at)::timestamptz
WHERE business_id = @business_id AND status = 'ACTIVE' AND plan_key = 'gratis' AND archived_at IS NULL
  AND inactivity_notice_at <= sqlc.arg(noticed_before)::timestamptz AND last_member_access_at <= @before;

-- name: TouchMemberAccess :many
-- PG-B6: a member entered Booka: the inactivity count starts again and an archived business comes
-- back. At most one write an hour per business. Returns the businesses that were archived.
WITH prev AS (
    SELECT p.business_id, p.archived_at FROM subscriptions p
    WHERE p.business_id = ANY(sqlc.arg(business_ids)::uuid[])
      AND (p.last_member_access_at < sqlc.arg(stale_before)::timestamptz
           OR p.inactivity_notice_at IS NOT NULL OR p.archived_at IS NOT NULL)
    FOR UPDATE
)
UPDATE subscriptions s
SET last_member_access_at = sqlc.arg(at)::timestamptz, inactivity_notice_at = NULL, archived_at = NULL
FROM prev
WHERE s.business_id = prev.business_id
RETURNING s.business_id, (prev.archived_at IS NOT NULL)::bool AS was_archived;
