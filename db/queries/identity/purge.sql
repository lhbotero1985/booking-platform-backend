-- Deletion of a business whose retention ended (ADR-0025): this module's rows, inside the
-- caller's transaction.

-- name: PurgeMemberships :exec
DELETE FROM memberships WHERE business_id = $1;
