-- Anonymization of a deleted account (ADR-0029, T3), inside the caller's transaction: its
-- profiles stay (the appointments point to them) as "Profesional anterior", inactive, without
-- photo, presentation, portfolio nor schedule.

-- name: ImageKeysOfAccount :many
-- The files to delete after the commit.
SELECT p.photo_key::text AS key FROM professionals p WHERE p.user_id = $1 AND p.photo_key IS NOT NULL
UNION ALL
SELECT i.storage_key FROM professional_portfolio_images i
JOIN professionals p ON p.business_id = i.business_id AND p.id = i.professional_id
WHERE p.user_id = $1;

-- name: DeletePortfolioOfAccount :exec
DELETE FROM professional_portfolio_images i USING professionals p
WHERE p.business_id = i.business_id AND p.id = i.professional_id AND p.user_id = $1;

-- name: DeleteBreaksOfAccount :exec
DELETE FROM professional_breaks b USING professionals p
WHERE p.business_id = b.business_id AND p.id = b.professional_id AND p.user_id = $1;

-- name: DeleteWorkingHoursOfAccount :exec
DELETE FROM professional_working_hours w USING professionals p
WHERE p.business_id = w.business_id AND p.id = w.professional_id AND p.user_id = $1;

-- name: AnonymizeProfessionalsOfAccount :exec
UPDATE professionals SET display_name = 'Profesional anterior', bio = '', photo_key = NULL, status = 'INACTIVE', updated_at = $2
WHERE user_id = $1;
