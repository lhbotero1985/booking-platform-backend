-- Anchors of Booka Clínica's access log (C3.0).

-- name: InsertClinicalAnchor :execrows
-- Zero rows: that position was already anchored (the caller compares the hash).
INSERT INTO clinical_access_anchors (business_id, seq, hash, received_at)
VALUES ($1, $2, $3, $4)
ON CONFLICT (business_id, seq) DO NOTHING;

-- name: ClinicalAnchorHash :one
SELECT hash FROM clinical_access_anchors WHERE business_id = $1 AND seq = $2;

-- name: ClinicalAnchors :many
SELECT seq, hash, received_at FROM clinical_access_anchors
WHERE business_id = $1
ORDER BY seq
LIMIT 10000;
