-- Photo of a professional (task M2, decision of the user 2026-11-28): the profile picture that
-- customers see when they choose who serves them; the professional itself or the OWNER uploads it.

-- +goose Up
ALTER TABLE professionals
    ADD COLUMN photo_key text,
    ADD CONSTRAINT professionals_photo_key_valid CHECK (photo_key ~ '^photos/[0-9a-f-]{36}/[0-9a-f-]{36}\.(jpg|png)$');

-- +goose Down
ALTER TABLE professionals DROP CONSTRAINT professionals_photo_key_valid, DROP COLUMN photo_key;
