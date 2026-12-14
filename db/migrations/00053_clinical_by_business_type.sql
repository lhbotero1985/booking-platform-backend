-- Booka Clinical by business type (CL3, ADR-0035): a type says whether it brings Booka Clinical
-- (HEALTH or AESTHETIC) and the profession it suggests; a business of such a type has the product
-- included in its subscription (demo and paid plans: ACTIVE while entitled, READ_ONLY otherwise).
-- clinical_products keeps the administrator's manual activation (ends_at) and now also marks a
-- business whose product came with its subscription (included, set at its first real use, so a
-- demo that never used it is not retained). A row is still never deleted.

-- +goose Up
ALTER TABLE business_types
    ADD COLUMN clinical text,
    ADD COLUMN clinical_profession text,
    ADD CONSTRAINT business_types_clinical_valid CHECK (clinical IN ('HEALTH', 'AESTHETIC')),
    ADD CONSTRAINT business_types_clinical_profession_valid CHECK (
        clinical_profession IS NULL OR (clinical IS NOT NULL AND clinical_profession ~ '^[A-Z_]{2,30}$'));

UPDATE business_types SET clinical = 'HEALTH', clinical_profession = 'MEDICINE' WHERE key IN ('consultorio-medico', 'medicina-estetica');
UPDATE business_types SET clinical = 'HEALTH', clinical_profession = 'DENTISTRY' WHERE key = 'odontologia';
UPDATE business_types SET clinical = 'HEALTH', clinical_profession = 'PHYSIOTHERAPY' WHERE key = 'fisioterapia';
UPDATE business_types SET clinical = 'HEALTH', clinical_profession = 'PSYCHOLOGY' WHERE key = 'psicologia';
UPDATE business_types SET clinical = 'HEALTH', clinical_profession = 'NUTRITION' WHERE key = 'nutricion';
UPDATE business_types SET clinical = 'AESTHETIC', clinical_profession = 'AESTHETICS' WHERE key = 'estetica';

ALTER TABLE clinical_products
    ALTER COLUMN ends_at DROP NOT NULL,
    ADD COLUMN included boolean NOT NULL DEFAULT false,
    ADD CONSTRAINT clinical_products_included_or_ends CHECK (included OR ends_at IS NOT NULL);

-- +goose Down
UPDATE clinical_products SET ends_at = since WHERE ends_at IS NULL;
ALTER TABLE clinical_products
    DROP CONSTRAINT clinical_products_included_or_ends,
    DROP COLUMN included,
    ALTER COLUMN ends_at SET NOT NULL;
ALTER TABLE business_types
    DROP CONSTRAINT business_types_clinical_profession_valid,
    DROP CONSTRAINT business_types_clinical_valid,
    DROP COLUMN clinical_profession,
    DROP COLUMN clinical;
