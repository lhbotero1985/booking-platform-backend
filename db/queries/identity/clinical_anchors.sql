-- Anchors of Booka Clínica's access log (C3.0).

-- name: InsertClinicalAnchor :execrows
-- Zero rows: that position was already anchored (the caller compares the hash).
INSERT INTO clinical_access_anchors (business_id, seq, hash, received_at)
VALUES ($1, $2, $3, $4)
ON CONFLICT (business_id, seq) DO NOTHING;

-- name: ClinicalAnchorHash :one
SELECT hash FROM clinical_access_anchors WHERE business_id = $1 AND seq = $2;

-- name: ClinicalAnchors :many
-- One page, after a position (security review C3B.5: no silent truncation).
SELECT seq, hash, received_at FROM clinical_access_anchors
WHERE business_id = @business_id AND seq > @after_seq
ORDER BY seq
LIMIT @page_size::int;

-- name: LatestClinicalAnchors :many
-- The last anchor of each business (what Booka Clínica must still match).
SELECT DISTINCT ON (business_id) business_id, seq, hash, received_at FROM clinical_access_anchors
WHERE business_id = ANY(@business_ids::uuid[])
ORDER BY business_id, seq DESC;
