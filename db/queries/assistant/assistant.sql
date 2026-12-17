-- WhatsApp assistant (BOT1). Every query names the business.

-- name: LockCapacity :exec
SELECT pg_advisory_xact_lock(hashtextextended('assistant_channels.capacity', 0));

-- name: CountActiveChannels :one
SELECT count(*) FROM assistant_channels WHERE status <> 'REMOVED';

-- name: ActiveChannels :many
SELECT * FROM assistant_channels WHERE status <> 'REMOVED' ORDER BY business_id;

-- name: Channel :one
SELECT * FROM assistant_channels WHERE business_id = $1;

-- name: ChannelForUpdate :one
SELECT * FROM assistant_channels WHERE business_id = $1 FOR UPDATE;

-- name: UpsertChannel :exec
INSERT INTO assistant_channels (business_id, instance, status, phone, enabled, linked_at, terms_version,
    terms_accepted_by, terms_accepted_at, created_at, updated_at)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11)
ON CONFLICT (business_id) DO UPDATE SET
    instance = EXCLUDED.instance, status = EXCLUDED.status, phone = EXCLUDED.phone, enabled = EXCLUDED.enabled,
    linked_at = EXCLUDED.linked_at, terms_version = EXCLUDED.terms_version,
    terms_accepted_by = EXCLUDED.terms_accepted_by, terms_accepted_at = EXCLUDED.terms_accepted_at,
    updated_at = EXCLUDED.updated_at;

-- name: ContactForUpdate :one
SELECT * FROM assistant_contacts WHERE business_id = $1 AND phone = $2 FOR UPDATE;

-- name: UpsertContact :exec
INSERT INTO assistant_contacts (business_id, phone, notice_version, notice_sent_at, opted_out_at, created_at)
VALUES ($1, $2, $3, $4, $5, $6)
ON CONFLICT (business_id, phone) DO UPDATE SET
    notice_version = EXCLUDED.notice_version, notice_sent_at = EXCLUDED.notice_sent_at,
    opted_out_at = EXCLUDED.opted_out_at;

-- name: OpenConversationForUpdate :one
SELECT * FROM assistant_conversations
WHERE business_id = $1 AND customer_phone = $2 AND status <> 'CLOSED'
FOR UPDATE;

-- name: ConversationForUpdate :one
SELECT * FROM assistant_conversations WHERE business_id = $1 AND id = $2 FOR UPDATE;

-- name: CreateConversation :execrows
INSERT INTO assistant_conversations (id, business_id, customer_phone, status, opened_at, last_message_at)
VALUES ($1, $2, $3, $4, $5, $6)
ON CONFLICT (business_id, customer_phone) WHERE status <> 'CLOSED' DO NOTHING;

-- name: UpdateConversation :exec
UPDATE assistant_conversations
SET status = $3, last_message_at = $4, handed_off_at = $5, closed_at = $6
WHERE business_id = $1 AND id = $2;

-- name: InsertInbound :execrows
INSERT INTO assistant_messages (id, business_id, conversation_id, direction, kind, body, wa_message_id, status, created_at)
VALUES ($1, $2, $3, 'IN', $4, $5, $6, 'RECEIVED', $7)
ON CONFLICT (business_id, wa_message_id) WHERE direction = 'IN' DO NOTHING;

-- name: ReceivedMessages :many
SELECT * FROM assistant_messages
WHERE business_id = $1 AND conversation_id = $2 AND direction = 'IN' AND status = 'RECEIVED'
ORDER BY created_at, id;

-- name: MarkProcessed :exec
UPDATE assistant_messages SET status = 'PROCESSED', processed_at = @processed_at
WHERE business_id = @business_id AND id = ANY(@ids::uuid[]) AND direction = 'IN';

-- name: InsertOutbound :exec
INSERT INTO assistant_messages (id, business_id, conversation_id, direction, kind, body, buttons, status, created_at)
VALUES ($1, $2, $3, 'OUT', $4, $5, $6, 'PENDING', $7);

-- name: LockConversationSending :exec
SELECT pg_advisory_xact_lock(hashtextextended('assistant.send:' || sqlc.arg(conversation_id)::uuid::text, 0));

-- name: PendingOutbound :many
SELECT * FROM assistant_messages
WHERE business_id = $1 AND conversation_id = $2 AND direction = 'OUT' AND status = 'PENDING'
ORDER BY created_at, id;

-- name: SaveOutboundResult :exec
UPDATE assistant_messages SET status = $3, wa_message_id = $4, error_code = $5, sent_at = $6
WHERE business_id = $1 AND id = $2 AND direction = 'OUT';

-- name: CloseIdleConversations :execrows
UPDATE assistant_conversations SET status = 'CLOSED', closed_at = @now::timestamptz
WHERE status <> 'CLOSED' AND last_message_at < @before::timestamptz;

-- name: PurgeMessages :execrows
DELETE FROM assistant_messages WHERE created_at < $1;

-- name: PurgeConversations :execrows
DELETE FROM assistant_conversations
WHERE status = 'CLOSED' AND last_message_at < $1
  AND NOT EXISTS (
    SELECT 1 FROM assistant_messages
    WHERE assistant_messages.business_id = assistant_conversations.business_id
      AND assistant_messages.conversation_id = assistant_conversations.id);
