-- What each plan includes and the free plan "Booka Gratis" (phase PG, PG-B1, docs/plan/free-plan.md;
-- decisions D1–D10 of the user, 2026-12-18). The plans keep bounding the ACTIVE professionals and
-- now also say: online appointments per month (NULL: unlimited), WhatsApp notices and reminders,
-- assistant conversations per month (one per customer every 24 hours) and the "Hecho con Booka"
-- mark on the public page. A free plan has both prices at 0; a paid one keeps them above 0.

-- +goose Up
ALTER TABLE plans
    ADD COLUMN monthly_appointments    integer,
    ADD COLUMN whatsapp_notifications  boolean NOT NULL DEFAULT true,
    ADD COLUMN assistant_conversations integer NOT NULL DEFAULT 0,
    ADD COLUMN powered_by_booka        boolean NOT NULL DEFAULT false,
    ADD CONSTRAINT plans_monthly_appointments_valid CHECK (monthly_appointments IS NULL OR monthly_appointments BETWEEN 1 AND 100000),
    ADD CONSTRAINT plans_assistant_conversations_valid CHECK (assistant_conversations BETWEEN 0 AND 1000000);

ALTER TABLE plans DROP CONSTRAINT plans_prices_valid;
ALTER TABLE plans ADD CONSTRAINT plans_prices_valid CHECK (
    (monthly_price_minor = 0 AND annual_price_minor = 0)
    OR (monthly_price_minor BETWEEN 1 AND 100000000000 AND annual_price_minor BETWEEN 1 AND 1000000000000));

UPDATE plans SET assistant_conversations = 300  WHERE key = 'solo';
UPDATE plans SET assistant_conversations = 1000 WHERE key = 'pro';
UPDATE plans SET assistant_conversations = 3000 WHERE key = 'premium';

INSERT INTO plans (key, name, max_professionals, monthly_price_minor, annual_price_minor, currency, sort_order,
    monthly_appointments, whatsapp_notifications, assistant_conversations, powered_by_booka, created_at, updated_at)
VALUES ('gratis', 'Booka Gratis', 1, 0, 0, 'COP', 0, 50, false, 0, true, now(), now())
ON CONFLICT (key) DO NOTHING;

-- +goose Down
DELETE FROM plans WHERE key = 'gratis';
ALTER TABLE plans DROP CONSTRAINT plans_prices_valid;
ALTER TABLE plans ADD CONSTRAINT plans_prices_valid CHECK (monthly_price_minor BETWEEN 1 AND 100000000000
                                     AND annual_price_minor BETWEEN 1 AND 1000000000000);
ALTER TABLE plans
    DROP CONSTRAINT plans_assistant_conversations_valid,
    DROP CONSTRAINT plans_monthly_appointments_valid,
    DROP COLUMN powered_by_booka,
    DROP COLUMN assistant_conversations,
    DROP COLUMN whatsapp_notifications,
    DROP COLUMN monthly_appointments;
