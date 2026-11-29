-- History of the administrator's metrics (phase 12, task 12.1, ADR-0027, decision of the user
-- 2026-11-28): the purge of a business (ADR-0025) deletes its payments and its subscription, so
-- the revenue and the growth of past periods would shrink by themselves. These tables keep the
-- figures: no foreign key to businesses (they survive the purge) and no personal data (no names,
-- cards, references or users). Owned by the subscriptions module; written in the transaction of
-- the change they record.

-- +goose Up
-- One row per decided payment (APPROVED, DECLINED or ERROR).
CREATE TABLE billing_ledger (
    payment_id           uuid        PRIMARY KEY,
    business_id          uuid        NOT NULL,
    kind                 text        NOT NULL,
    plan_key             text        NOT NULL,
    billing_period       text        NOT NULL,
    price_minor          bigint      NOT NULL,
    credit_applied_minor bigint      NOT NULL,
    amount_minor         bigint      NOT NULL,
    currency             text        NOT NULL,
    status               text        NOT NULL,
    decided_at           timestamptz NOT NULL,
    CONSTRAINT billing_ledger_kind_valid CHECK (kind IN ('SUBSCRIBE', 'CHANGE', 'RENEWAL')),
    CONSTRAINT billing_ledger_period_valid CHECK (billing_period IN ('MONTHLY', 'ANNUAL')),
    CONSTRAINT billing_ledger_status_valid CHECK (status IN ('APPROVED', 'DECLINED', 'ERROR')),
    CONSTRAINT billing_ledger_amounts_valid CHECK (amount_minor >= 0 AND credit_applied_minor >= 0),
    CONSTRAINT billing_ledger_currency_valid CHECK (currency ~ '^[A-Z]{3}$')
);
CREATE INDEX billing_ledger_decided_idx ON billing_ledger (decided_at);
CREATE INDEX billing_ledger_approved_idx ON billing_ledger (business_id, decided_at) WHERE status = 'APPROVED';

-- Every change of status of a subscription: from_status NULL is its creation (a new business),
-- to_status PURGED its deletion.
CREATE TABLE subscription_status_changes (
    id          uuid        PRIMARY KEY,
    business_id uuid        NOT NULL,
    from_status text,
    to_status   text        NOT NULL,
    occurred_at timestamptz NOT NULL,
    CONSTRAINT subscription_status_changes_status_valid CHECK (
        (from_status IS NULL OR from_status IN ('TRIALING', 'PENDING_PAYMENT', 'ACTIVE', 'PAST_DUE', 'EXPIRED', 'CANCELED'))
        AND to_status IN ('TRIALING', 'PENDING_PAYMENT', 'ACTIVE', 'PAST_DUE', 'EXPIRED', 'CANCELED', 'PURGED')),
    CONSTRAINT subscription_status_changes_changed CHECK (from_status IS DISTINCT FROM to_status)
);
CREATE INDEX subscription_status_changes_occurred_idx ON subscription_status_changes (occurred_at);
CREATE INDEX subscription_status_changes_business_idx ON subscription_status_changes (business_id, occurred_at);

-- What exists today: the decided payments and, for each subscription, its creation (a demo if it
-- had one, otherwise pending payment) and its current status if it changed since (at its last
-- update; the intermediate steps are not known).
INSERT INTO billing_ledger (payment_id, business_id, kind, plan_key, billing_period, price_minor, credit_applied_minor,
    amount_minor, currency, status, decided_at)
SELECT id, business_id, kind, plan_key, billing_period, price_minor, credit_applied_minor, amount_minor, currency,
    status, decided_at
FROM payments
WHERE status <> 'PENDING';

WITH initial AS (
    SELECT business_id, status, created_at, updated_at,
        CASE WHEN trial_ends_at IS NOT NULL OR trial_owner_id IS NOT NULL THEN 'TRIALING' ELSE 'PENDING_PAYMENT' END AS first
    FROM subscriptions
), created AS (
    INSERT INTO subscription_status_changes (id, business_id, from_status, to_status, occurred_at)
    SELECT gen_random_uuid(), business_id, NULL, first, created_at FROM initial
)
INSERT INTO subscription_status_changes (id, business_id, from_status, to_status, occurred_at)
SELECT gen_random_uuid(), business_id, first, status, updated_at FROM initial WHERE status <> first;

-- +goose Down
DROP TABLE subscription_status_changes;
DROP TABLE billing_ledger;
