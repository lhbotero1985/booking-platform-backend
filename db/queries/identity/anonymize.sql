-- Anonymization of an account whose deletion is due (ADR-0029, T3), inside the caller's
-- transaction (the other modules anonymize their rows in the same one).

-- name: DeletionsDue :many
SELECT id FROM users
WHERE status = 'PENDING_DELETION' AND deletion_requested_at <= sqlc.arg(cutoff)::timestamptz
ORDER BY deletion_requested_at
LIMIT sqlc.arg(max_rows);

-- name: LockPendingDeletion :one
-- The account, locked, if its deletion is still due (a reactivation in between skips it).
SELECT id FROM users
WHERE id = $1 AND status = 'PENDING_DELETION' AND deletion_requested_at <= sqlc.arg(cutoff)::timestamptz
FOR UPDATE;

-- name: AnonymizeUser :exec
-- No name, email, phone nor usable password: the row stays for the history (appointments,
-- reviews and audit point to it). The email is freed: the person may create a new account.
UPDATE users SET status = 'DELETED', email = 'deleted-' || id::text || '@deleted.invalid', full_name = 'Cuenta eliminada',
    phone = NULL, password_hash = '$argon2id$deleted', is_platform_admin = false, email_verified_at = NULL,
    deactivated_at = NULL, deletion_requested_at = NULL, updated_at = $2
WHERE id = $1;

-- name: DeleteSessionsOfUser :exec
DELETE FROM sessions WHERE user_id = $1;

-- name: DeleteVerificationTokensOfUser :exec
DELETE FROM email_verification_tokens WHERE user_id = $1;

-- name: DeletePasswordResetTokensOfUser :exec
DELETE FROM password_reset_tokens WHERE user_id = $1;

-- name: DeleteAddressesOfUser :exec
DELETE FROM customer_addresses WHERE user_id = $1;

-- name: RevokeMembershipsOfUser :exec
UPDATE memberships SET status = 'REVOKED', updated_at = $2 WHERE user_id = $1 AND status = 'ACTIVE';

-- name: ScheduleDeletionOfInactive :many
-- Accounts deactivated at or before cutoff (24 months, T4): their 30 days before the deletion
-- start now, like a deletion the owner asked for.
UPDATE users SET status = 'PENDING_DELETION', deactivated_at = NULL, deletion_requested_at = sqlc.arg(now), updated_at = sqlc.arg(now)
WHERE id IN (
    SELECT u.id FROM users u
    WHERE u.status = 'DEACTIVATED' AND u.deactivated_at <= sqlc.arg(cutoff)::timestamptz
    ORDER BY u.deactivated_at
    LIMIT sqlc.arg(max_rows)
    FOR UPDATE SKIP LOCKED)
RETURNING id;
