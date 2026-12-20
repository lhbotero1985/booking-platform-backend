-- Waitlist (ADR-0044). Every query of a business filters by business_id; the customer's own
-- entries by user_id.

-- name: InsertEntry :exec
INSERT INTO waitlist_entries (id, business_id, user_id, customer_id, service_id, professional_id, local_date,
    time_window, window_start_at, window_end_at, status, source, created_by, created_at, updated_at)
VALUES (@id, @business_id, sqlc.narg(user_id), sqlc.narg(customer_id), @service_id, sqlc.narg(professional_id), @local_date,
    @time_window, @window_start_at, @window_end_at, @status, @source, sqlc.narg(created_by), @created_at, @updated_at);

-- name: EntryForUpdate :one
SELECT * FROM waitlist_entries WHERE business_id = @business_id AND id = @id FOR UPDATE;

-- name: EntryOfUserForUpdate :one
SELECT * FROM waitlist_entries WHERE user_id = @user_id AND id = @id FOR UPDATE;

-- name: CloseEntry :exec
UPDATE waitlist_entries
SET status = @status, appointment_id = sqlc.narg(appointment_id), closed_at = @closed_at, updated_at = @updated_at
WHERE business_id = @business_id AND id = @id;

-- name: ActiveOfCustomer :many
SELECT * FROM waitlist_entries
WHERE business_id = @business_id AND status = 'ACTIVE'
  AND ((sqlc.narg(user_id)::uuid IS NOT NULL AND user_id = sqlc.narg(user_id)::uuid)
    OR (sqlc.narg(customer_id)::uuid IS NOT NULL AND customer_id = sqlc.narg(customer_id)::uuid))
ORDER BY created_at;

-- name: EntriesOfUser :many
SELECT * FROM waitlist_entries
WHERE user_id = @user_id AND status = 'ACTIVE'
ORDER BY created_at DESC
LIMIT @max_rows;

-- name: DayEntries :many
SELECT * FROM waitlist_entries
WHERE business_id = @business_id AND local_date = @local_date
ORDER BY created_at, id;

-- name: ActiveEntries :many
SELECT * FROM waitlist_entries
WHERE business_id = @business_id AND status = 'ACTIVE'
ORDER BY created_at, id
LIMIT 500;

-- name: OffersOf :many
SELECT * FROM waitlist_offers
WHERE business_id = @business_id AND entry_id = ANY(@entry_ids::uuid[]);

-- name: InsertOffer :execrows
INSERT INTO waitlist_offers (id, business_id, entry_id, professional_id, start_at, created_at)
VALUES (@id, @business_id, @entry_id, @professional_id, @start_at, @created_at)
ON CONFLICT (entry_id, professional_id, start_at) DO NOTHING;

-- name: OfferWithEntry :one
SELECT sqlc.embed(o), sqlc.embed(e)
FROM waitlist_offers o
JOIN waitlist_entries e ON e.business_id = o.business_id AND e.id = o.entry_id
WHERE o.business_id = @business_id AND o.id = @id;

-- name: BookedBy :many
SELECT * FROM waitlist_entries
WHERE business_id = @business_id AND status = 'ACTIVE' AND service_id = @service_id
  AND window_start_at <= @start_at AND window_end_at > @start_at
  AND ((sqlc.narg(user_id)::uuid IS NOT NULL AND user_id = sqlc.narg(user_id)::uuid)
    OR (sqlc.narg(customer_id)::uuid IS NOT NULL AND customer_id = sqlc.narg(customer_id)::uuid))
FOR UPDATE;

-- name: ExpireOver :execrows
UPDATE waitlist_entries
SET status = 'EXPIRED', closed_at = @now, updated_at = @now
WHERE status = 'ACTIVE' AND window_end_at <= @now;

-- name: PurgeClosed :execrows
DELETE FROM waitlist_entries WHERE closed_at IS NOT NULL AND closed_at < @before;

-- name: LockBusiness :exec
SELECT pg_advisory_xact_lock(hashtextextended('waitlist:' || @business_id::text, 0));

-- name: WaitlistMetrics :one
SELECT
    count(*)::int AS entries,
    count(*) FILTER (WHERE e.status = 'ACTIVE')::int AS active,
    count(*) FILTER (WHERE EXISTS (SELECT 1 FROM waitlist_offers o WHERE o.business_id = e.business_id AND o.entry_id = e.id))::int AS notified,
    count(*) FILTER (WHERE e.status = 'BOOKED')::int AS booked,
    count(*) FILTER (WHERE e.status = 'BOOKED' AND EXISTS (
        SELECT 1 FROM waitlist_offers o WHERE o.business_id = e.business_id AND o.entry_id = e.id AND o.created_at <= e.closed_at)
    )::int AS booked_after_notice,
    count(*) FILTER (WHERE e.status = 'EXPIRED')::int AS expired,
    count(*) FILTER (WHERE e.status = 'CANCELLED')::int AS canceled
FROM waitlist_entries e
WHERE e.business_id = @business_id;

-- Deleted account (ADR-0029): its own entries go; those the staff added for a customer of the
-- business stay with the business's record but lose the link to the account.
-- name: DeleteOffersOfAccount :exec
-- The offers made to a deleted account (their notices, addressed to it, go with them).
DELETE FROM waitlist_offers o USING waitlist_entries e
WHERE o.business_id = e.business_id AND o.entry_id = e.id AND e.user_id = @user_id;

-- name: DeleteEntriesOfAccount :exec
DELETE FROM waitlist_entries WHERE user_id = @user_id AND customer_id IS NULL;

-- name: UnlinkEntriesOfAccount :exec
UPDATE waitlist_entries SET user_id = NULL WHERE user_id = @user_id;
