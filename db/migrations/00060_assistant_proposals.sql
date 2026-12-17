-- Proposals of the WhatsApp assistant (BOT3, ADR-0039 §5), owned by the assistant module.
--
-- assistant_proposals: a booking, cancellation or reschedule the model proposed; only the
--   customer's button carries it out, once, before expires_at. A newer proposal of the
--   conversation replaces the open ones. Goes with the conversation (purged with it after 90 days)
--   and with the business (ADR-0025). appointment_id points to the scheduling module (no foreign
--   key across modules).
-- assistant_messages.kind gains PROPOSAL: the summary with its buttons.

-- +goose Up
CREATE TABLE assistant_proposals (
    id              uuid        PRIMARY KEY,
    business_id     uuid        NOT NULL,
    conversation_id uuid        NOT NULL,
    customer_phone  text        NOT NULL,
    kind            text        NOT NULL,
    service_id      uuid,
    professional_id uuid,
    appointment_id  uuid,
    start_at        timestamptz,
    customer_name   text,
    summary         text        NOT NULL,
    expires_at      timestamptz NOT NULL,
    used_at         timestamptz,
    result          text,
    error_code      text,
    created_at      timestamptz NOT NULL,
    CONSTRAINT assistant_proposals_conversation_fk FOREIGN KEY (business_id, conversation_id)
        REFERENCES assistant_conversations (business_id, id) ON DELETE CASCADE,
    CONSTRAINT assistant_proposals_phone_valid CHECK (customer_phone ~ '^\+[1-9][0-9]{6,14}$'),
    CONSTRAINT assistant_proposals_kind_valid CHECK (kind IN ('BOOK', 'CANCEL', 'RESCHEDULE')),
    CONSTRAINT assistant_proposals_book CHECK (kind <> 'BOOK' OR
        (service_id IS NOT NULL AND professional_id IS NOT NULL AND start_at IS NOT NULL)),
    CONSTRAINT assistant_proposals_cancel CHECK (kind <> 'CANCEL' OR appointment_id IS NOT NULL),
    CONSTRAINT assistant_proposals_reschedule CHECK (kind <> 'RESCHEDULE' OR
        (appointment_id IS NOT NULL AND start_at IS NOT NULL)),
    CONSTRAINT assistant_proposals_name_length CHECK (customer_name IS NULL OR char_length(customer_name) BETWEEN 1 AND 120),
    CONSTRAINT assistant_proposals_summary_length CHECK (char_length(summary) BETWEEN 1 AND 1000),
    CONSTRAINT assistant_proposals_result_valid CHECK (result IS NULL OR result IN ('ACCEPTED', 'DECLINED', 'FAILED', 'REPLACED')),
    CONSTRAINT assistant_proposals_used CHECK ((used_at IS NULL) = (result IS NULL)),
    CONSTRAINT assistant_proposals_error_code_length CHECK (error_code IS NULL OR char_length(error_code) BETWEEN 1 AND 40)
);
CREATE INDEX assistant_proposals_open_idx ON assistant_proposals (business_id, conversation_id) WHERE used_at IS NULL;

ALTER TABLE assistant_messages DROP CONSTRAINT assistant_messages_kind_valid,
    ADD CONSTRAINT assistant_messages_kind_valid CHECK (kind IN ('TEXT', 'BUTTON', 'AUDIO', 'OTHER', 'NOTICE', 'MENU', 'PROPOSAL'));

-- +goose Down
DELETE FROM assistant_messages WHERE kind = 'PROPOSAL';
ALTER TABLE assistant_messages DROP CONSTRAINT assistant_messages_kind_valid,
    ADD CONSTRAINT assistant_messages_kind_valid CHECK (kind IN ('TEXT', 'BUTTON', 'AUDIO', 'OTHER', 'NOTICE', 'MENU'));
DROP TABLE assistant_proposals;
