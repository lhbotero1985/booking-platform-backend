package domain

// Cancel the automatic renewal (phase 11B, P-15, ADR-0026): the owner stops the renewal and the
// plan stays until the end of the paid period, when it expires (the usual notices and the 30-day
// retention follow). Removing the card cancels it too. Paying a plan with a card (subscribe or
// change through the gateway) means the owner goes on: it clears the cancellation.

import (
	"errors"
	"time"
)

// Errors of the cancellation.
var (
	// ErrNotRenewing: there is no automatic renewal to cancel (demo, pending payment, expired,
	// courtesy without a paid period).
	ErrNotRenewing = errors.New("subscriptions: the subscription does not renew automatically")
	// ErrNotResumable: the renewal can only be resumed during the paid period.
	ErrNotResumable = errors.New("subscriptions: only a paid period can resume its renewal")
	// ErrPaymentMethodRequired: resuming needs a card to charge.
	ErrPaymentMethodRequired = errors.New("subscriptions: a card is needed to renew")
)

// CancelOutcome is what a cancellation did.
type CancelOutcome int

// Outcomes of CancelRenewal and RemovePaymentMethod.
const (
	// CancelUnchanged: nothing changed (already canceled, or no card to remove).
	CancelUnchanged CancelOutcome = iota
	// CancelScheduled: the plan ends at PeriodEnd without renewing.
	CancelScheduled
	// CancelExpired: the subscription was PAST_DUE (its period already over): it expired now.
	CancelExpired
)

// CancelRenewal stops the automatic renewal at now: during a paid period (ACTIVE) the plan ends
// at PeriodEnd; a PAST_DUE subscription (its period over, retries pending) expires now. Already
// canceled is CancelUnchanged; without a renewal, ErrNotRenewing.
func (s *Subscription) CancelRenewal(now time.Time) (CancelOutcome, error) {
	switch {
	case s.Status == StatusActive && s.Period != "" && s.PeriodEnd != nil:
		if s.CancelAtPeriodEnd {
			return CancelUnchanged, nil
		}
		s.CancelAtPeriodEnd, s.UpdatedAt = true, now
		return CancelScheduled, nil
	case s.Status == StatusPastDue:
		s.expire(now)
		return CancelExpired, nil
	default:
		return CancelUnchanged, ErrNotRenewing
	}
}

// ResumeRenewal undoes a cancellation while the paid period lasts and a card is stored.
// Not canceled is a no-op (false).
func (s *Subscription) ResumeRenewal(now time.Time) (bool, error) {
	if s.Status != StatusActive || s.PeriodEnd == nil || !s.PeriodEnd.After(now) {
		return false, ErrNotResumable
	}
	if !s.CancelAtPeriodEnd {
		return false, nil
	}
	if s.PaymentToken == "" {
		return false, ErrPaymentMethodRequired
	}
	s.CancelAtPeriodEnd, s.UpdatedAt = false, now
	return true, nil
}

// RemovePaymentMethod forgets the card (removed is false without one) and, with it, the renewal:
// cancel is what CancelRenewal did (CancelUnchanged when there was none to cancel).
func (s *Subscription) RemovePaymentMethod(now time.Time) (removed bool, cancel CancelOutcome) {
	if s.PaymentToken == "" && s.PaymentMethodLabel == "" {
		return false, CancelUnchanged
	}
	s.PaymentToken, s.PaymentMethodLabel, s.UpdatedAt = "", "", now
	cancel, _ = s.CancelRenewal(now) // ErrNotRenewing: only the card to forget
	return true, cancel
}

// EndCanceled reports whether the paid period of a canceled subscription is over at now and, if
// so, expires it at the end of that period (the renewal job calls it instead of charging).
func (s *Subscription) EndCanceled(now time.Time) bool {
	if !s.CancelAtPeriodEnd || s.Status != StatusActive || s.PeriodEnd == nil || s.PeriodEnd.After(now) {
		return false
	}
	s.expire(*s.PeriodEnd)
	s.UpdatedAt = now
	return true
}

// EndPaused ends, without a charge, the plan of a business its owner paused (ADR-0029: no
// renewal while inactive): it expires at the end of its paid period, or now when it was already
// PAST_DUE. False when the period has not ended.
func (s *Subscription) EndPaused(now time.Time) bool {
	switch {
	case s.Status == StatusActive && s.PeriodEnd != nil && !s.PeriodEnd.After(now):
		s.expire(*s.PeriodEnd)
	case s.Status == StatusPastDue:
		s.expire(now)
	default:
		return false
	}
	s.UpdatedAt = now
	return true
}

// expire ends the paid plan at `at`: the business goes down to Booka Gratis (phase PG).
func (s *Subscription) expire(at time.Time) { s.DowngradeToFree(at) }
