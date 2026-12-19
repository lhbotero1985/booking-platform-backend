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
