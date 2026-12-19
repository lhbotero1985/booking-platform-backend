-- Professionals module (T5.2). Every query is scoped by business_id (ADR-0007).

-- name: InsertProfessional :exec
INSERT INTO professionals (id, business_id, user_id, display_name, bio, status, sort_order, created_at, updated_at)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $8);

-- name: UpdateProfessional :exec
UPDATE professionals
SET display_name = $3, bio = $4, status = $5, sort_order = $6, updated_at = $7
WHERE business_id = $1 AND id = $2;

-- name: ProfessionalByID :one
SELECT id, business_id, user_id, display_name, bio, status, sort_order, created_at, updated_at, photo_key
FROM professionals
WHERE business_id = $1 AND id = $2;

-- name: ListProfessionals :many
SELECT id, business_id, user_id, display_name, bio, status, sort_order, created_at, updated_at, photo_key
FROM professionals
WHERE business_id = $1
ORDER BY sort_order, display_name, id;

-- name: SetProfessionalPhoto :exec
-- The photo of a professional (M2); NULL removes it.
UPDATE professionals SET photo_key = @photo_key, updated_at = @updated_at
WHERE business_id = @business_id AND id = @id;

-- name: LockProfessional :one
SELECT id, business_id, user_id, display_name, bio, status, sort_order, created_at, updated_at, photo_key
FROM professionals
WHERE business_id = $1 AND id = $2
FOR UPDATE;

-- Weekly schedule (T5.3). Minutes since midnight in and out, so Go never handles pgtype.Time.

-- name: WorkingHoursOf :many
SELECT weekday, (extract(epoch FROM start_time) / 60)::int AS start_minute,
       (extract(epoch FROM end_time) / 60)::int AS end_minute
FROM professional_working_hours
WHERE business_id = $1 AND professional_id = $2
ORDER BY weekday, start_time;

-- name: BreaksOf :many
SELECT weekday, (extract(epoch FROM start_time) / 60)::int AS start_minute,
       (extract(epoch FROM end_time) / 60)::int AS end_minute
FROM professional_breaks
WHERE business_id = $1 AND professional_id = $2
ORDER BY weekday, start_time;

-- name: DeleteWorkingHours :exec
DELETE FROM professional_working_hours WHERE business_id = $1 AND professional_id = $2;

-- name: DeleteBreaks :exec
DELETE FROM professional_breaks WHERE business_id = $1 AND professional_id = $2;

-- name: InsertWorkingHours :exec
INSERT INTO professional_working_hours (id, business_id, professional_id, weekday, start_time, end_time)
VALUES (@id, @business_id, @professional_id, @weekday,
        time '00:00' + make_interval(mins => @start_minute::int),
        time '00:00' + make_interval(mins => @end_minute::int));

-- name: InsertBreak :exec
INSERT INTO professional_breaks (id, business_id, professional_id, weekday, start_time, end_time)
VALUES (@id, @business_id, @professional_id, @weekday,
        time '00:00' + make_interval(mins => @start_minute::int),
        time '00:00' + make_interval(mins => @end_minute::int));

-- Absences (T5.4).

-- name: InsertAbsence :exec
INSERT INTO professional_absences (id, business_id, professional_id, starts_at, ends_at, reason, created_by, created_at, updated_at)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $8);

-- name: UpdateAbsence :exec
UPDATE professional_absences
SET starts_at = $4, ends_at = $5, reason = $6, updated_at = $7
WHERE business_id = $1 AND professional_id = $2 AND id = $3;

-- name: DeleteAbsence :exec
DELETE FROM professional_absences WHERE business_id = $1 AND professional_id = $2 AND id = $3;

-- name: AbsenceByID :one
SELECT id, business_id, professional_id, starts_at, ends_at, reason, created_by, created_at, updated_at
FROM professional_absences
WHERE business_id = $1 AND professional_id = $2 AND id = $3;

-- name: ListAbsences :many
SELECT id, business_id, professional_id, starts_at, ends_at, reason, created_by, created_at, updated_at
FROM professional_absences
WHERE business_id = @business_id AND professional_id = @professional_id
  AND ends_at > @from_time
  AND starts_at < @to_time
ORDER BY starts_at
LIMIT @max_rows;

-- Phase PG (PG-B3): a business that goes down to a plan with fewer professionals keeps ACTIVE
-- the profile of ownerID and then the oldest ones; the others become INACTIVE (their
-- appointments stay, to reassign). Returns the profiles made inactive.
-- name: DeactivateProfessionalsBeyond :many
UPDATE professionals SET status = 'INACTIVE', updated_at = @updated_at
WHERE id IN (
    SELECT p.id FROM professionals p
    WHERE p.business_id = @business_id AND p.status = 'ACTIVE'
    ORDER BY coalesce(p.user_id = @owner_id, false) DESC, p.created_at, p.id
    OFFSET @keep::int
    FOR UPDATE
)
RETURNING id;

-- name: CountActiveProfessionals :one
-- The plans bound the ACTIVE profiles of a business (ADR-0023).
SELECT count(*)::int FROM professionals WHERE business_id = $1 AND status = 'ACTIVE';

-- Public view (T5.7): ACTIVE profiles of several businesses.

-- name: ActiveProfessionalsIn :many
SELECT id, business_id, user_id, display_name, bio, status, sort_order, created_at, updated_at, photo_key
FROM professionals
WHERE business_id = ANY(sqlc.arg(business_ids)::uuid[]) AND status = 'ACTIVE'
ORDER BY business_id, sort_order, display_name, id;

-- name: InsertPortfolioImage :exec
INSERT INTO professional_portfolio_images (id, business_id, professional_id, storage_key, caption, sort_order,
    width, height, created_by, created_at, updated_at)
VALUES (@id, @business_id, @professional_id, @storage_key, @caption, @sort_order, @width, @height, @created_by,
    @created_at, @updated_at);

-- name: ListPortfolio :many
SELECT id, business_id, professional_id, storage_key, caption, sort_order, width, height, created_by, created_at, updated_at
FROM professional_portfolio_images
WHERE business_id = @business_id AND professional_id = @professional_id
ORDER BY sort_order, created_at, id;

-- name: PortfoliosOf :many
-- The portfolios of several professionals (public catalog).
SELECT id, business_id, professional_id, storage_key, caption, sort_order, width, height, created_by, created_at, updated_at
FROM professional_portfolio_images
WHERE professional_id = ANY(@professional_ids::uuid[])
ORDER BY professional_id, sort_order, created_at, id;

-- name: PortfolioImageByID :one
SELECT id, business_id, professional_id, storage_key, caption, sort_order, width, height, created_by, created_at, updated_at
FROM professional_portfolio_images
WHERE business_id = @business_id AND professional_id = @professional_id AND id = @id;

-- name: UpdatePortfolioImage :exec
UPDATE professional_portfolio_images SET caption = @caption, sort_order = @sort_order, updated_at = @updated_at
WHERE business_id = @business_id AND id = @id;

-- name: DeletePortfolioImage :exec
DELETE FROM professional_portfolio_images WHERE business_id = @business_id AND id = @id;

-- name: ScheduledProfessionalsIn :many
-- The professionals of several businesses with working hours (task M3: the setup is complete).
SELECT DISTINCT professional_id FROM professional_working_hours
WHERE business_id = ANY(sqlc.arg(business_ids)::uuid[]);

-- name: DeactivateProfessionalsOfUser :many
-- The account deactivated itself (ADR-0029): every ACTIVE profile of it becomes INACTIVE (its
-- appointments are to reassign; the OWNER reactivates it).
UPDATE professionals SET status = 'INACTIVE', updated_at = $2
WHERE user_id = $1 AND status = 'ACTIVE'
RETURNING id, business_id;
