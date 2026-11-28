-- Subscriptions module (T4.3b, ADR-0018). One row per business.

-- name: InsertSubscription :exec
INSERT INTO subscriptions (business_id, status, trial_ends_at, expired_at, plan_key, trial_owner_id, created_at, updated_at)
VALUES ($1, $2, $3, $4, $5, $6, $7, $7);

-- name: SubscriptionByBusiness :one
SELECT business_id, status, trial_ends_at, expired_at, plan_key, trial_owner_id, created_at, updated_at
FROM subscriptions
WHERE business_id = $1;

-- name: SubscriptionByBusinessForUpdate :one
SELECT business_id, status, trial_ends_at, expired_at, plan_key, trial_owner_id, created_at, updated_at
FROM subscriptions
WHERE business_id = $1
FOR UPDATE;

-- name: UpdateSubscription :exec
UPDATE subscriptions
SET status = $2, trial_ends_at = $3, expired_at = $4, plan_key = $5, updated_at = $6
WHERE business_id = $1;

-- name: ExpireDueTrials :many
-- Batch for the hourly job; SKIP LOCKED lets two workers run without blocking each other.
UPDATE subscriptions s
SET status = 'EXPIRED', expired_at = sqlc.arg(now)::timestamptz, updated_at = sqlc.arg(now)::timestamptz
WHERE s.business_id IN (
    SELECT business_id FROM subscriptions
    WHERE status = 'TRIALING' AND trial_ends_at <= sqlc.arg(now)::timestamptz
    ORDER BY trial_ends_at
    LIMIT sqlc.arg(max_rows)
    FOR UPDATE SKIP LOCKED)
RETURNING s.business_id;

-- name: SubscriptionsOf :many
SELECT business_id, status, trial_ends_at, expired_at, plan_key, trial_owner_id, created_at, updated_at
FROM subscriptions
WHERE business_id = ANY(sqlc.arg(business_ids)::uuid[]);

-- One demo per account (ADR-0023).

-- name: LockOwnerTrial :exec
-- Serializes the creations of one account's businesses (transaction-scoped advisory lock).
SELECT pg_advisory_xact_lock(hashtextextended('subscriptions.trial:' || sqlc.arg(owner_id)::uuid::text, 0));

-- name: OwnerHadTrial :one
SELECT EXISTS (SELECT 1 FROM subscriptions WHERE trial_owner_id = $1);

-- Plans (ADR-0023).

-- name: ListPlans :many
SELECT key, name, max_professionals, monthly_price_minor, annual_price_minor, currency, sort_order, active,
    created_at, updated_at
FROM plans
WHERE active OR NOT sqlc.arg(only_active)::boolean
ORDER BY sort_order, name;

-- name: PlanByKey :one
SELECT key, name, max_professionals, monthly_price_minor, annual_price_minor, currency, sort_order, active,
    created_at, updated_at
FROM plans
WHERE key = $1;

-- name: PlanByKeyForUpdate :one
SELECT key, name, max_professionals, monthly_price_minor, annual_price_minor, currency, sort_order, active,
    created_at, updated_at
FROM plans
WHERE key = $1
FOR UPDATE;

-- name: UpdatePlan :exec
UPDATE plans
SET name = $2, max_professionals = $3, monthly_price_minor = $4, annual_price_minor = $5, sort_order = $6,
    active = $7, updated_at = $8
WHERE key = $1;
