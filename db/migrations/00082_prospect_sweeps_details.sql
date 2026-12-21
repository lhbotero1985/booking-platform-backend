-- Prospecting: daily details-only runs (Google caps Place Details per day).

-- +goose Up
ALTER TABLE prospect_sweeps DROP CONSTRAINT prospect_sweeps_trigger;
ALTER TABLE prospect_sweeps ADD CONSTRAINT prospect_sweeps_trigger CHECK (trigger IN ('SCHEDULED', 'MANUAL', 'DETAILS'));

-- +goose Down
DELETE FROM prospect_sweeps WHERE trigger = 'DETAILS';
ALTER TABLE prospect_sweeps DROP CONSTRAINT prospect_sweeps_trigger;
ALTER TABLE prospect_sweeps ADD CONSTRAINT prospect_sweeps_trigger CHECK (trigger IN ('SCHEDULED', 'MANUAL'));
