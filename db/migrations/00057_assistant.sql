-- WhatsApp assistant (BOT1, ADR-0039, ADR-0040), owned by the assistant module.
--
-- assistant_channels: the WhatsApp number of a business, linked to its own Evolution instance.
-- assistant_contacts: each number that wrote to a business: the privacy notice it got (proof of
--   the authorization, Decreto 1377 art. 7) and its STOP.
-- assistant_conversations: a thread with a number; at most one open per business and number.
-- assistant_messages: what was received and sent; deleted after 90 days. An inbound message is
--   stored once per WhatsApp id; an outbound one is sent by the worker.
-- Every row belongs to a business and goes with it (ON DELETE CASCADE, ADR-0025).

-- +goose Up
CREATE TABLE assistant_channels (
    business_id       uuid        PRIMARY KEY REFERENCES businesses (id) ON DELETE CASCADE,
    instance          text        NOT NULL,
    status            text        NOT NULL,
    phone             text,
    enabled           boolean     NOT NULL DEFAULT true,
    linked_at         timestamptz,
    terms_version     text        NOT NULL,
    terms_accepted_by uuid        REFERENCES users (id) ON DELETE SET NULL,
    terms_accepted_at timestamptz NOT NULL,
    created_at        timestamptz NOT NULL,
    updated_at        timestamptz NOT NULL,
    CONSTRAINT assistant_channels_instance_unique UNIQUE (instance),
    CONSTRAINT assistant_channels_instance_valid CHECK (instance ~ '^biz-[0-9a-f-]{36}$'),
    CONSTRAINT assistant_channels_status_valid CHECK (status IN ('LINKING', 'CONNECTED', 'DISCONNECTED', 'REMOVED')),
    CONSTRAINT assistant_channels_phone_valid CHECK (phone IS NULL OR phone ~ '^\+[1-9][0-9]{6,14}$'),
    CONSTRAINT assistant_channels_terms_version_valid CHECK (char_length(terms_version) BETWEEN 1 AND 20)
);
CREATE INDEX assistant_channels_active_idx ON assistant_channels (status) WHERE status <> 'REMOVED';

CREATE TABLE assistant_contacts (
    business_id    uuid        NOT NULL REFERENCES businesses (id) ON DELETE CASCADE,
    phone          text        NOT NULL,
    notice_version text,
    notice_sent_at timestamptz,
    opted_out_at   timestamptz,
    created_at     timestamptz NOT NULL,
    PRIMARY KEY (business_id, phone),
    CONSTRAINT assistant_contacts_phone_valid CHECK (phone ~ '^\+[1-9][0-9]{6,14}$'),
    CONSTRAINT assistant_contacts_notice CHECK ((notice_version IS NULL) = (notice_sent_at IS NULL))
);

CREATE TABLE assistant_conversations (
    id              uuid        PRIMARY KEY,
    business_id     uuid        NOT NULL REFERENCES businesses (id) ON DELETE CASCADE,
    customer_phone  text        NOT NULL,
    status          text        NOT NULL,
    opened_at       timestamptz NOT NULL,
    last_message_at timestamptz NOT NULL,
    handed_off_at   timestamptz,
    closed_at       timestamptz,
    CONSTRAINT assistant_conversations_business_id_unique UNIQUE (business_id, id),
    CONSTRAINT assistant_conversations_phone_valid CHECK (customer_phone ~ '^\+[1-9][0-9]{6,14}$'),
    CONSTRAINT assistant_conversations_status_valid CHECK (status IN ('BOT', 'HUMAN', 'CLOSED')),
    CONSTRAINT assistant_conversations_closed CHECK ((status = 'CLOSED') = (closed_at IS NOT NULL)),
    CONSTRAINT assistant_conversations_handed_off CHECK (status <> 'HUMAN' OR handed_off_at IS NOT NULL)
);
CREATE UNIQUE INDEX assistant_conversations_open_idx ON assistant_conversations (business_id, customer_phone)
    WHERE status <> 'CLOSED';
CREATE INDEX assistant_conversations_idle_idx ON assistant_conversations (last_message_at) WHERE status <> 'CLOSED';

CREATE TABLE assistant_messages (
    id              uuid        PRIMARY KEY,
    business_id     uuid        NOT NULL,
    conversation_id uuid        NOT NULL,
    direction       text        NOT NULL,
    kind            text        NOT NULL,
    body            text        NOT NULL,
    buttons         jsonb,
    wa_message_id   text,
    status          text        NOT NULL,
    error_code      text,
    created_at      timestamptz NOT NULL,
    processed_at    timestamptz,
    sent_at         timestamptz,
    CONSTRAINT assistant_messages_conversation_fk FOREIGN KEY (business_id, conversation_id)
        REFERENCES assistant_conversations (business_id, id) ON DELETE CASCADE,
    CONSTRAINT assistant_messages_direction_valid CHECK (direction IN ('IN', 'OUT')),
    CONSTRAINT assistant_messages_kind_valid CHECK (kind IN ('TEXT', 'BUTTON', 'AUDIO', 'OTHER', 'NOTICE', 'MENU')),
    CONSTRAINT assistant_messages_body_length CHECK (char_length(body) <= 4096),
    CONSTRAINT assistant_messages_wa_id_length CHECK (wa_message_id IS NULL OR char_length(wa_message_id) BETWEEN 1 AND 200),
    CONSTRAINT assistant_messages_in_has_wa_id CHECK (direction = 'OUT' OR wa_message_id IS NOT NULL),
    CONSTRAINT assistant_messages_status_valid CHECK (status IN ('RECEIVED', 'PROCESSED', 'PENDING', 'SENT', 'FAILED')),
    CONSTRAINT assistant_messages_status_direction CHECK (
        (direction = 'IN' AND status IN ('RECEIVED', 'PROCESSED')) OR
        (direction = 'OUT' AND status IN ('PENDING', 'SENT', 'FAILED')))
);
CREATE UNIQUE INDEX assistant_messages_inbound_once ON assistant_messages (business_id, wa_message_id) WHERE direction = 'IN';
CREATE INDEX assistant_messages_conversation_idx ON assistant_messages (business_id, conversation_id, created_at);
CREATE INDEX assistant_messages_created_idx ON assistant_messages (created_at);

-- +goose Down
DROP TABLE assistant_messages;
DROP TABLE assistant_conversations;
DROP TABLE assistant_contacts;
DROP TABLE assistant_channels;
