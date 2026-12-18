-- BOT7 M5 (ADR-0041): a Meta number is unique among the active channels only, so a number a
-- business unlinked (its channel REMOVED keeps the phone number id) can be linked to another.

-- +goose Up
ALTER TABLE assistant_channels DROP CONSTRAINT assistant_channels_phone_number_id_unique;
CREATE UNIQUE INDEX assistant_channels_phone_number_id_active_idx ON assistant_channels (phone_number_id)
    WHERE status <> 'REMOVED';

-- +goose Down
DROP INDEX assistant_channels_phone_number_id_active_idx;
DELETE FROM assistant_channels c WHERE c.status = 'REMOVED' AND c.phone_number_id IS NOT NULL
    AND EXISTS (SELECT 1 FROM assistant_channels o WHERE o.phone_number_id = c.phone_number_id AND o.business_id <> c.business_id);
ALTER TABLE assistant_channels ADD CONSTRAINT assistant_channels_phone_number_id_unique UNIQUE (phone_number_id);
