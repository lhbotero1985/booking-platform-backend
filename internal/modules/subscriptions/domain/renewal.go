package domain

// Renewal, past due and retention (phase 11B, task 11B.3, ADR-0025, decisions of the user
// 2026-11-28):
//   - when the paid period ends the card is charged for the next one (the credit pays first);
//   - a failed charge leaves the subscription PAST_DUE (still visible) and it is retried once a
//     day, 3 times; when the last retry fails it expires;
//   - 30 days after expiring (or after its creation, for a business that never paid) the
//     business and its data are deleted, with a notice 7 days before.

import "time"

// Renewal rules.
const (
	RenewalRetries     = 3
	RetryInterval      = 24 * time.Hour
	RetentionPeriod    = 30 * 24 * time.Hour
	DeletionNoticeLead = 7 * 24 * time.Hour
	TrialNoticeLead    = 2 * 24 * time.Hour
	// ChargeLease keeps a charge in flight from being started twice.
	ChargeLease = time.Hour
)

// RenewalDue reports whether the subscription must be charged at now: a paid period that ended
// (ACTIVE) or a retry that is due (PAST_DUE).
func (s Subscription) RenewalDue(now time.Time) bool {
	if s.Period == "" || s.PeriodEnd == nil || s.PeriodEnd.After(now) {
		return false
	}
	switch s.Status {
	case StatusActive:
		return s.NextChargeAt == nil || !s.NextChargeAt.After(now)
	case StatusPastDue:
		return s.NextChargeAt != nil && !s.NextChargeAt.After(now)
	default:
		return false
	}
}

// RenewalQuote is the charge of the next period of the current plan at its price now.
func (s Subscription) RenewalQuote(plan Plan) Quote {
	price := plan.Price(s.Period)
	applied := min(s.Credit, price)
	return Quote{Kind: KindRenewal, Price: price, CreditApplied: applied, Amount: price - applied}
}

// LeaseCharge marks a charge in flight until now + ChargeLease.
func (s *Subscription) LeaseCharge(now time.Time) {
	t := now.Add(ChargeLease)
	s.NextChargeAt, s.UpdatedAt = &t, now
}

// ChargeFailed records a failed renewal charge: the first one makes the subscription PAST_DUE,
// each one schedules the next retry, and when the retries are over it goes down to Booka Gratis
// (phase PG; before, it expired). Reports whether the plan ended.
func (s *Subscription) ChargeFailed(now time.Time) bool {
	if s.Status == StatusActive {
		s.Status, s.RenewalFailures = StatusPastDue, 0
	} else {
		s.RenewalFailures++
	}
	s.UpdatedAt = now
	if s.RenewalFailures >= RenewalRetries {
		s.DowngradeToFree(now)
		return true
	}
	next := now.Add(RetryInterval)
	s.NextChargeAt = &next
	return false
}

// RetentionDeadline is when the data of a business is deleted (nil while it does not apply): 30
// days after expiring, or after its creation for a business that never paid. Never for a business
// that ever had Booka Clínica (C1.5): its records are kept.
func (s Subscription) RetentionDeadline() *time.Time {
	var from time.Time
	switch {
	case s.ClinicalRetained:
		return nil
	case s.Status == StatusExpired && s.ExpiredAt != nil:
		from = *s.ExpiredAt
	case s.Status == StatusPendingPayment:
		from = s.CreatedAt
	default:
		return nil
	}
	t := from.Add(RetentionPeriod)
	return &t
}
