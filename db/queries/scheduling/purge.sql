-- Deletion of a business whose retention ended (ADR-0025): this module's rows, inside the
-- caller's transaction.

-- name: PurgeIdempotencyKeys :exec
DELETE FROM idempotency_keys WHERE appointment_id IN (SELECT id FROM appointments WHERE business_id = $1);

-- name: PurgeReviews :exec
DELETE FROM appointment_reviews WHERE business_id = $1;

-- name: PurgeAppointmentEvents :exec
DELETE FROM appointment_events WHERE business_id = $1;

-- name: PurgeAppointments :exec
DELETE FROM appointments WHERE business_id = $1;

-- name: PurgeCustomers :exec
DELETE FROM customers WHERE business_id = $1;
