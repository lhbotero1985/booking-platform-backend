-- Loyalty figures of a business for its owner (FID-7, ADR-0043). Always scoped by business.

-- name: LoyaltyMetrics :one
-- Returning customers: two or more stamps from appointments, or a free service already used
-- (they came back after their first stamp).
SELECT
    (SELECT count(*) FROM loyalty_rewards r WHERE r.business_id = $1)::integer AS rewards_earned,
    (SELECT count(*) FROM loyalty_rewards r WHERE r.business_id = $1 AND r.status = 'AVAILABLE')::integer AS rewards_available,
    (SELECT count(*) FROM loyalty_rewards r WHERE r.business_id = $1 AND r.status = 'RESERVED')::integer AS rewards_reserved,
    (SELECT count(*) FROM loyalty_rewards r WHERE r.business_id = $1 AND r.status = 'REDEEMED')::integer AS rewards_redeemed,
    (SELECT count(*) FROM loyalty_stamps s WHERE s.business_id = $1 AND s.appointment_id IS NOT NULL)::integer AS appointment_stamps,
    (SELECT count(*) FROM loyalty_cards c WHERE c.business_id = $1 AND c.total_stamps > 0)::integer AS customers_with_stamps,
    (SELECT count(*) FROM (
        SELECT s.customer_id FROM loyalty_stamps s
        WHERE s.business_id = $1 AND s.appointment_id IS NOT NULL
        GROUP BY s.customer_id HAVING count(*) >= 2
        UNION
        SELECT r.customer_id FROM loyalty_rewards r WHERE r.business_id = $1 AND r.status = 'REDEEMED'
    ) back)::integer AS returning_customers;
