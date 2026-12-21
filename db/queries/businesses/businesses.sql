-- Businesses module (T4.2). businesses is the tenant root: other tenant tables filter by
-- business_id; here the row itself is the business.

-- name: InsertBusiness :exec
INSERT INTO businesses (
    id, name, slug, status, contact_phone, description, country_code, division_id, city_id,
    address_line, latitude, longitude, time_zone, currency, slot_interval_minutes, buffer_minutes,
    min_lead_minutes, max_advance_days, cancellation_cutoff_hours, reschedule_cutoff_hours,
    require_customer_confirmation, reminders_enabled, reminder_hours_before, max_customer_reschedules,
    created_at, updated_at)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, $15, $16, $17, $18, $19, $20,
        $21, $22, $23, $24, $25, $25);

-- name: UpdateBusiness :exec
-- Everything but id, slug, currency and created_at (slug changes and moves between countries
-- are separate, audited operations).
UPDATE businesses SET
    name = $2, status = $3, contact_phone = $4, description = $5, division_id = $6, city_id = $7,
    address_line = $8, latitude = $9, longitude = $10, time_zone = $11, slot_interval_minutes = $12,
    buffer_minutes = $13, min_lead_minutes = $14, max_advance_days = $15,
    cancellation_cutoff_hours = $16, reschedule_cutoff_hours = $17,
    require_customer_confirmation = $18, reminders_enabled = $19, reminder_hours_before = $20,
    max_customer_reschedules = $21, updated_at = $22
WHERE id = $1;

-- name: BusinessByID :one
SELECT id, name, slug::text AS slug, status, contact_phone, description, country_code, division_id,
       city_id, address_line, latitude, longitude, time_zone, currency, slot_interval_minutes,
       buffer_minutes, min_lead_minutes, max_advance_days, cancellation_cutoff_hours,
       reschedule_cutoff_hours, require_customer_confirmation, reminders_enabled,
       reminder_hours_before, max_customer_reschedules, logo_key, cover_key,
       ARRAY(SELECT t.key FROM business_types t WHERE t.active AND t.key = ANY(businesses.type_keys)
             ORDER BY array_position(businesses.type_keys, t.key))::text[] AS type_keys,
       ARRAY(SELECT t.name FROM business_types t WHERE t.active AND t.key = ANY(businesses.type_keys)
             ORDER BY array_position(businesses.type_keys, t.key))::text[] AS type_names,
       created_at, updated_at
FROM businesses
WHERE id = $1;

-- name: BusinessBySlug :one
SELECT id, name, slug::text AS slug, status, contact_phone, description, country_code, division_id,
       city_id, address_line, latitude, longitude, time_zone, currency, slot_interval_minutes,
       buffer_minutes, min_lead_minutes, max_advance_days, cancellation_cutoff_hours,
       reschedule_cutoff_hours, require_customer_confirmation, reminders_enabled,
       reminder_hours_before, max_customer_reschedules, logo_key, cover_key,
       ARRAY(SELECT t.key FROM business_types t WHERE t.active AND t.key = ANY(businesses.type_keys)
             ORDER BY array_position(businesses.type_keys, t.key))::text[] AS type_keys,
       ARRAY(SELECT t.name FROM business_types t WHERE t.active AND t.key = ANY(businesses.type_keys)
             ORDER BY array_position(businesses.type_keys, t.key))::text[] AS type_names,
       created_at, updated_at
FROM businesses
WHERE slug = $1;

-- name: SlugTaken :one
SELECT EXISTS (SELECT 1 FROM businesses WHERE slug = $1) AS taken;

-- name: CountActiveBusinessesInCountry :one
SELECT count(*) FROM businesses WHERE country_code = $1 AND status = 'ACTIVE';

-- name: CountActiveBusinessesInDivision :one
SELECT count(*) FROM businesses WHERE division_id = $1 AND status = 'ACTIVE';

-- name: CountActiveBusinessesInCity :one
SELECT count(*) FROM businesses WHERE city_id = $1 AND status = 'ACTIVE';

-- name: KnownBusinessContacts :many
-- Prospecting (ADR-0045): every business's phone, name and city, to hide the prospects that are
-- already Booka businesses. Platform administrator only (no business_id by design).
SELECT b.contact_phone, b.name, c.name AS city_name
FROM businesses b JOIN cities c ON c.id = b.city_id;

-- name: ListBusinesses :many
-- Administrator list: optional status and city filters, keyset pagination by id (UUIDv7, so
-- roughly by creation time).
SELECT id, name, slug::text AS slug, status, contact_phone, description, country_code, division_id,
       city_id, address_line, latitude, longitude, time_zone, currency, slot_interval_minutes,
       buffer_minutes, min_lead_minutes, max_advance_days, cancellation_cutoff_hours,
       reschedule_cutoff_hours, require_customer_confirmation, reminders_enabled,
       reminder_hours_before, max_customer_reschedules, logo_key, cover_key,
       ARRAY(SELECT t.key FROM business_types t WHERE t.active AND t.key = ANY(businesses.type_keys)
             ORDER BY array_position(businesses.type_keys, t.key))::text[] AS type_keys,
       ARRAY(SELECT t.name FROM business_types t WHERE t.active AND t.key = ANY(businesses.type_keys)
             ORDER BY array_position(businesses.type_keys, t.key))::text[] AS type_names,
       created_at, updated_at
FROM businesses
WHERE (sqlc.narg(status)::text IS NULL OR status = sqlc.narg(status)::text)
  AND (sqlc.narg(city_id)::uuid IS NULL OR city_id = sqlc.narg(city_id)::uuid)
  AND (sqlc.narg(after)::uuid IS NULL OR id > sqlc.narg(after)::uuid)
ORDER BY id
LIMIT sqlc.arg(max_rows);

-- name: SearchActiveBusinesses :many
-- Public search (T4.6): ACTIVE businesses of a city, optional name filter (the caller escapes
-- LIKE wildcards), keyset pagination after (lower(name), id). Entitlement (demo or payment) is
-- filtered by the subscriptions module. sort_name is the keyset (PostgreSQL's lower()).
SELECT lower(name) AS sort_name, id, name, slug::text AS slug, status, contact_phone, description, country_code, division_id,
       city_id, address_line, latitude, longitude, time_zone, currency, slot_interval_minutes,
       buffer_minutes, min_lead_minutes, max_advance_days, cancellation_cutoff_hours,
       reschedule_cutoff_hours, require_customer_confirmation, reminders_enabled,
       reminder_hours_before, max_customer_reschedules, logo_key, cover_key,
       ARRAY(SELECT t.key FROM business_types t WHERE t.active AND t.key = ANY(businesses.type_keys)
             ORDER BY array_position(businesses.type_keys, t.key))::text[] AS type_keys,
       ARRAY(SELECT t.name FROM business_types t WHERE t.active AND t.key = ANY(businesses.type_keys)
             ORDER BY array_position(businesses.type_keys, t.key))::text[] AS type_names,
       created_at, updated_at
FROM businesses
WHERE status = 'ACTIVE'
  AND city_id = sqlc.arg(city_id)
  AND (sqlc.narg(name_like)::text IS NULL OR name ILIKE sqlc.narg(name_like)::text ESCAPE '\')
  AND (sqlc.narg(type_key)::text IS NULL OR (sqlc.narg(type_key)::text = ANY(businesses.type_keys)
       AND EXISTS (SELECT 1 FROM business_types t WHERE t.key = sqlc.narg(type_key)::text AND t.active)))
  AND (sqlc.narg(after_name)::text IS NULL OR (lower(name), id) > (sqlc.narg(after_name)::text, sqlc.narg(after_id)::uuid))
ORDER BY lower(name), id
LIMIT sqlc.arg(max_rows);

-- name: SearchActiveBusinessesNear :many
-- Search near a point (ADR-0030): ACTIVE businesses with coordinates within radius_m of the point
-- (any city unless city_id is given), nearest first, keyset after (distance, id). The distance is
-- computed by the same expression in the filter and the keyset so pages never skip a row.
WITH here AS (
    SELECT ST_SetSRID(ST_MakePoint(sqlc.arg(lng)::float8, sqlc.arg(lat)::float8), 4326)::geography AS point
)
SELECT ST_Distance(b.location, here.point)::float8 AS distance_m, b.id, b.name, b.slug::text AS slug, b.status,
       b.contact_phone, b.description, b.country_code, b.division_id, b.city_id, b.address_line, b.latitude,
       b.longitude, b.time_zone, b.currency, b.slot_interval_minutes, b.buffer_minutes, b.min_lead_minutes,
       b.max_advance_days, b.cancellation_cutoff_hours, b.reschedule_cutoff_hours,
       b.require_customer_confirmation, b.reminders_enabled, b.reminder_hours_before,
       b.max_customer_reschedules, b.logo_key, b.cover_key,
       ARRAY(SELECT t.key FROM business_types t WHERE t.active AND t.key = ANY(b.type_keys)
             ORDER BY array_position(b.type_keys, t.key))::text[] AS type_keys,
       ARRAY(SELECT t.name FROM business_types t WHERE t.active AND t.key = ANY(b.type_keys)
             ORDER BY array_position(b.type_keys, t.key))::text[] AS type_names,
       b.created_at, b.updated_at
FROM businesses b, here
WHERE b.status = 'ACTIVE'
  AND b.location IS NOT NULL
  AND ST_DWithin(b.location, here.point, sqlc.arg(radius_m)::float8)
  AND (sqlc.narg(city_id)::uuid IS NULL OR b.city_id = sqlc.narg(city_id)::uuid)
  AND (sqlc.narg(name_like)::text IS NULL OR b.name ILIKE sqlc.narg(name_like)::text ESCAPE '\')
  AND (sqlc.narg(type_key)::text IS NULL OR (sqlc.narg(type_key)::text = ANY(b.type_keys)
       AND EXISTS (SELECT 1 FROM business_types t WHERE t.key = sqlc.narg(type_key)::text AND t.active)))
  AND (sqlc.narg(after_distance)::float8 IS NULL
       OR (ST_Distance(b.location, here.point)::float8, b.id) > (sqlc.narg(after_distance)::float8, sqlc.narg(after_id)::uuid))
ORDER BY distance_m, b.id
LIMIT sqlc.arg(max_rows);

-- name: ClaimCreationKey :many
INSERT INTO business_creation_keys (user_id, key, fingerprint, created_at)
VALUES (@user_id, @key, @fingerprint, @created_at)
ON CONFLICT (user_id, key) DO NOTHING
RETURNING user_id;

-- name: CreationKeyOf :one
SELECT fingerprint, business_id FROM business_creation_keys WHERE user_id = @user_id AND key = @key;

-- name: SetCreationKeyBusiness :exec
UPDATE business_creation_keys SET business_id = @business_id WHERE user_id = @user_id AND key = @key;

-- name: LockBusinessImages :one
SELECT logo_key, cover_key FROM businesses WHERE id = $1 FOR UPDATE;

-- name: SetBusinessLogo :exec
UPDATE businesses SET logo_key = @logo_key, updated_at = @updated_at WHERE id = @id;

-- name: SetBusinessCover :exec
UPDATE businesses SET cover_key = @cover_key, updated_at = @updated_at WHERE id = @id;

-- Types of a business (2026-11-28): the keys, the main one first.
-- name: SetBusinessTypes :exec
UPDATE businesses SET type_keys = @type_keys::text[], updated_at = @updated_at WHERE id = @id;

-- name: ListBusinessTypes :many
SELECT * FROM business_types WHERE (NOT @only_active::bool OR active) ORDER BY sort_order, lower(name), key;

-- name: BusinessTypesByKeys :many
SELECT * FROM business_types WHERE key = ANY(@keys::text[]);

-- name: InsertBusinessType :exec
INSERT INTO business_types (key, name, sort_order, active, clinical, clinical_profession, created_at, updated_at)
VALUES (@key, @name, @sort_order, @active, sqlc.narg(clinical), sqlc.narg(clinical_profession), @created_at, @updated_at);

-- name: LockBusinessType :one
SELECT * FROM business_types WHERE key = @key FOR UPDATE;

-- name: UpdateBusinessType :exec
UPDATE business_types SET name = @name, sort_order = @sort_order, active = @active,
    clinical = sqlc.narg(clinical), clinical_profession = sqlc.narg(clinical_profession), updated_at = @updated_at
WHERE key = @key;

-- name: BusinessClinicalProfile :many
-- The clinical kind and suggested profession of a business by its types (CL3): a health type
-- first, then the order of the business's types. A deactivated type still counts (the business
-- keeps it). No rows: the business has no clinical type.
SELECT t.clinical::text AS clinical, coalesce(t.clinical_profession, '')::text AS clinical_profession
FROM businesses b
JOIN business_types t ON t.key = ANY(b.type_keys) AND t.clinical IS NOT NULL
WHERE b.id = @id
ORDER BY (t.clinical = 'HEALTH') DESC, array_position(b.type_keys, t.key)
LIMIT 1;

-- name: DeleteCreationKeysOfAccount :exec
-- Anonymization of a deleted account (ADR-0029, T3).
DELETE FROM business_creation_keys WHERE user_id = $1;
