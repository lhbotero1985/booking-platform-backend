-- WhatsApp assistant (BOT1). Every query names the business.

-- name: LockCapacity :exec
SELECT pg_advisory_xact_lock(hashtextextended('assistant_channels.capacity', 0));

-- name: CountActiveChannels :one
-- Only Evolution numbers take an instance of the server (ASSISTANT_MAX_INSTANCES, ADR-0041 §6).
SELECT count(*) FROM assistant_channels WHERE status <> 'REMOVED' AND provider = 'evolution';

-- name: ActiveChannels :many
SELECT * FROM assistant_channels WHERE status <> 'REMOVED' ORDER BY business_id;

-- name: Channel :one
SELECT * FROM assistant_channels WHERE business_id = $1;

-- name: ChannelByPhoneNumberID :one
-- The active channel of a Meta number (BOT7): the webhook names the number, not the business.
SELECT * FROM assistant_channels WHERE phone_number_id = $1 AND provider = 'meta' AND status <> 'REMOVED';

-- name: ChannelForUpdate :one
SELECT * FROM assistant_channels WHERE business_id = $1 FOR UPDATE;

-- name: UpsertChannel :exec
INSERT INTO assistant_channels (business_id, instance, status, phone, enabled, linked_at, terms_version,
    terms_accepted_by, terms_accepted_at, created_at, updated_at, provider, phone_number_id, waba_id)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14)
ON CONFLICT (business_id) DO UPDATE SET
    instance = EXCLUDED.instance, provider = EXCLUDED.provider, phone_number_id = EXCLUDED.phone_number_id,
    waba_id = EXCLUDED.waba_id, status = EXCLUDED.status, phone = EXCLUDED.phone, enabled = EXCLUDED.enabled,
    linked_at = EXCLUDED.linked_at, terms_version = EXCLUDED.terms_version,
    terms_accepted_by = EXCLUDED.terms_accepted_by, terms_accepted_at = EXCLUDED.terms_accepted_at,
    updated_at = EXCLUDED.updated_at;

-- name: ContactForUpdate :one
SELECT * FROM assistant_contacts WHERE business_id = $1 AND phone = $2 FOR UPDATE;

-- name: UpsertContact :exec
INSERT INTO assistant_contacts (business_id, phone, notice_version, notice_sent_at, opted_out_at, created_at, limit_reply_at)
VALUES ($1, $2, $3, $4, $5, $6, $7)
ON CONFLICT (business_id, phone) DO UPDATE SET
    notice_version = EXCLUDED.notice_version, notice_sent_at = EXCLUDED.notice_sent_at,
    opted_out_at = EXCLUDED.opted_out_at, limit_reply_at = EXCLUDED.limit_reply_at;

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
SET status = $3, last_message_at = $4, handed_off_at = $5, closed_at = $6, busy_until = $7,
    taken_by = $8, taken_by_name = $9, taken_at = $10, handoff_notified_at = $11
WHERE business_id = $1 AND id = $2;

-- name: Conversation :one
SELECT * FROM assistant_conversations WHERE business_id = $1 AND id = $2;

-- name: InboxConversations :many
-- The team's inbox (BOT4): conversations of the business in the given states, the most recent
-- first, after a cursor (last_message_at, id), with their last message.
SELECT c.*, COALESCE(lm.direction, '')::text AS last_direction, COALESCE(lm.kind, '')::text AS last_kind,
       COALESCE(lm.body, '')::text AS last_body,
       (lm.author_user_id IS NOT NULL)::boolean AS last_by_staff
FROM assistant_conversations c
LEFT JOIN LATERAL (
    SELECT m.direction, m.kind, m.body, m.author_user_id FROM assistant_messages m
    WHERE m.business_id = c.business_id AND m.conversation_id = c.id
    ORDER BY m.created_at DESC, m.id DESC
    LIMIT 1
) lm ON true
WHERE c.business_id = @business_id
  AND c.status = ANY (@statuses::text[])
  AND (sqlc.narg(before_at)::timestamptz IS NULL
       OR (c.last_message_at, c.id) < (sqlc.narg(before_at)::timestamptz, sqlc.narg(before_id)::uuid))
ORDER BY c.last_message_at DESC, c.id DESC
LIMIT @max_rows;

-- name: CountWaiting :one
-- Conversations passed to a person that no one of the team took yet.
SELECT count(*) FROM assistant_conversations WHERE business_id = $1 AND status = 'HUMAN' AND taken_by IS NULL;

-- name: InsertInbound :execrows
INSERT INTO assistant_messages (id, business_id, conversation_id, direction, kind, body, wa_message_id, status, created_at,
                                audio_seconds, media, transcript_state)
VALUES ($1, $2, $3, 'IN', $4, $5, $6, 'RECEIVED', $7, $8, $9, $10)
ON CONFLICT (business_id, wa_message_id) WHERE direction = 'IN' DO NOTHING;

-- name: ReceivedMessages :many
SELECT * FROM assistant_messages
WHERE business_id = $1 AND conversation_id = $2 AND direction = 'IN' AND status = 'RECEIVED'
ORDER BY created_at, id;

-- name: MarkProcessed :exec
-- The reference to download a voice note goes with the processing; one not transcribed by then is
-- SKIPPED (BOT2a).
UPDATE assistant_messages SET status = 'PROCESSED', processed_at = @processed_at, media = NULL,
    transcript_state = CASE WHEN transcript_state = 'PENDING' THEN 'SKIPPED' ELSE transcript_state END
WHERE business_id = @business_id AND id = ANY(@ids::uuid[]) AND direction = 'IN';

-- name: InsertOutbound :exec
INSERT INTO assistant_messages (id, business_id, conversation_id, direction, kind, body, buttons, status, created_at,
                                author_user_id, author_name)
VALUES ($1, $2, $3, 'OUT', $4, $5, $6, 'PENDING', $7, $8, $9);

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

-- name: RecentMessages :many
-- The last messages of a conversation for the model's history (newest first; the caller reverses).
SELECT * FROM assistant_messages
WHERE business_id = $1 AND conversation_id = $2
ORDER BY created_at DESC, id DESC
LIMIT $3;

-- name: CountInboundSince :one
-- Messages a number sent to the business since a time, in any conversation (hourly cap).
SELECT count(*) FROM assistant_messages m
JOIN assistant_conversations c ON c.business_id = m.business_id AND c.id = m.conversation_id
WHERE m.business_id = $1 AND c.customer_phone = $2 AND m.direction = 'IN' AND m.created_at >= $3;

-- name: SaveTranscript :execrows
-- The text of a voice note (BOT2a), once: only while it waits to be transcribed and processed.
-- Its length is kept when the event did not report it (Meta: read from the audio, BOT7).
UPDATE assistant_messages SET body = @body, transcript_state = @transcript_state, media = NULL,
    audio_seconds = CASE WHEN coalesce(audio_seconds, 0) = 0 THEN @audio_seconds::integer ELSE audio_seconds END
WHERE business_id = @business_id AND id = @id AND direction = 'IN' AND kind = 'AUDIO'
  AND status = 'RECEIVED' AND transcript_state = 'PENDING';

-- name: CountTranscribedSince :one
-- Voice notes of a number transcribed since a time, in any conversation (hourly cap, BOT2a).
SELECT count(*) FROM assistant_messages m
JOIN assistant_conversations c ON c.business_id = m.business_id AND c.id = m.conversation_id
WHERE m.business_id = $1 AND c.customer_phone = $2 AND m.direction = 'IN' AND m.kind = 'AUDIO'
  AND m.transcript_state IN ('DONE', 'DOUBTFUL') AND m.created_at >= $3;

-- name: AddUsage :exec
INSERT INTO assistant_usage AS u (business_id, month, replies, failures, tool_calls, input_tokens, output_tokens, cache_read_tokens, cache_write_tokens,
                                  transcriptions, audio_seconds, messages)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12)
ON CONFLICT (business_id, month) DO UPDATE SET
    messages = u.messages + EXCLUDED.messages,
    transcriptions = u.transcriptions + EXCLUDED.transcriptions,
    audio_seconds = u.audio_seconds + EXCLUDED.audio_seconds,
    replies = u.replies + EXCLUDED.replies,
    failures = u.failures + EXCLUDED.failures,
    tool_calls = u.tool_calls + EXCLUDED.tool_calls,
    input_tokens = u.input_tokens + EXCLUDED.input_tokens,
    output_tokens = u.output_tokens + EXCLUDED.output_tokens,
    cache_read_tokens = u.cache_read_tokens + EXCLUDED.cache_read_tokens,
    cache_write_tokens = u.cache_write_tokens + EXCLUDED.cache_write_tokens;

-- Caps of the plan (phase PG).
-- name: UsageMessages :one
SELECT COALESCE((SELECT messages FROM assistant_usage WHERE business_id = $1 AND month = $2), 0)::integer;

-- name: ClaimLimitNotice :execrows
INSERT INTO assistant_usage AS u (business_id, month, limit_notified_at) VALUES ($1, $2, $3)
ON CONFLICT (business_id, month) DO UPDATE SET limit_notified_at = EXCLUDED.limit_notified_at
WHERE u.limit_notified_at IS NULL;

-- name: FreeLimitNotice :exec
UPDATE assistant_usage SET limit_notified_at = NULL WHERE business_id = $1 AND month = $2 AND limit_notified_at = $3;

-- Proposals (BOT3).
-- name: InsertProposal :exec
INSERT INTO assistant_proposals (id, business_id, conversation_id, customer_phone, kind, service_id, professional_id,
    appointment_id, start_at, customer_name, summary, expires_at, created_at, use_loyalty_reward, waitlist_date, waitlist_window)
VALUES (@id, @business_id, @conversation_id, @customer_phone, @kind, @service_id, @professional_id,
    @appointment_id, @start_at, @customer_name, @summary, @expires_at, @created_at, @use_loyalty_reward, @waitlist_date, @waitlist_window);

-- name: ProposalForUpdate :one
SELECT * FROM assistant_proposals WHERE business_id = @business_id AND id = @id FOR UPDATE;

-- name: CloseProposal :exec
UPDATE assistant_proposals SET used_at = @used_at, result = @result, error_code = @error_code, appointment_id = @appointment_id
WHERE business_id = @business_id AND id = @id AND used_at IS NULL;

-- name: ReplaceOpenProposals :execrows
UPDATE assistant_proposals SET used_at = @used_at, result = 'REPLACED'
WHERE business_id = @business_id AND conversation_id = @conversation_id AND used_at IS NULL;

-- name: MetaCredentials :one
-- The sealed Meta credentials of a business that connected its own number (BOT7 M4).
SELECT * FROM assistant_meta_credentials WHERE business_id = $1;

-- name: UpsertMetaCredentials :exec
INSERT INTO assistant_meta_credentials (business_id, token, pin, key_version, created_at, updated_at)
VALUES ($1, $2, $3, $4, $5, $6)
ON CONFLICT (business_id) DO UPDATE SET token = EXCLUDED.token, pin = EXCLUDED.pin,
    key_version = EXCLUDED.key_version, updated_at = EXCLUDED.updated_at;

-- name: DeleteMetaCredentials :exec
DELETE FROM assistant_meta_credentials WHERE business_id = $1;
