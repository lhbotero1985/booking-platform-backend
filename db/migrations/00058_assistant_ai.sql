-- WhatsApp assistant with Claude (BOT2, ADR-0039), owned by the assistant module.
--
-- assistant_conversations.busy_until: while the model answers a turn (outside any transaction),
--   other turns of the conversation wait; a crashed worker frees it when it expires.
-- assistant_usage: what the model cost each business per month (replies, tokens, failures), for
--   the metrics and the caps of the plans (BOT6). Goes with the business (ADR-0025).

-- +goose Up
ALTER TABLE assistant_conversations ADD COLUMN busy_until timestamptz;

CREATE TABLE assistant_usage (
    business_id        uuid    NOT NULL REFERENCES businesses (id) ON DELETE CASCADE,
    month              date    NOT NULL CHECK (month = date_trunc('month', month)::date),
    replies            integer NOT NULL DEFAULT 0 CHECK (replies >= 0),
    failures           integer NOT NULL DEFAULT 0 CHECK (failures >= 0),
    tool_calls         integer NOT NULL DEFAULT 0 CHECK (tool_calls >= 0),
    input_tokens       bigint  NOT NULL DEFAULT 0 CHECK (input_tokens >= 0),
    output_tokens      bigint  NOT NULL DEFAULT 0 CHECK (output_tokens >= 0),
    cache_read_tokens  bigint  NOT NULL DEFAULT 0 CHECK (cache_read_tokens >= 0),
    cache_write_tokens bigint  NOT NULL DEFAULT 0 CHECK (cache_write_tokens >= 0),
    PRIMARY KEY (business_id, month)
);

-- +goose Down
DROP TABLE assistant_usage;
ALTER TABLE assistant_conversations DROP COLUMN busy_until;
