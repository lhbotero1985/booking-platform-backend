-- Daily notice of the appointments left open (FID-2, P80).

-- name: OpenAppointmentsEnded :many
SELECT id, business_id, professional_id, start_at, customer_name, service_name
FROM appointments
WHERE status IN ('PENDING_CONFIRMATION', 'CONFIRMED', 'IN_PROGRESS')
  AND end_at > @since_at AND end_at <= @until_at
ORDER BY business_id, professional_id, start_at;

-- name: InsertStaffDigest :execrows
INSERT INTO staff_digests (business_id, professional_id, local_date, appointments, sent_at)
VALUES (@business_id, @professional_id, @local_date, @appointments, @sent_at)
ON CONFLICT DO NOTHING;
