package domain

import (
	"testing"
	"time"
)

func TestSetPaymentMethod(t *testing.T) {
	now := time.Date(2026, 12, 12, 10, 0, 0, 0, time.UTC)
	later := now.Add(24 * time.Hour)
	s := Subscription{Status: StatusActive, PaymentToken: "old", PaymentMethodLabel: "VISA •••• 0001", NextChargeAt: &later, CancelAtPeriodEnd: true}
	s.SetPaymentMethod("CARD:1", "VISA •••• 4242", now)
	if s.PaymentToken != "CARD:1" || s.PaymentMethodLabel != "VISA •••• 4242" || !s.UpdatedAt.Equal(now) || !s.NextChargeAt.Equal(later) || !s.CancelAtPeriodEnd {
		t.Errorf("active = %+v", s)
	}
	s.Status = StatusPastDue
	s.SetPaymentMethod("NEQUI:2", "Nequi •••• 1703", now)
	if s.NextChargeAt == nil || !s.NextChargeAt.Equal(now) {
		t.Errorf("a PAST_DUE subscription must be retried at once: %v", s.NextChargeAt)
	}
}
