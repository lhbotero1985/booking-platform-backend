-- Subscription plans (phase 11B, ADR-0023, decisions of the user 2026-11-28): each business pays
-- its own plan; a plan bounds the ACTIVE professionals of the business. Monthly and annual
-- prices (the annual one 20% below twelve months), in minor units of `currency`.
-- One demo per account: the first business an account owns gets the 7-day demo; the next ones
-- start PENDING_PAYMENT (not visible until paid).

-- +goose Up
CREATE TABLE plans (
    key                 text        PRIMARY KEY,
    name                text        NOT NULL,
    max_professionals   integer,    -- NULL: unlimited
    monthly_price_minor bigint      NOT NULL,
    annual_price_minor  bigint      NOT NULL,
    currency            text        NOT NULL,
    sort_order          integer     NOT NULL DEFAULT 0,
    active              boolean     NOT NULL DEFAULT true,
    created_at          timestamptz NOT NULL,
    updated_at          timestamptz NOT NULL,
    CONSTRAINT plans_key_valid CHECK (key ~ '^[a-z0-9]+(-[a-z0-9]+)*$' AND length(key) BETWEEN 2 AND 40),
    CONSTRAINT plans_name_valid CHECK (char_length(name) BETWEEN 2 AND 60),
    CONSTRAINT plans_max_professionals_valid CHECK (max_professionals IS NULL OR max_professionals BETWEEN 1 AND 10000),
    CONSTRAINT plans_prices_valid CHECK (monthly_price_minor BETWEEN 1 AND 100000000000
                                         AND annual_price_minor BETWEEN 1 AND 1000000000000),
    CONSTRAINT plans_currency_valid CHECK (currency ~ '^[A-Z]{3}$'),
    CONSTRAINT plans_sort_order_valid CHECK (sort_order BETWEEN 0 AND 1000)
);
CREATE UNIQUE INDEX plans_name_unique ON plans (lower(name));

-- Initial plans (COP has 2 minor digits: 29.900 COP = 2 990 000).
INSERT INTO plans (key, name, max_professionals, monthly_price_minor, annual_price_minor, currency, sort_order, created_at, updated_at) VALUES
    ('solo',    'Booka Solo',    1,    2990000, 28704000, 'COP', 10, now(), now()),
    ('pro',     'Booka Pro',     5,    5990000, 57504000, 'COP', 20, now(), now()),
    ('premium', 'Booka Premium', NULL, 8990000, 86208000, 'COP', 30, now(), now());

ALTER TABLE subscriptions
    ADD COLUMN plan_key       text REFERENCES plans (key),
    -- The account that got the demo of this business (one demo per account).
    ADD COLUMN trial_owner_id uuid;
ALTER TABLE subscriptions DROP CONSTRAINT subscriptions_status_valid;
ALTER TABLE subscriptions ADD CONSTRAINT subscriptions_status_valid
    CHECK (status IN ('TRIALING', 'PENDING_PAYMENT', 'ACTIVE', 'PAST_DUE', 'EXPIRED', 'CANCELED'));
CREATE UNIQUE INDEX subscriptions_one_trial_per_owner ON subscriptions (trial_owner_id) WHERE trial_owner_id IS NOT NULL;

-- Existing businesses: the oldest business of each owner counts as that account's demo (a
-- business with several owners counts for its oldest owner membership).
WITH first_owner AS (
    SELECT DISTINCT ON (m.business_id) m.business_id, m.user_id, b.created_at
    FROM memberships m JOIN businesses b ON b.id = m.business_id
    WHERE m.role = 'OWNER'
    ORDER BY m.business_id, m.created_at, m.user_id
), first_business AS (
    SELECT DISTINCT ON (user_id) user_id, business_id
    FROM first_owner
    ORDER BY user_id, created_at, business_id
)
UPDATE subscriptions s SET trial_owner_id = f.user_id
FROM first_business f
WHERE s.business_id = f.business_id;

-- +goose Down
DROP INDEX subscriptions_one_trial_per_owner;
UPDATE subscriptions SET status = 'EXPIRED', expired_at = coalesce(expired_at, now()) WHERE status = 'PENDING_PAYMENT';
ALTER TABLE subscriptions DROP CONSTRAINT subscriptions_status_valid;
ALTER TABLE subscriptions ADD CONSTRAINT subscriptions_status_valid
    CHECK (status IN ('TRIALING', 'ACTIVE', 'PAST_DUE', 'EXPIRED', 'CANCELED'));
ALTER TABLE subscriptions DROP COLUMN trial_owner_id, DROP COLUMN plan_key;
DROP TABLE plans;
