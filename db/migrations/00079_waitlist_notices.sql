-- LE-3 (ADR-0044): los avisos de la lista de espera salen por notification_messages. Un mensaje
-- es de una cita (appointment_id + event_id) o de una oferta de la lista (waitlist_offer_id); los
-- de una oferta se borran con ella (y con su entrada, su negocio o la cuenta del cliente).
-- +goose Up
ALTER TABLE notification_messages
    ALTER COLUMN appointment_id DROP NOT NULL,
    ALTER COLUMN event_id DROP NOT NULL,
    ADD COLUMN waitlist_offer_id uuid,
    ADD CONSTRAINT notification_messages_waitlist_offer_fk FOREIGN KEY (business_id, waitlist_offer_id)
        REFERENCES waitlist_offers (business_id, id) ON DELETE CASCADE,
    ADD CONSTRAINT notification_messages_subject CHECK (
        (appointment_id IS NOT NULL AND event_id IS NOT NULL AND waitlist_offer_id IS NULL)
        OR (appointment_id IS NULL AND event_id IS NULL AND waitlist_offer_id IS NOT NULL)),
    DROP CONSTRAINT notification_messages_kind_valid,
    ADD CONSTRAINT notification_messages_kind_valid CHECK (kind IN
        ('APPOINTMENT_CREATED', 'APPOINTMENT_CREATED_BY_BUSINESS', 'APPOINTMENT_CANCELLED',
         'APPOINTMENT_CANCELLED_BY_CUSTOMER', 'APPOINTMENT_RESCHEDULED', 'APPOINTMENT_REASSIGNED',
         'APPOINTMENT_REMINDER', 'APPOINTMENT_REVIEW_REQUEST', 'LOYALTY_REWARD_EARNED',
         'WAITLIST_SLOT_AVAILABLE'));
CREATE UNIQUE INDEX notification_messages_waitlist_once
    ON notification_messages (waitlist_offer_id, channel) WHERE waitlist_offer_id IS NOT NULL;

-- +goose Down
DELETE FROM notification_messages WHERE waitlist_offer_id IS NOT NULL;
DROP INDEX notification_messages_waitlist_once;
ALTER TABLE notification_messages
    DROP CONSTRAINT notification_messages_subject,
    DROP CONSTRAINT notification_messages_waitlist_offer_fk,
    DROP COLUMN waitlist_offer_id,
    ALTER COLUMN appointment_id SET NOT NULL,
    ALTER COLUMN event_id SET NOT NULL,
    DROP CONSTRAINT notification_messages_kind_valid,
    ADD CONSTRAINT notification_messages_kind_valid CHECK (kind IN
        ('APPOINTMENT_CREATED', 'APPOINTMENT_CREATED_BY_BUSINESS', 'APPOINTMENT_CANCELLED',
         'APPOINTMENT_CANCELLED_BY_CUSTOMER', 'APPOINTMENT_RESCHEDULED', 'APPOINTMENT_REASSIGNED',
         'APPOINTMENT_REMINDER', 'APPOINTMENT_REVIEW_REQUEST', 'LOYALTY_REWARD_EARNED'));
