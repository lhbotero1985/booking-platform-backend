-- Anonymization of a deleted account (ADR-0029, T3), inside the caller's transaction. The
-- businesses keep the history (dates, services, prices, statuses) without the person: the name
-- becomes "Cliente eliminado" and the phone a fictitious number of the reserved +999 code (the
-- column is mandatory and unique per business), never a real one.

-- name: AnonymizeReviewsOfAccount :exec
-- Decision A: the rating and the text stay, the author is "Cliente de Booka".
UPDATE appointment_reviews SET author_name = 'Cliente de Booka' WHERE customer_user_id = $1;

-- name: AnonymizeAppointmentsOfAccount :exec
UPDATE appointments
SET customer_name = 'Cliente eliminado',
    customer_phone = '+999' || lpad(((('x' || substr(md5(id::text), 1, 10))::bit(40)::bigint) % 100000000000)::text, 11, '0'),
    customer_user_id = NULL
WHERE customer_user_id = $1;

-- name: AnonymizeCustomersOfAccount :exec
-- Decision C: the records of the person in every business, whoever created them.
UPDATE customers
SET full_name = 'Cliente eliminado',
    phone = '+999' || lpad(((('x' || substr(md5(id::text), 1, 10))::bit(40)::bigint) % 100000000000)::text, 11, '0'),
    email = NULL, user_id = NULL, updated_at = sqlc.arg(now)
WHERE user_id = sqlc.arg(user_id);
