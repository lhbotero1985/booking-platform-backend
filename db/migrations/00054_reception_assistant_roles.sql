-- Reception and assistant roles (CL5, ADR-0035): staff without a professional profile (no
-- services, not bookable, not public, outside the plan's limit) who manage the whole agenda; in
-- Booka Clinical, reception is ADMINISTRATIVE and the assistant ASSISTANT.

-- +goose Up
ALTER TABLE memberships DROP CONSTRAINT memberships_role_valid;
ALTER TABLE memberships ADD CONSTRAINT memberships_role_valid CHECK (role IN ('OWNER', 'PROFESSIONAL', 'RECEPTION', 'ASSISTANT'));

-- +goose Down
-- Refused while a membership has one of the new roles.
ALTER TABLE memberships DROP CONSTRAINT memberships_role_valid;
ALTER TABLE memberships ADD CONSTRAINT memberships_role_valid CHECK (role IN ('OWNER', 'PROFESSIONAL'));
