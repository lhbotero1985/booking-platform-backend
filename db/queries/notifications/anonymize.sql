-- Anonymization of a deleted account (ADR-0029, T3), inside the caller's transaction: the
-- messages addressed to it (its phone or email) and its links; its preferences.

-- name: DeleteActionTokensOfAccount :exec
DELETE FROM appointment_action_tokens t
USING notification_messages m, appointments a
WHERE t.message_id = m.id AND m.business_id = a.business_id AND m.appointment_id = a.id
  AND ((m.recipient_role = 'CUSTOMER' AND a.customer_user_id = sqlc.arg(user_id))
    OR (m.recipient_role = 'PROFESSIONAL' AND m.professional_id IN (SELECT p.id FROM professionals p WHERE p.user_id = sqlc.arg(user_id))));

-- name: DeleteMessagesOfAccount :exec
DELETE FROM notification_messages m
USING appointments a
WHERE m.business_id = a.business_id AND m.appointment_id = a.id
  AND ((m.recipient_role = 'CUSTOMER' AND a.customer_user_id = sqlc.arg(user_id))
    OR (m.recipient_role = 'PROFESSIONAL' AND m.professional_id IN (SELECT p.id FROM professionals p WHERE p.user_id = sqlc.arg(user_id))));

-- name: DeleteCustomerPreferencesOfAccount :exec
DELETE FROM customer_notification_preferences WHERE user_id = $1;
