-- The administrator's metrics of businesses (phase 12, ADR-0027): what exists now.

-- name: BusinessesByStatus :many
SELECT status, count(*)::bigint AS businesses FROM businesses GROUP BY status;

-- name: BusinessesByType :many
-- Every type (active or not) with its businesses; a business counts in each of its types.
SELECT t.key, t.name, t.active, count(b.id)::bigint AS businesses
FROM business_types t
LEFT JOIN businesses b ON t.key = ANY(b.type_keys)
GROUP BY t.key, t.name, t.active, t.sort_order
ORDER BY t.sort_order, t.name;

-- name: BusinessesByCity :many
SELECT country_code::text AS country_code, city_id, count(*)::bigint AS businesses,
    count(*) FILTER (WHERE status = 'ACTIVE')::bigint AS active
FROM businesses
GROUP BY country_code, city_id
ORDER BY count(*) DESC, city_id;
