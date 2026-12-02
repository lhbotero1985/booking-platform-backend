-- Geography module (T4.1). Reference data: not scoped by business_id.
-- Uniqueness is enforced by the indexes; the store maps unique violations to ErrConflict.

-- The countries; only the active ones unless with_inactive (P-2: the administrator).
-- name: ListCountries :many
SELECT code, name, phone_code, default_currency, active
FROM countries
WHERE active OR @with_inactive::bool
ORDER BY name;

-- name: CountryByCode :one
SELECT code, name, phone_code, default_currency, active
FROM countries
WHERE code = $1;

-- name: InsertCountry :exec
INSERT INTO countries (code, name, phone_code, default_currency, active, created_at, updated_at)
VALUES ($1, $2, $3, $4, $5, $6, $6);

-- name: UpdateCountry :exec
UPDATE countries
SET name = $2, phone_code = $3, default_currency = $4, active = $5, updated_at = $6
WHERE code = $1;

-- name: ListDivisionsByCountry :many
SELECT id, country_code, code, name, type, active
FROM administrative_divisions
WHERE country_code = @country_code AND (active OR @with_inactive::bool)
ORDER BY name;

-- name: DivisionByID :one
SELECT id, country_code, code, name, type, active
FROM administrative_divisions
WHERE id = $1;

-- name: InsertDivision :exec
INSERT INTO administrative_divisions (id, country_code, code, name, type, active, created_at, updated_at)
VALUES ($1, $2, $3, $4, $5, $6, $7, $7);

-- name: UpdateDivision :exec
UPDATE administrative_divisions
SET code = $2, name = $3, type = $4, active = $5, updated_at = $6
WHERE id = $1;

-- name: ListCitiesByDivision :many
SELECT id, division_id, name, time_zone, active, center_latitude, center_longitude
FROM cities
WHERE division_id = @division_id AND (active OR @with_inactive::bool)
ORDER BY name;

-- name: CityByID :one
SELECT id, division_id, name, time_zone, active, center_latitude, center_longitude
FROM cities
WHERE id = $1;

-- name: InsertCity :exec
INSERT INTO cities (id, division_id, name, time_zone, active, center_latitude, center_longitude, created_at, updated_at)
VALUES (@id, @division_id, @name, @time_zone, @active, sqlc.narg('center_latitude'), sqlc.narg('center_longitude'), @created_at, @created_at);

-- name: UpdateCity :exec
UPDATE cities
SET name = @name, time_zone = @time_zone, active = @active, center_latitude = sqlc.narg('center_latitude'),
    center_longitude = sqlc.narg('center_longitude'), updated_at = @updated_at
WHERE id = @id;
