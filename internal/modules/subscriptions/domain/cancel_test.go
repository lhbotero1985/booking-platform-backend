package domain

import (
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"
)

// paidSub is an ACTIVE monthly period from t0 with a card.
func paidSub(t0 time.Time) Subscription {
	s := NewPendingPayment(uuid.Must(uuid.NewV7()), uuid.Must(uuid.NewV7()), t0)
	s.ApplyPayment(Payment{Kind: KindSubscribe, PlanKey: "pro", Period: PeriodMonthly, Price: 5990000, Amount: 5990000}, "tok", "VISA •••• 4242", t0)
	return s
}

// TestCancelRenewalRules (ADR-0026).
func TestCancelRenewalRules(t *testing.T) {
	t0 := time.Date(2026, 12, 1, 15, 0, 0, 0, time.UTC)
	s := paidSub(t0)
	end := *s.PeriodEnd
	if out, err := s.CancelRenewal(t0); err != nil || out != CancelScheduled || !s.CancelAtPeriodEnd || s.Status != StatusActive {
		t.Fatalf("cancel: %v %v %+v", out, err, s)
	}
	if out, _ := s.CancelRenewal(t0); out != CancelUnchanged {
		t.Error("a second cancel changes nothing")
	}
	// Still due for the job (it ends it instead of charging); not before the end.
	if s.EndCanceled(end.Add(-time.Second)) || !s.RenewalDue(end) {
		t.Fatal("ends exactly at the end of the period")
	}
	// A renewal payment (a charge already in flight) keeps the cancellation; a change paid by the
	// credit too; a payment with a card clears it.
	r := s
	r.ApplyPayment(Payment{Kind: KindRenewal, PlanKey: "pro", Period: PeriodMonthly, Price: 5990000, Amount: 5990000}, "tok", "VISA", end)
	if !r.CancelAtPeriodEnd {
		t.Error("a renewal keeps the cancellation")
	}
	c := s
	c.ApplyPayment(Payment{Kind: KindChange, PlanKey: "solo", Period: PeriodMonthly, Price: 2990000, CreditApplied: 2990000}, "", "", t0)
	if !c.CancelAtPeriodEnd {
		t.Error("a change paid by the credit keeps the cancellation")
	}
	c.ApplyPayment(Payment{Kind: KindChange, PlanKey: "premium", Period: PeriodMonthly, Price: 8990000, Amount: 8990000}, "tok2", "MC", t0)
	if c.CancelAtPeriodEnd {
		t.Error("a payment with a card clears the cancellation")
	}
	// Phase PG: the plan ends on Booka Gratis at the end of its period.
	if !s.EndCanceled(end.Add(time.Hour)) || !s.OnFree() || s.ExpiredAt != nil || s.PeriodEnd != nil || !s.UpdatedAt.Equal(end.Add(time.Hour)) || s.CancelAtPeriodEnd {
		t.Fatalf("end: %+v", s)
	}
	if _, err := s.ResumeRenewal(end.Add(time.Hour)); !errors.Is(err, ErrNotResumable) {
		t.Errorf("resume after the end: %v", err)
	}
	// Courtesy without a period, demo, pending payment: nothing renews.
	for _, st := range []Subscription{
		NewTrial(uuid.Must(uuid.NewV7()), uuid.Must(uuid.NewV7()), t0),
		NewPendingPayment(uuid.Must(uuid.NewV7()), uuid.Must(uuid.NewV7()), t0),
	} {
		st.ActivateCourtesy(t0)
		if _, err := st.CancelRenewal(t0); !errors.Is(err, ErrNotRenewing) {
			t.Errorf("courtesy without a period: %v", err)
		}
	}
	// Removing the card: cancels; without a card nothing; resuming needs one.
	p := paidSub(t0)
	if removed, out := p.RemovePaymentMethod(t0); !removed || out != CancelScheduled || p.PaymentToken != "" || p.PaymentMethodLabel != "" {
		t.Fatalf("remove: %v %v %+v", removed, out, p)
	}
	if removed, _ := p.RemovePaymentMethod(t0); removed {
		t.Error("no card to remove")
	}
	if _, err := p.ResumeRenewal(t0); !errors.Is(err, ErrPaymentMethodRequired) {
		t.Errorf("resume without a card: %v", err)
	}
	// A plan that ended on Booka Gratis keeping its card: the card goes, nothing to cancel.
	x := paidSub(t0)
	x.ChargeFailed(end)
	x.ChargeFailed(end)
	x.ChargeFailed(end)
	if x.ChargeFailed(end); !x.OnFree() {
		t.Fatalf("want Booka Gratis: %+v", x)
	}
	if removed, out := x.RemovePaymentMethod(end); !removed || out != CancelUnchanged || !x.OnFree() {
		t.Errorf("remove the card of a free subscription: %v %v %+v", removed, out, x)
	}
}
