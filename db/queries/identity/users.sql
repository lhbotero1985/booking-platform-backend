-- name: CreateUser :one
INSERT INTO users (id, email, phone, password_hash, full_name, status, locale)
VALUES ($1, $2, $3, $4, $5, $6, $7)
RETURNING *;

-- name: GetUserByID :one
SELECT * FROM users WHERE id = $1;

-- name: GetUserByEmail :one
-- citext: comparison is case-insensitive.
SELECT * FROM users WHERE email = $1;

-- name: UpdateUserPasswordHash :exec
UPDATE users SET password_hash = $2, updated_at = now() WHERE id = $1;

-- name: UpdateUserPhone :exec
UPDATE users SET phone = $2, updated_at = now() WHERE id = $1;

-- name: UpdateUserFullName :exec
UPDATE users SET full_name = $2, updated_at = now() WHERE id = $1;

-- name: UpdateUserStatus :exec
UPDATE users SET status = $2, updated_at = now() WHERE id = $1;

-- name: SetUserPlatformAdmin :exec
-- Only through the operator command "api admin" (no HTTP endpoint grants this flag).
UPDATE users SET is_platform_admin = $2, updated_at = now() WHERE id = $1;

-- name: LockUser :one
-- Serializes per-user decisions (one self-service demo per account) inside a transaction.
SELECT id FROM users WHERE id = $1 FOR UPDATE;

-- name: DeactivateUser :execrows
-- The owner's pause of the account (ADR-0029, T2): only from ACTIVE.
UPDATE users SET status = 'DEACTIVATED', deactivated_at = $2, updated_at = $2 WHERE id = $1 AND status = 'ACTIVE';

-- name: ReopenUser :execrows
-- Back from the pause or from a deletion not done yet (ADR-0029, T2 and T3).
UPDATE users SET status = 'ACTIVE', deactivated_at = NULL, deletion_requested_at = NULL, updated_at = $2
WHERE id = $1 AND status IN ('DEACTIVATED', 'PENDING_DELETION');

-- name: RequestUserDeletion :execrows
-- The owner asks to delete the account (ADR-0029, T3): only from ACTIVE; 30 days to come back.
UPDATE users SET status = 'PENDING_DELETION', deletion_requested_at = $2, updated_at = $2
WHERE id = $1 AND status = 'ACTIVE';
