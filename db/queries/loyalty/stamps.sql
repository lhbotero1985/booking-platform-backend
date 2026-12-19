-- Loyalty cards, stamps and rewards (FID-2, ADR-0043). Always scoped by business.

-- name: EnsureCard :exec
INSERT INTO loyalty_cards (business_id, customer_id, created_at, updated_at)
VALUES ($1, $2, $3, $3)
ON CONFLICT (business_id, customer_id) DO NOTHING;

-- name: LockCard :one
SELECT business_id, customer_id, stamps, total_stamps, created_at, updated_at
FROM loyalty_cards
WHERE business_id = $1 AND customer_id = $2
FOR UPDATE;

-- name: UpdateCard :exec
UPDATE loyalty_cards
SET stamps = $3, total_stamps = $4, updated_at = $5
WHERE business_id = $1 AND customer_id = $2;

-- name: InsertAppointmentStamp :execrows
INSERT INTO loyalty_stamps (id, business_id, customer_id, appointment_id, delta, created_at)
VALUES ($1, $2, $3, $4, 1, $5)
ON CONFLICT (appointment_id) WHERE appointment_id IS NOT NULL DO NOTHING;

-- name: InsertReward :exec
INSERT INTO loyalty_rewards (id, business_id, customer_id, status, earned_at, updated_at)
VALUES ($1, $2, $3, 'AVAILABLE', $4, $4);

-- name: CardsReaching :many
SELECT customer_id
FROM loyalty_cards
WHERE business_id = $1 AND stamps >= sqlc.arg(required)::integer
ORDER BY customer_id;

-- name: ReserveReward :execrows
-- The oldest available reward of the customer goes to the free appointment (FID-3); the card is
-- already locked by the caller.
UPDATE loyalty_rewards
SET status = 'RESERVED', appointment_id = sqlc.arg(appointment_id)::uuid, updated_at = sqlc.arg(now)::timestamptz
WHERE id = (
    SELECT r.id FROM loyalty_rewards r
    WHERE r.business_id = sqlc.arg(business_id) AND r.customer_id = sqlc.arg(customer_id) AND r.status = 'AVAILABLE'
    ORDER BY r.earned_at, r.id
    LIMIT 1
    FOR UPDATE);

-- name: RedeemReward :execrows
UPDATE loyalty_rewards
SET status = 'REDEEMED', redeemed_at = sqlc.arg(now)::timestamptz, updated_at = sqlc.arg(now)::timestamptz
WHERE business_id = sqlc.arg(business_id) AND appointment_id = sqlc.arg(appointment_id)::uuid AND status = 'RESERVED';

-- name: ReleaseReward :execrows
UPDATE loyalty_rewards
SET status = 'AVAILABLE', appointment_id = NULL, updated_at = sqlc.arg(now)::timestamptz
WHERE business_id = sqlc.arg(business_id) AND appointment_id = sqlc.arg(appointment_id)::uuid AND status = 'RESERVED';

-- name: CardSummaries :many
-- FID-4: the cards of several customer records (their ids are unique across businesses) with
-- their rewards by status.
SELECT c.business_id, c.customer_id, c.stamps, c.total_stamps,
       (count(r.id) FILTER (WHERE r.status = 'AVAILABLE'))::integer AS available,
       (count(r.id) FILTER (WHERE r.status = 'RESERVED'))::integer AS reserved,
       (count(r.id) FILTER (WHERE r.status = 'REDEEMED'))::integer AS redeemed
FROM loyalty_cards c
LEFT JOIN loyalty_rewards r ON r.business_id = c.business_id AND r.customer_id = c.customer_id
WHERE c.customer_id = ANY(sqlc.arg(customer_ids)::uuid[])
GROUP BY c.business_id, c.customer_id, c.stamps, c.total_stamps
ORDER BY c.business_id;

-- name: StampHistory :many
SELECT id, delta, reason, appointment_id, created_by, created_at
FROM loyalty_stamps
WHERE business_id = sqlc.arg(business_id) AND customer_id = sqlc.arg(customer_id)
ORDER BY created_at DESC, id DESC
LIMIT sqlc.arg(max_rows);

-- name: InsertManualStamp :exec
INSERT INTO loyalty_stamps (id, business_id, customer_id, delta, reason, created_by, created_at)
VALUES (sqlc.arg(id), sqlc.arg(business_id), sqlc.arg(customer_id), sqlc.arg(delta), sqlc.arg(reason), sqlc.arg(created_by), sqlc.arg(created_at));
