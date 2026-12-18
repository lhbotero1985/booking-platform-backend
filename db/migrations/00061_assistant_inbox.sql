-- BOT4 (ADR-0039 §6, assistant-plan.md §4): the team's inbox of the WhatsApp assistant.
-- assistant_conversations: who of the team took a conversation passed to a person (any member,
--   decision 6) and when the team was told it is waiting. The name is kept as it was when they
--   took it (the conversation is deleted with its messages after 90 days).
-- assistant_messages: what a member wrote from the inbox is recorded with their name.

-- +goose Up
ALTER TABLE assistant_conversations
    ADD COLUMN taken_by            uuid,
    ADD COLUMN taken_by_name       text,
    ADD COLUMN taken_at            timestamptz,
    ADD COLUMN handoff_notified_at timestamptz,
    ADD CONSTRAINT assistant_conversations_taken CHECK (
        (taken_by IS NULL) = (taken_at IS NULL) AND (taken_by IS NULL) = (taken_by_name IS NULL)),
    ADD CONSTRAINT assistant_conversations_taken_by_name_length CHECK (
        taken_by_name IS NULL OR char_length(taken_by_name) BETWEEN 1 AND 200);

CREATE INDEX assistant_conversations_inbox_idx ON assistant_conversations (business_id, last_message_at DESC, id DESC);

ALTER TABLE assistant_messages
    ADD COLUMN author_user_id uuid,
    ADD COLUMN author_name    text,
    ADD CONSTRAINT assistant_messages_author CHECK (
        (author_user_id IS NULL) = (author_name IS NULL) AND (author_user_id IS NULL OR direction = 'OUT')),
    ADD CONSTRAINT assistant_messages_author_name_length CHECK (
        author_name IS NULL OR char_length(author_name) BETWEEN 1 AND 200);

-- +goose Down
ALTER TABLE assistant_messages
    DROP CONSTRAINT assistant_messages_author_name_length,
    DROP CONSTRAINT assistant_messages_author,
    DROP COLUMN author_name,
    DROP COLUMN author_user_id;

DROP INDEX assistant_conversations_inbox_idx;

ALTER TABLE assistant_conversations
    DROP CONSTRAINT assistant_conversations_taken_by_name_length,
    DROP CONSTRAINT assistant_conversations_taken,
    DROP COLUMN handoff_notified_at,
    DROP COLUMN taken_at,
    DROP COLUMN taken_by_name,
    DROP COLUMN taken_by;
