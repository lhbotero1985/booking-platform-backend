-- Booka Clínica product (C1.5, ADR-0034). Rows are never deleted.

-- name: ClinicalProduct :one
SELECT business_id, since, ends_at, included, created_at, updated_at, updated_by
FROM clinical_products
WHERE business_id = $1;

-- name: ClinicalProductForUpdate :one
SELECT business_id, since, ends_at, included, created_at, updated_at, updated_by
FROM clinical_products
WHERE business_id = $1
FOR UPDATE;

-- name: SaveClinicalProduct :exec
INSERT INTO clinical_products (business_id, since, ends_at, included, created_at, updated_at, updated_by)
VALUES (@business_id, @since, sqlc.narg(ends_at), @included, @updated_at, @updated_at, @updated_by)
ON CONFLICT (business_id) DO UPDATE
SET ends_at = EXCLUDED.ends_at, included = EXCLUDED.included, updated_at = EXCLUDED.updated_at, updated_by = EXCLUDED.updated_by;

-- name: MarkClinicalIncluded :execrows
-- The first real use of Booka Clinical included in the subscription (CL3): the row exists from then
-- on (retention), marked included. Idempotent: 0 rows when it already was.
INSERT INTO clinical_products (business_id, since, ends_at, included, created_at, updated_at, updated_by)
VALUES (@business_id, @now, NULL, true, @now, @now, NULL)
ON CONFLICT (business_id) DO UPDATE SET included = true, updated_at = EXCLUDED.updated_at
WHERE NOT clinical_products.included;

-- name: ClinicalBusinessesAmong :many
-- The businesses of the list that ever had the product (kept by the retention).
SELECT business_id FROM clinical_products
WHERE business_id = ANY(sqlc.arg(business_ids)::uuid[]);
