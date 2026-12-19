-- Loyalty programs (FID-1, ADR-0043). Always scoped by business.

-- name: ProgramByBusiness :one
SELECT business_id, stamps_required, earn_all, reward_all, active, activated_at, created_at, updated_at
FROM loyalty_programs
WHERE business_id = $1;

-- name: ProgramServices :many
SELECT kind, service_id
FROM loyalty_program_services
WHERE business_id = $1
ORDER BY kind, service_id;

-- name: UpsertProgram :exec
INSERT INTO loyalty_programs (business_id, stamps_required, earn_all, reward_all, active, activated_at, created_at, updated_at)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8)
ON CONFLICT (business_id) DO UPDATE SET
    stamps_required = EXCLUDED.stamps_required,
    earn_all        = EXCLUDED.earn_all,
    reward_all      = EXCLUDED.reward_all,
    active          = EXCLUDED.active,
    activated_at    = EXCLUDED.activated_at,
    updated_at      = EXCLUDED.updated_at;

-- name: DeleteProgramServices :exec
DELETE FROM loyalty_program_services WHERE business_id = $1;

-- name: InsertProgramServices :exec
INSERT INTO loyalty_program_services (business_id, kind, service_id)
SELECT sqlc.arg(business_id)::uuid, sqlc.arg(kind)::text, unnest(sqlc.arg(service_ids)::uuid[]);
