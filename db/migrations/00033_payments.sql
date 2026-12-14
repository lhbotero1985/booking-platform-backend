-- Payments of subscriptions (phase 11B, task 11B.2, ADR-0024, decisions of the user 2026-11-28):
-- the owner pays a plan, monthly or annual, through a payment gateway (simulated while Wompi or
-- Mercado Pago is negotiated). A payment during the demo starts its period when the demo ends;
-- a change of plan during a paid period applies at once with proration (the unused part of the
-- period becomes credit). The gateway's card token is kept for the automatic renewal (11B.3).

-- +goose Up
ALTER TABLE subscriptions
    ADD COLUMN billing_period       text,
    ADD COLUMN period_start         timestamptz,
    ADD COLUMN period_end           timestamptz,
    -- Full price of the current period (the base of the proration).
    ADD COLUMN period_amount_minor  bigint,
    -- Balance in favour of the business (proration of a change), in minor units of its plan.
    ADD COLUMN credit_minor         bigint NOT NULL DEFAULT 0,
    -- The gateway's token of the card for the automatic renewal, and how the owner sees it.
    ADD COLUMN payment_token        text,
    ADD COLUMN payment_method_label text,
    ADD CONSTRAINT subscriptions_billing_period_valid CHECK (billing_period IN ('MONTHLY', 'ANNUAL')),
    ADD CONSTRAINT subscriptions_period_complete CHECK (
        (billing_period IS NULL) = (period_start IS NULL) AND (billing_period IS NULL) = (period_end IS NULL)
        AND (billing_period IS NULL) = (period_amount_minor IS NULL)),
    ADD CONSTRAINT subscriptions_period_order CHECK (period_end IS NULL OR period_end > period_start),
    ADD CONSTRAINT subscriptions_credit_valid CHECK (credit_minor >= 0);

CREATE TABLE payments (
    id                    uuid        PRIMARY KEY,
    business_id           uuid        NOT NULL REFERENCES businesses (id) ON DELETE CASCADE,
    -- Sent to the gateway; random and unguessable (it also names the simulated checkout).
    reference             text        NOT NULL UNIQUE,
    kind                  text        NOT NULL,
    plan_key              text        NOT NULL REFERENCES plans (key),
    billing_period        text        NOT NULL,
    price_minor           bigint      NOT NULL,
    credit_applied_minor  bigint      NOT NULL DEFAULT 0,
    amount_minor          bigint      NOT NULL,
    currency              text        NOT NULL,
    status                text        NOT NULL,
    gateway               text        NOT NULL,
    gateway_transaction   text,
    checkout_url          text,
    payment_method_label  text,
    created_by            uuid,
    created_at            timestamptz NOT NULL,
    updated_at            timestamptz NOT NULL,
    decided_at            timestamptz,
    CONSTRAINT payments_kind_valid CHECK (kind IN ('SUBSCRIBE', 'CHANGE', 'RENEWAL')),
    CONSTRAINT payments_period_valid CHECK (billing_period IN ('MONTHLY', 'ANNUAL')),
    CONSTRAINT payments_status_valid CHECK (status IN ('PENDING', 'APPROVED', 'DECLINED', 'ERROR')),
    CONSTRAINT payments_amounts_valid CHECK (price_minor > 0 AND credit_applied_minor >= 0 AND amount_minor >= 0
        AND amount_minor + credit_applied_minor = price_minor),
    CONSTRAINT payments_currency_valid CHECK (currency ~ '^[A-Z]{3}$'),
    CONSTRAINT payments_decided CHECK ((status = 'PENDING') = (decided_at IS NULL))
);
CREATE INDEX payments_business_idx ON payments (business_id, created_at DESC);
CREATE UNIQUE INDEX payments_gateway_transaction_unique ON payments (gateway, gateway_transaction)
    WHERE gateway_transaction IS NOT NULL;

-- Events received from the gateways: each one is applied once (webhooks are retried).
CREATE TABLE payment_events (
    gateway     text        NOT NULL,
    event_id    text        NOT NULL,
    reference   text        NOT NULL,
    status      text        NOT NULL,
    received_at timestamptz NOT NULL,
    PRIMARY KEY (gateway, event_id)
);

-- +goose Down
DROP TABLE payment_events;
DROP TABLE payments;
ALTER TABLE subscriptions
    DROP CONSTRAINT subscriptions_credit_valid,
    DROP CONSTRAINT subscriptions_period_order,
    DROP CONSTRAINT subscriptions_period_complete,
    DROP CONSTRAINT subscriptions_billing_period_valid,
    DROP COLUMN payment_method_label,
    DROP COLUMN payment_token,
    DROP COLUMN credit_minor,
    DROP COLUMN period_amount_minor,
    DROP COLUMN period_end,
    DROP COLUMN period_start,
    DROP COLUMN billing_period;
