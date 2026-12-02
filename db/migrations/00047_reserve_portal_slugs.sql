-- +goose Up
-- The business portal publishes /cliente, /reportes, /pagos/resultado and /eliminar-cuenta at the
-- site root, where each business has its public page (frontend ADR-F006, proposal P-14). Those
-- words are now reserved (businesses/domain reservedSlugs); a business that already took one gets
-- a free slug made of the word and the start of its id, so the portal page no longer hides it.
UPDATE businesses
SET slug = slug::text || '-' || left(replace(id::text, '-', ''), 12),
    updated_at = now()
WHERE slug::text IN ('cliente', 'reportes', 'pagos', 'eliminar-cuenta');

-- +goose Down
-- Nothing to undo: the old slugs are reserved and the new ones stay valid.
SELECT 1;
