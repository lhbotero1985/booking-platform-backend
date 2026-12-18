-- BOT2a (ADR-0039, assistant-plan.md §7): the assistant understands voice notes.
-- assistant_messages: an inbound voice note keeps its length and, until the worker processes it,
--   the reference WhatsApp gives to download it (media: its encrypted address and key, never the
--   audio). The worker downloads the audio, transcribes it and keeps only the text (body); the
--   reference is cleared when the message is processed and the audio is never stored.
--   transcript_state: PENDING (not transcribed yet), DONE, DOUBTFUL (low confidence: the assistant
--   confirms what matters), TOO_LONG (over 2 minutes), LIMIT (too many voice notes in an hour),
--   FAILED (could not be heard) or SKIPPED (no transcription: the assistant or the number was off).
-- assistant_usage: the seconds of audio transcribed each month and how many voice notes.

-- +goose Up
ALTER TABLE assistant_messages
    ADD COLUMN audio_seconds    integer,
    ADD COLUMN media            jsonb,
    ADD COLUMN transcript_state text,
    ADD CONSTRAINT assistant_messages_audio_seconds_valid CHECK (audio_seconds IS NULL OR audio_seconds >= 0),
    ADD CONSTRAINT assistant_messages_transcript_state_valid CHECK (
        transcript_state IS NULL OR transcript_state IN ('PENDING', 'DONE', 'DOUBTFUL', 'TOO_LONG', 'LIMIT', 'FAILED', 'SKIPPED')),
    ADD CONSTRAINT assistant_messages_audio_only CHECK (
        kind = 'AUDIO' OR (audio_seconds IS NULL AND media IS NULL AND transcript_state IS NULL)),
    ADD CONSTRAINT assistant_messages_media_pending CHECK (media IS NULL OR transcript_state = 'PENDING'),
    ADD CONSTRAINT assistant_messages_media_size CHECK (media IS NULL OR octet_length(media::text) <= 8192);

ALTER TABLE assistant_usage
    ADD COLUMN transcriptions integer NOT NULL DEFAULT 0 CHECK (transcriptions >= 0),
    ADD COLUMN audio_seconds  integer NOT NULL DEFAULT 0 CHECK (audio_seconds >= 0);

-- +goose Down
ALTER TABLE assistant_usage DROP COLUMN audio_seconds, DROP COLUMN transcriptions;
ALTER TABLE assistant_messages
    DROP CONSTRAINT assistant_messages_media_size,
    DROP CONSTRAINT assistant_messages_media_pending,
    DROP CONSTRAINT assistant_messages_audio_only,
    DROP CONSTRAINT assistant_messages_transcript_state_valid,
    DROP CONSTRAINT assistant_messages_audio_seconds_valid,
    DROP COLUMN transcript_state,
    DROP COLUMN media,
    DROP COLUMN audio_seconds;
