-- Deletion of a business whose retention ended (ADR-0025): this module's rows, inside the
-- caller's transaction.

-- name: PurgeBusiness :exec
-- Its professionals, catalog, subscription, payments and settings go with it (ON DELETE CASCADE).
DELETE FROM businesses WHERE id = $1;
