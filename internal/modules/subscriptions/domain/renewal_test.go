package domain

import (
	"testing"
	"time"

	"github.com/google/uuid"
)

func paidMonthly(t *testing.T) Subscription {
	t.Helper()
	s := NewPendingPayment(uuid.Must(uuid.NewV7()), uuid.Must(uuid.NewV7()), t0)
	q, _ := s.Quote(pro, PeriodMonthly, t0)
	s.ApplyPayment(pay(q, pro, PeriodMonthly), "tok", "VISA", t0)
	return s
}

// A renewal that is charged: the next period follows the one that ended; the credit pays first.
func TestRenewalApproved(t *testing.T) {
	s := paidMonthly(t)
	end := *s.PeriodEnd
	if s.RenewalDue(end.Add(-time.Minute)) || !s.RenewalDue(end) {
		t.Fatal("a renewal is due when the period ends")
	}
	s.Credit = 1000000
	q := s.RenewalQuote(pro)
	if q.Kind != KindRenewal || q.Price != 5990000 || q.CreditApplied != 1000000 || q.Amount != 4990000 {
		t.Fatalf("renewal quote = %+v", q)
	}
	// The lease keeps the charge from starting twice.
	s.LeaseCharge(end)
	if s.RenewalDue(end.Add(30 * time.Minute)) {
		t.Error("a charge in flight must not be due")
	}
	if !s.RenewalDue(end.Add(ChargeLease)) {
		t.Error("an expired lease makes it due again")
	}
	now := end.Add(2 * time.Hour)
	s.ApplyPayment(Payment{Kind: KindRenewal, PlanKey: "pro", Period: PeriodMonthly, Price: q.Price, CreditApplied: q.CreditApplied, Amount: q.Amount}, "", "", now)
	if !s.PeriodStart.Equal(end) || !s.PeriodEnd.Equal(end.AddDate(0, 1, 0)) || s.Credit != 0 || s.NextChargeAt != nil || s.Status != StatusActive {
		t.Fatalf("renewed = %+v", s)
	}
	// Very late (the worker was down for over a period): the period starts now.
	late := s.PeriodEnd.AddDate(0, 2, 0)
	s.ApplyPayment(Payment{Kind: KindRenewal, PlanKey: "pro", Period: PeriodMonthly, Price: 5990000, Amount: 5990000}, "", "", late)
	if !s.PeriodStart.Equal(late) {
		t.Errorf("late renewal starts at %v, want now", s.PeriodStart)
	}
}

// A failed charge: PAST_DUE (still entitled), retried once a day 3 times, then EXPIRED; a payment
// in between restores it.
func TestRenewalFailures(t *testing.T) {
	s := paidMonthly(t)
	now := *s.PeriodEnd
	if s.ChargeFailed(now) || s.Status != StatusPastDue || s.RenewalFailures != 0 || !s.NextChargeAt.Equal(now.Add(RetryInterval)) {
		t.Fatalf("first failure = %+v", s)
	}
	if !s.Entitled(now) {
		t.Error("PAST_DUE stays visible")
	}
	if s.RenewalDue(now.Add(time.Hour)) || !s.RenewalDue(now.Add(RetryInterval)) {
		t.Error("the retry is due a day later")
	}
	for i := 1; i <= RenewalRetries; i++ {
		now = now.Add(RetryInterval)
		expired := s.ChargeFailed(now)
		if expired != (i == RenewalRetries) {
			t.Fatalf("retry %d: expired = %v (%+v)", i, expired, s)
		}
	}
	// Phase PG: down to Booka Gratis, visible, never charged again nor deleted.
	if !s.OnFree() || s.ExpiredAt != nil || s.NextChargeAt != nil || s.Period != "" || !s.Entitled(now) || s.RenewalDue(now.Add(48*time.Hour)) ||
		s.MetricStatus() != MetricFree || s.PaymentToken == "" {
		t.Fatalf("after the retries = %+v", s)
	}
	if d := s.RetentionDeadline(); d != nil {
		t.Errorf("retention deadline = %v", d)
	}

	// Paying by hand while PAST_DUE: active again, the retries forgotten.
	s = paidMonthly(t)
	now = *s.PeriodEnd
	s.ChargeFailed(now)
	q, _ := s.Quote(pro, PeriodMonthly, now.Add(time.Hour))
	s.ApplyPayment(pay(q, pro, PeriodMonthly), "tok2", "MASTERCARD", now.Add(time.Hour))
	if s.Status != StatusActive || s.RenewalFailures != 0 || s.NextChargeAt != nil || s.PaymentToken != "tok2" {
		t.Errorf("manual payment while past due = %+v", s)
	}
}

func TestRetentionDeadline(t *testing.T) {
	pending := NewPendingPayment(uuid.Must(uuid.NewV7()), uuid.Must(uuid.NewV7()), t0)
	if d := pending.RetentionDeadline(); d == nil || !d.Equal(t0.Add(RetentionPeriod)) {
		t.Errorf("pending business: %v", d)
	}
	for _, st := range []Status{StatusTrialing, StatusActive, StatusPastDue, StatusCanceled} {
		if (Subscription{Status: st}).RetentionDeadline() != nil {
			t.Errorf("%s has no deadline", st)
		}
	}
	if (Subscription{Status: StatusActive}).RenewalDue(t0) {
		t.Error("a courtesy subscription without a period never renews")
	}
}
