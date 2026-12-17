-- Bookings made by the WhatsApp assistant (BOT3, ADR-0039 §4), owned by the scheduling module.
--
-- The assistant books for a customer identified only by the WhatsApp number: no account and no
-- staff member creates the row. created_by becomes optional and created_via says where the row came
-- from: APP (the customer's account), STAFF (the business's portal) or ASSISTANT (the customer
-- accepted a proposal of the assistant with a button). created_by stays mandatory except for
-- ASSISTANT. The history of the appointment keeps the CUSTOMER actor with no user (the customer
-- pressed the button), as the reminder buttons already do (T7.5).
--
-- Backfill: an appointment created by someone other than its customer's account was booked by the
-- staff; a customer record created by someone other than its own account was added by the staff.
-- The default APP only covers the seconds in which the previous version still runs during a
-- deployment; the code always sets the value.

-- +goose Up
ALTER TABLE appointments
    ALTER COLUMN created_by DROP NOT NULL,
    ADD COLUMN created_via text NOT NULL DEFAULT 'APP';
UPDATE appointments SET created_via = 'STAFF' WHERE created_by IS DISTINCT FROM customer_user_id;
ALTER TABLE appointments
    ADD CONSTRAINT appointments_created_via_valid CHECK (created_via IN ('APP', 'STAFF', 'ASSISTANT')),
    ADD CONSTRAINT appointments_created_by_required CHECK (created_by IS NOT NULL OR created_via = 'ASSISTANT');

ALTER TABLE customers
    ALTER COLUMN created_by DROP NOT NULL,
    ADD COLUMN created_via text NOT NULL DEFAULT 'APP';
UPDATE customers SET created_via = 'STAFF' WHERE created_by IS DISTINCT FROM user_id;
ALTER TABLE customers
    ADD CONSTRAINT customers_created_via_valid CHECK (created_via IN ('APP', 'STAFF', 'ASSISTANT')),
    ADD CONSTRAINT customers_created_by_required CHECK (created_by IS NOT NULL OR created_via = 'ASSISTANT');

-- +goose Down
-- Fails while rows created by the assistant exist (they have no creator to restore).
ALTER TABLE customers
    DROP CONSTRAINT customers_created_by_required,
    DROP CONSTRAINT customers_created_via_valid,
    DROP COLUMN created_via,
    ALTER COLUMN created_by SET NOT NULL;
ALTER TABLE appointments
    DROP CONSTRAINT appointments_created_by_required,
    DROP CONSTRAINT appointments_created_via_valid,
    DROP COLUMN created_via,
    ALTER COLUMN created_by SET NOT NULL;
