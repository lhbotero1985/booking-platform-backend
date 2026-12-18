-- BOT7 M1 (ADR-0041): a business's number is served by Evolution (an instance per business) or
-- by the WhatsApp Cloud API of Meta (a phone number id of a WhatsApp Business Account).
-- assistant_channels.provider is the provider the channel was linked with (ASSISTANT_PROVIDER
-- chooses it for new links only): evolution keeps its instance; meta has no instance and names
-- its number by phone_number_id (unique: one business per number) and its account by waba_id.
-- Every existing channel is an Evolution one.

-- +goose Up
ALTER TABLE assistant_channels
    ADD COLUMN provider        text NOT NULL DEFAULT 'evolution',
    ADD COLUMN phone_number_id text,
    ADD COLUMN waba_id         text,
    ALTER COLUMN instance DROP NOT NULL,
    ADD CONSTRAINT assistant_channels_provider_valid CHECK (provider IN ('evolution', 'meta')),
    ADD CONSTRAINT assistant_channels_line CHECK (
        (provider = 'evolution' AND instance IS NOT NULL AND phone_number_id IS NULL AND waba_id IS NULL)
        OR (provider = 'meta' AND instance IS NULL AND phone_number_id IS NOT NULL)),
    ADD CONSTRAINT assistant_channels_phone_number_id_valid CHECK (phone_number_id IS NULL OR phone_number_id ~ '^[0-9]{1,30}$'),
    ADD CONSTRAINT assistant_channels_waba_id_valid CHECK (waba_id IS NULL OR waba_id ~ '^[0-9]{1,30}$'),
    ADD CONSTRAINT assistant_channels_phone_number_id_unique UNIQUE (phone_number_id);

-- +goose Down
DELETE FROM assistant_channels WHERE provider <> 'evolution';
ALTER TABLE assistant_channels
    DROP CONSTRAINT assistant_channels_phone_number_id_unique,
    DROP CONSTRAINT assistant_channels_waba_id_valid,
    DROP CONSTRAINT assistant_channels_phone_number_id_valid,
    DROP CONSTRAINT assistant_channels_line,
    DROP CONSTRAINT assistant_channels_provider_valid,
    ALTER COLUMN instance SET NOT NULL,
    DROP COLUMN waba_id,
    DROP COLUMN phone_number_id,
    DROP COLUMN provider;
