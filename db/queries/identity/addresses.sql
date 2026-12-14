-- Addresses of an account (ADR-0030). Every query filters by the owner (user_id).

-- name: ListAddresses :many
SELECT id, user_id, kind, label, address_line, details, latitude, longitude, place_id, is_default, created_at, updated_at
FROM customer_addresses
WHERE user_id = $1
ORDER BY is_default DESC, created_at, id;

-- name: AddressByID :one
SELECT id, user_id, kind, label, address_line, details, latitude, longitude, place_id, is_default, created_at, updated_at
FROM customer_addresses
WHERE user_id = $1 AND id = $2;

-- name: InsertAddress :exec
INSERT INTO customer_addresses (id, user_id, kind, label, address_line, details, latitude, longitude, place_id,
    is_default, created_at, updated_at)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $11);

-- name: UpdateAddress :execrows
UPDATE customer_addresses
SET kind = $3, label = $4, address_line = $5, details = $6, latitude = $7, longitude = $8, place_id = $9,
    updated_at = $10
WHERE user_id = $1 AND id = $2;

-- name: DeleteAddress :execrows
DELETE FROM customer_addresses WHERE user_id = $1 AND id = $2;

-- name: ClearDefaultAddress :exec
-- First half of changing the default (the partial unique index allows one per account).
UPDATE customer_addresses SET is_default = false, updated_at = $2 WHERE user_id = $1 AND is_default;

-- name: SetDefaultAddress :execrows
UPDATE customer_addresses SET is_default = true, updated_at = $3 WHERE user_id = $1 AND id = $2;
