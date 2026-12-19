-- What each plan includes and the free plan "Booka Gratis" (phase PG, PG-B1, docs/plan/free-plan.md,
-- ADR-0042; decisions of the user, 2026-12-18). The plans keep bounding the ACTIVE professionals and
-- now also say, per calendar month: online appointments (NULL: unlimited), WhatsApp notices sent by
-- Booka (0: emails only), customer messages answered by the assistant (0: no assistant; a voice note
-- counts one per started 30 seconds) and the "Hecho con Booka" mark on the public page. A free plan
-- has both prices at 0; a paid one keeps them above 0.

-- +goose Up
ALTER TABLE plans
    ADD COLUMN monthly_appointments integer,
    ADD COLUMN whatsapp_messages    integer NOT NULL DEFAULT 500,
    ADD COLUMN assistant_messages   integer NOT NULL DEFAULT 0,
    ADD COLUMN powered_by_booka     boolean NOT NULL DEFAULT false,
    ADD CONSTRAINT plans_monthly_appointments_valid CHECK (monthly_appointments IS NULL OR monthly_appointments BETWEEN 1 AND 100000),
    ADD CONSTRAINT plans_whatsapp_messages_valid CHECK (whatsapp_messages BETWEEN 0 AND 100000),
    ADD CONSTRAINT plans_assistant_messages_valid CHECK (assistant_messages BETWEEN 0 AND 1000000);

ALTER TABLE plans DROP CONSTRAINT plans_prices_valid;
ALTER TABLE plans ADD CONSTRAINT plans_prices_valid CHECK (
    (monthly_price_minor = 0 AND annual_price_minor = 0)
    OR (monthly_price_minor BETWEEN 1 AND 100000000000 AND annual_price_minor BETWEEN 1 AND 1000000000000));

-- Caps approved by the user on 2026-12-18 (about 80 % contribution margin in the worst case).
UPDATE plans SET whatsapp_messages = 500,  assistant_messages = 250 WHERE key = 'solo';
UPDATE plans SET whatsapp_messages = 1200, assistant_messages = 400 WHERE key = 'pro';
UPDATE plans SET whatsapp_messages = 2000, assistant_messages = 550 WHERE key = 'premium';

INSERT INTO plans (key, name, max_professionals, monthly_price_minor, annual_price_minor, currency, sort_order,
    monthly_appointments, whatsapp_messages, assistant_messages, powered_by_booka, created_at, updated_at)
VALUES ('gratis', 'Booka Gratis', 1, 0, 0, 'COP', 0, 50, 0, 0, true, now(), now())
ON CONFLICT (key) DO NOTHING;

-- +goose Down
DELETE FROM plans WHERE key = 'gratis';
ALTER TABLE plans DROP CONSTRAINT plans_prices_valid;
ALTER TABLE plans ADD CONSTRAINT plans_prices_valid CHECK (monthly_price_minor BETWEEN 1 AND 100000000000
                                     AND annual_price_minor BETWEEN 1 AND 1000000000000);
ALTER TABLE plans
    DROP CONSTRAINT plans_assistant_messages_valid,
    DROP CONSTRAINT plans_whatsapp_messages_valid,
    DROP CONSTRAINT plans_monthly_appointments_valid,
    DROP COLUMN powered_by_booka,
    DROP COLUMN assistant_messages,
    DROP COLUMN whatsapp_messages,
    DROP COLUMN monthly_appointments;
