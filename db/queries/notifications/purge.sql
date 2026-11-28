-- Deletion of a business whose retention ended (ADR-0025): this module's rows, inside the
-- caller's transaction.

-- name: PurgeActionTokens :exec
DELETE FROM appointment_action_tokens WHERE business_id = $1;

-- name: PurgeNotificationMessages :exec
DELETE FROM notification_messages WHERE business_id = $1;
