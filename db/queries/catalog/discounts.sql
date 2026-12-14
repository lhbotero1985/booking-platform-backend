-- Discounts on services (ADR-0032). Every query is scoped by business_id (ADR-0007).

-- name: InsertDiscount :exec
INSERT INTO service_discounts (id, business_id, name, percent, starts_on, ends_on, weekdays, ended_at,
                               created_at, updated_at)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10);

-- name: UpdateDiscount :exec
UPDATE service_discounts
SET name = $3, percent = $4, starts_on = $5, ends_on = $6, weekdays = $7, ended_at = $8, updated_at = $9
WHERE business_id = $1 AND id = $2;

-- name: DeleteDiscountServices :exec
DELETE FROM service_discount_services WHERE business_id = $1 AND discount_id = $2;

-- name: InsertDiscountService :exec
-- The period and ended flag are copies of the discount's, for the exclusion constraint.
INSERT INTO service_discount_services (business_id, discount_id, service_id, period, ended)
VALUES (sqlc.arg(business_id), sqlc.arg(discount_id), sqlc.arg(service_id),
        daterange(sqlc.arg(starts_on)::date, sqlc.arg(ends_on)::date, '[]'), sqlc.arg(ended));

-- name: DiscountByID :one
SELECT d.id, d.business_id, d.name, d.percent, d.starts_on, d.ends_on, d.weekdays, d.ended_at, d.created_at,
       d.updated_at,
       ARRAY(SELECT s.service_id FROM service_discount_services s WHERE s.discount_id = d.id ORDER BY s.service_id)::uuid[] AS service_ids
FROM service_discounts d
WHERE d.business_id = $1 AND d.id = $2;

-- name: ListDiscounts :many
SELECT d.id, d.business_id, d.name, d.percent, d.starts_on, d.ends_on, d.weekdays, d.ended_at, d.created_at,
       d.updated_at,
       ARRAY(SELECT s.service_id FROM service_discount_services s WHERE s.discount_id = d.id ORDER BY s.service_id)::uuid[] AS service_ids
FROM service_discounts d
WHERE d.business_id = $1
ORDER BY d.starts_on DESC, d.created_at DESC, d.id;

-- name: DiscountsOn :many
-- The discounts not ended of a business whose period and weekdays include the day.
SELECT d.id, d.business_id, d.name, d.percent, d.starts_on, d.ends_on, d.weekdays, d.ended_at, d.created_at,
       d.updated_at,
       ARRAY(SELECT s.service_id FROM service_discount_services s WHERE s.discount_id = d.id ORDER BY s.service_id)::uuid[] AS service_ids
FROM service_discounts d
WHERE d.business_id = sqlc.arg(business_id) AND d.ended_at IS NULL
  AND sqlc.arg(day)::date BETWEEN d.starts_on AND d.ends_on
  AND d.weekdays & (1 << extract(dow FROM sqlc.arg(day)::date)::int) <> 0;

-- name: DiscountedAmong :many
-- Businesses (all on the same local day) with an ACTIVE service on discount that day.
SELECT DISTINCT s.business_id
FROM service_discount_services s
JOIN service_discounts d ON d.business_id = s.business_id AND d.id = s.discount_id
JOIN services v ON v.business_id = s.business_id AND v.id = s.service_id AND v.status = 'ACTIVE'
WHERE s.business_id = ANY(sqlc.arg(business_ids)::uuid[]) AND NOT s.ended
  AND s.period @> sqlc.arg(day)::date
  AND d.weekdays & (1 << extract(dow FROM sqlc.arg(day)::date)::int) <> 0;
