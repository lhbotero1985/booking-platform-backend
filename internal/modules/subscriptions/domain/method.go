package domain

import "time"

// SetPaymentMethod stores the payment method of the automatic renewal (ADR-0036), replacing the
// previous one. A PAST_DUE subscription is retried at once by the next billing run. The
// cancellation of the renewal is not undone (that is ResumeRenewal).
func (s *Subscription) SetPaymentMethod(token, label string, now time.Time) {
	s.PaymentToken, s.PaymentMethodLabel, s.UpdatedAt = token, label, now
	if s.Status == StatusPastDue {
		s.NextChargeAt = &now
	}
}
