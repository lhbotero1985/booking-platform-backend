-- Favorite businesses of an account (ADR-0031).

-- name: LockFavoritesOf :exec
-- Serializes the changes of one account's favorites, so the limit holds (transaction-scoped
-- advisory lock).
SELECT pg_advisory_xact_lock(hashtextextended('business_favorites:' || sqlc.arg(user_id)::uuid::text, 0));

-- name: IsFavorite :one
SELECT EXISTS (SELECT 1 FROM business_favorites WHERE user_id = $1 AND business_id = $2);

-- name: CountFavoritesOf :one
SELECT count(*) FROM business_favorites WHERE user_id = $1;

-- name: InsertFavorite :exec
INSERT INTO business_favorites (user_id, business_id, created_at) VALUES ($1, $2, $3)
ON CONFLICT (user_id, business_id) DO NOTHING;

-- name: DeleteFavorite :exec
DELETE FROM business_favorites WHERE user_id = $1 AND business_id = $2;

-- name: FavoritesOf :many
-- The account's favorites, newest first, with the business as the public views read it.
SELECT f.created_at AS favorited_at, b.id, b.name, b.slug::text AS slug, b.status, b.contact_phone, b.description,
       b.country_code, b.division_id, b.city_id, b.address_line, b.latitude, b.longitude, b.time_zone, b.currency,
       b.slot_interval_minutes, b.buffer_minutes, b.min_lead_minutes, b.max_advance_days,
       b.cancellation_cutoff_hours, b.reschedule_cutoff_hours, b.require_customer_confirmation,
       b.reminders_enabled, b.reminder_hours_before, b.max_customer_reschedules, b.logo_key, b.cover_key,
       ARRAY(SELECT t.key FROM business_types t WHERE t.active AND t.key = ANY(b.type_keys)
             ORDER BY array_position(b.type_keys, t.key))::text[] AS type_keys,
       ARRAY(SELECT t.name FROM business_types t WHERE t.active AND t.key = ANY(b.type_keys)
             ORDER BY array_position(b.type_keys, t.key))::text[] AS type_names,
       b.created_at, b.updated_at
FROM business_favorites f
JOIN businesses b ON b.id = f.business_id
WHERE f.user_id = sqlc.arg(user_id)
ORDER BY f.created_at DESC, b.id
LIMIT sqlc.arg(max_rows);

-- name: CountFavoritesOfBusiness :one
-- How many accounts marked a business (its OWNER sees the number, never who).
SELECT count(*) FROM business_favorites WHERE business_id = $1;

-- name: DeleteFavoritesOfAccount :exec
-- Anonymization of a deleted account (ADR-0029, T3).
DELETE FROM business_favorites WHERE user_id = $1;
