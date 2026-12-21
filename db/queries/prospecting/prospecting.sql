-- Prospecting (ADR-0045). Platform data seen only by the platform administrator: no business_id
-- (the authorization is the PLATFORM_ADMIN check of every use case).

-- name: UpsertSeen :one
-- Records a place the search returned; inserted reports whether it was unknown.
INSERT INTO prospects (id, place_id, city, category, first_seen_at, last_seen_at, updated_at)
VALUES (@id, @place_id, @city, @category, @now, @now, @now)
ON CONFLICT (place_id) DO UPDATE SET last_seen_at = EXCLUDED.last_seen_at
RETURNING (xmax = 0)::boolean AS inserted;

-- name: PendingDetails :many
-- The categories take turns (the oldest of each first) so a capped day does not detail only the
-- category searched first.
SELECT p.* FROM (
  SELECT id, row_number() OVER (PARTITION BY category ORDER BY first_seen_at, id) AS turn
  FROM prospects
  WHERE details_at IS NULL AND status <> 'DO_NOT_CONTACT'
) q
JOIN prospects p ON p.id = q.id
ORDER BY q.turn, p.category, p.id
LIMIT @lim;

-- name: CountPendingDetails :one
SELECT count(*)::integer FROM prospects WHERE details_at IS NULL AND status <> 'DO_NOT_CONTACT';

-- name: SaveDetails :exec
UPDATE prospects
SET name = @name, address = @address, phone = sqlc.narg(phone), website = @website, website_kind = @website_kind,
    rating_x10 = @rating_x10, ratings_count = @ratings_count, has_hours = @has_hours, google_status = @google_status,
    maps_url = @maps_url, primary_type = @primary_type, lat = sqlc.narg(lat), lng = sqlc.narg(lng), in_booka = @in_booka,
    score = @score, score_reasons = @score_reasons, details_at = @details_at
WHERE id = @id;

-- name: ListProspects :many
SELECT p.*, count(*) OVER ()::integer AS total
FROM prospects p
WHERE p.details_at IS NOT NULL AND NOT p.in_booka AND p.google_status <> 'CLOSED_PERMANENTLY'
  AND (sqlc.narg(city)::text IS NULL OR p.city = sqlc.narg(city)::text)
  AND (sqlc.narg(category)::text IS NULL OR p.category = sqlc.narg(category)::text)
  AND (CASE WHEN sqlc.narg(status)::text IS NULL THEN p.status <> 'DO_NOT_CONTACT' ELSE p.status = sqlc.narg(status)::text END)
  AND (NOT @no_website::boolean OR p.website_kind IN ('NONE', 'SOCIAL', 'WHATSAPP'))
  AND (NOT @with_phone::boolean OR p.phone IS NOT NULL)
  AND p.rating_x10 >= @min_rating_x10
  AND p.ratings_count >= @min_reviews
  AND p.score >= @min_score
  AND (sqlc.narg(search)::text IS NULL OR p.name ILIKE '%' || sqlc.narg(search)::text || '%')
ORDER BY
  CASE WHEN @sort::text = 'reviews' THEN p.ratings_count END DESC,
  CASE WHEN @sort::text = 'rating' THEN p.rating_x10 END DESC,
  CASE WHEN @sort::text = 'recent' THEN p.first_seen_at END DESC,
  p.score DESC, p.ratings_count DESC, p.id
LIMIT @lim OFFSET @off;

-- name: Prospect :one
SELECT * FROM prospects WHERE id = @id;

-- name: ProspectForUpdate :one
SELECT * FROM prospects WHERE id = @id FOR UPDATE;

-- name: UpdateTracking :exec
UPDATE prospects SET status = @status, ai_use = @ai_use, updated_at = @updated_at, updated_by = sqlc.narg(updated_by)
WHERE id = @id;

-- name: InsertNote :exec
INSERT INTO prospect_notes (id, prospect_id, body, author_id, created_at)
VALUES (@id, @prospect_id, @body, sqlc.narg(author_id), @created_at);

-- name: Notes :many
SELECT * FROM prospect_notes WHERE prospect_id = @prospect_id ORDER BY created_at DESC, id DESC;

-- name: Totals :one
SELECT
  count(*) FILTER (WHERE details_at IS NOT NULL AND NOT in_booka AND google_status <> 'CLOSED_PERMANENTLY')::integer AS total,
  count(*) FILTER (WHERE details_at IS NULL AND status <> 'DO_NOT_CONTACT')::integer AS pending,
  count(*) FILTER (WHERE in_booka)::integer AS in_booka,
  count(*) FILTER (WHERE google_status = 'CLOSED_PERMANENTLY')::integer AS closed,
  count(*) FILTER (WHERE details_at IS NOT NULL AND NOT in_booka AND google_status <> 'CLOSED_PERMANENTLY'
                     AND website_kind IN ('NONE', 'SOCIAL', 'WHATSAPP'))::integer AS no_website,
  count(*) FILTER (WHERE details_at IS NOT NULL AND NOT in_booka AND google_status <> 'CLOSED_PERMANENTLY'
                     AND phone IS NOT NULL)::integer AS with_phone,
  count(*) FILTER (WHERE details_at IS NOT NULL AND NOT in_booka AND google_status <> 'CLOSED_PERMANENTLY'
                     AND score >= 80)::integer AS score_80
FROM prospects;

-- name: CountByStatus :many
SELECT status AS key, count(*)::integer AS n FROM prospects
WHERE details_at IS NOT NULL AND NOT in_booka AND google_status <> 'CLOSED_PERMANENTLY'
GROUP BY status ORDER BY status;

-- name: CountByCategory :many
SELECT category AS key, count(*)::integer AS n FROM prospects
WHERE details_at IS NOT NULL AND NOT in_booka AND google_status <> 'CLOSED_PERMANENTLY'
GROUP BY category ORDER BY category;

-- name: CountByCity :many
SELECT city AS key, count(*)::integer AS n FROM prospects
WHERE details_at IS NOT NULL AND NOT in_booka AND google_status <> 'CLOSED_PERMANENTLY'
GROUP BY city ORDER BY city;

-- name: InsertSweep :exec
INSERT INTO prospect_sweeps (id, trigger, status, cities, started_at, started_by)
VALUES (@id, @trigger, @status, @cities, @started_at, sqlc.narg(started_by));

-- name: UpdateSweep :exec
UPDATE prospect_sweeps
SET status = @status, finished_at = sqlc.narg(finished_at), search_calls = @search_calls, detail_calls = @detail_calls,
    found = @found, new_places = @new_places, detailed = @detailed, pending = @pending, cost_micros = @cost_micros,
    error = @error
WHERE id = @id;

-- name: Sweep :one
SELECT * FROM prospect_sweeps WHERE id = @id;

-- name: ListSweeps :many
SELECT * FROM prospect_sweeps ORDER BY started_at DESC, id DESC LIMIT @lim;

-- name: SweepStartedSince :one
SELECT EXISTS (SELECT 1 FROM prospect_sweeps WHERE started_at >= @since)::boolean;

-- name: FailStaleSweeps :execrows
UPDATE prospect_sweeps SET status = 'FAILED', finished_at = @now, error = 'INTERRUPTED'
WHERE status = 'RUNNING' AND started_at < @before;

-- name: AddDetailCalls :exec
INSERT INTO prospect_usage (month, detail_calls) VALUES (@month, @n)
ON CONFLICT (month) DO UPDATE SET detail_calls = prospect_usage.detail_calls + EXCLUDED.detail_calls;

-- name: DetailCalls :one
SELECT COALESCE((SELECT detail_calls FROM prospect_usage WHERE month = @month), 0)::integer;
