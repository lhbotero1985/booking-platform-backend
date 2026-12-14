package domain

import (
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"
)

var (
	five  = 5
	solo  = Plan{Key: "solo", MonthlyPrice: 2990000, AnnualPrice: 28704000, Currency: "COP"}
	pro   = Plan{Key: "pro", MaxProfessionals: &five, MonthlyPrice: 5990000, AnnualPrice: 57504000, Currency: "COP"}
	month = 30 * 24 * time.Hour
)

func pay(q Quote, plan Plan, period Period) Payment {
	return Payment{Kind: q.Kind, PlanKey: plan.Key, Period: period, Price: q.Price, CreditApplied: q.CreditApplied, Amount: q.Amount, Status: PaymentApproved}
}

func TestPeriods(t *testing.T) {
	for _, s := range []string{"MONTHLY", "ANNUAL"} {
		if _, err := ParsePeriod(s); err != nil {
			t.Error(err)
		}
	}
	if _, err := ParsePeriod("WEEKLY"); !errors.Is(err, ErrInvalidPeriod) {
		t.Errorf("WEEKLY: %v", err)
	}
	jan31 := time.Date(2026, 1, 31, 10, 0, 0, 0, time.UTC)
	if got := PeriodMonthly.End(jan31); !got.Equal(time.Date(2026, 3, 3, 10, 0, 0, 0, time.UTC)) {
		t.Errorf("monthly end of Jan 31 = %v (time.AddDate normalizes)", got)
	}
	if got := PeriodAnnual.End(jan31); !got.Equal(jan31.AddDate(1, 0, 0)) {
		t.Errorf("annual end = %v", got)
	}
	if pro.Price(PeriodAnnual) != 57504000 || pro.Price(PeriodMonthly) != 5990000 {
		t.Error("prices by period")
	}
}

// Paying during the demo: the paid period starts when the demo ends (decision of the user).
func TestSubscribeDuringTheDemo(t *testing.T) {
	s := NewTrial(uuid.Must(uuid.NewV7()), uuid.Must(uuid.NewV7()), t0)
	now := t0.Add(3 * 24 * time.Hour) // 4 days of demo left
	q, err := s.Quote(solo, PeriodMonthly, now)
	if err != nil || q.Kind != KindSubscribe || q.Amount != 2990000 || q.CreditApplied != 0 {
		t.Fatalf("quote = %+v %v", q, err)
	}
	s.ApplyPayment(pay(q, solo, PeriodMonthly), "tok_1", "VISA •••• 4242", now)
	demoEnd := t0.Add(TrialDuration)
	if s.Status != StatusActive || s.PlanKey != "solo" || s.Period != PeriodMonthly || !s.PeriodStart.Equal(demoEnd) ||
		!s.PeriodEnd.Equal(demoEnd.AddDate(0, 1, 0)) || s.PeriodAmount != 2990000 || s.PaymentToken != "tok_1" {
		t.Fatalf("after paying during the demo: %+v", s)
	}
	if !s.Entitled(now) || !s.Paid(now) {
		t.Error("a paid business is entitled at once")
	}
	// The same plan and period again: the renewal is automatic.
	if _, err := s.Quote(solo, PeriodMonthly, now); !errors.Is(err, ErrAlreadySubscribed) {
		t.Errorf("same plan again: %v", err)
	}
}

func TestSubscribeAfterTheDemo(t *testing.T) {
	s := NewPendingPayment(uuid.Must(uuid.NewV7()), uuid.Must(uuid.NewV7()), t0)
	q, _ := s.Quote(pro, PeriodAnnual, t0)
	s.ApplyPayment(pay(q, pro, PeriodAnnual), "", "", t0)
	if !s.PeriodStart.Equal(t0) || !s.PeriodEnd.Equal(t0.AddDate(1, 0, 0)) || s.PaymentToken != "" {
		t.Fatalf("pending business paid: %+v", s)
	}
}

// A change during a paid period applies at once with proration (decision of the user).
func TestProratedChange(t *testing.T) {
	s := NewPendingPayment(uuid.Must(uuid.NewV7()), uuid.Must(uuid.NewV7()), t0)
	q, _ := s.Quote(solo, PeriodMonthly, t0)
	s.ApplyPayment(pay(q, solo, PeriodMonthly), "tok_1", "VISA •••• 4242", t0)
	total := s.PeriodEnd.Sub(*s.PeriodStart)

	// Upgrade at the middle of the month: half of Solo (1 495 000) pays part of Pro.
	mid := t0.Add(total / 2)
	q, err := s.Quote(pro, PeriodMonthly, mid)
	if err != nil || q.Kind != KindChange || q.CreditApplied != 1495000 || q.Amount != 5990000-1495000 {
		t.Fatalf("upgrade quote = %+v %v", q, err)
	}
	s.ApplyPayment(pay(q, pro, PeriodMonthly), "", "", mid)
	if s.PlanKey != "pro" || !s.PeriodStart.Equal(mid) || s.Credit != 0 || s.PaymentToken != "tok_1" || s.PeriodAmount != 5990000 {
		t.Fatalf("after the upgrade: %+v", s)
	}

	// Downgrade right away: Pro unused (5 990 000) covers Solo; the rest stays as credit and
	// nothing is charged.
	q, _ = s.Quote(solo, PeriodMonthly, mid)
	if q.Amount != 0 || q.CreditApplied != 2990000 {
		t.Fatalf("downgrade quote = %+v", q)
	}
	s.ApplyPayment(pay(q, solo, PeriodMonthly), "", "", mid)
	if s.PlanKey != "solo" || s.Credit != 3000000 {
		t.Fatalf("after the downgrade: plan %s credit %d", s.PlanKey, s.Credit)
	}
	// The credit pays the next purchase first; a change of period alone is a change too.
	q, _ = s.Quote(solo, PeriodAnnual, mid)
	if q.Kind != KindChange || q.CreditApplied != 3000000+2990000 || q.Amount != 28704000-5990000 {
		t.Errorf("annual quote with credit = %+v", q)
	}
}

func TestUnusedValue(t *testing.T) {
	start := t0
	end := t0.Add(month)
	s := Subscription{Status: StatusActive, Period: PeriodMonthly, PeriodStart: &start, PeriodEnd: &end, PeriodAmount: 3000000}
	for _, tc := range []struct {
		at   time.Time
		want int64
	}{
		{t0, 3000000},
		{t0.Add(month / 3), 2000000},
		{t0.Add(month - time.Minute), 0}, // rounded down to whole units
		{end, 0},
		{t0.Add(-time.Hour), 3000000}, // a period that starts later is worth all of it
	} {
		if got := s.unused(tc.at); got != tc.want {
			t.Errorf("unused at %v = %d, want %d", tc.at.Sub(t0), got, tc.want)
		}
	}
	if (Subscription{Status: StatusTrialing}).unused(t0) != 0 {
		t.Error("a demo has no unused value")
	}
	exp := s
	exp.Status = StatusExpired
	if exp.Paid(t0) {
		t.Error("an expired subscription is not paid")
	}
}

func TestPaymentDecide(t *testing.T) {
	p := Payment{Status: PaymentPending}
	if err := p.Decide(PaymentApproved, t0); err != nil || p.DecidedAt == nil {
		t.Fatalf("decide: %v", err)
	}
	if err := p.Decide(PaymentDeclined, t0); !errors.Is(err, ErrPaymentNotPending) {
		t.Errorf("a decided payment cannot change: %v", err)
	}
	for _, s := range []string{"PENDING", "APPROVED", "DECLINED", "ERROR"} {
		if _, err := ParsePaymentStatus(s); err != nil {
			t.Error(err)
		}
	}
	if _, err := ParsePaymentStatus("VOIDED"); err == nil {
		t.Error("VOIDED is not a status")
	}
}

// S1 (phase 12): a change quoted on day 0 (the unused month of Solo as credit) and paid on day
// 29 cannot buy a whole Pro month: the credit it counted on is gone, so the period lasts what
// the payment and the credit left actually cover, and the shortfall is reported.
func TestApplyPaymentRecountsTheCredit(t *testing.T) {
	s := NewTrial(uuid.Must(uuid.NewV7()), uuid.Must(uuid.NewV7()), t0)
	q, _ := s.Quote(solo, PeriodMonthly, t0)
	s.ApplyPayment(pay(q, solo, PeriodMonthly), "", "", t0)
	change, err := s.Quote(pro, PeriodMonthly, t0.Add(time.Hour))
	if err != nil || change.Kind != KindChange || change.CreditApplied < 2_900_000 {
		t.Fatalf("change quoted on day 0: %+v %v", change, err)
	}
	late := t0.Add(29 * 24 * time.Hour)
	stale := s
	shortfall := stale.ApplyPayment(pay(change, pro, PeriodMonthly), "", "", late)
	paid := change.Amount + s.unused(late)
	if shortfall != pro.MonthlyPrice-paid || shortfall <= 0 {
		t.Fatalf("shortfall = %d, want %d", shortfall, pro.MonthlyPrice-paid)
	}
	full := PeriodMonthly.End(late).Sub(late)
	want := time.Duration(float64(full) * float64(paid) / float64(pro.MonthlyPrice))
	if got := stale.PeriodEnd.Sub(late); got != want || got >= full {
		t.Errorf("period = %v, want %v (not a whole month)", got, want)
	}
	if stale.PlanKey != "pro" || stale.Credit != 0 || stale.PeriodAmount != paid {
		t.Errorf("after the late payment: plan %s credit %d amount %d", stale.PlanKey, stale.Credit, stale.PeriodAmount)
	}

	// Paid at once, the same quote buys the whole month and keeps no shortfall.
	onTime := s
	if sf := onTime.ApplyPayment(pay(change, pro, PeriodMonthly), "", "", t0.Add(time.Hour)); sf != 0 ||
		!onTime.PeriodEnd.Equal(PeriodMonthly.End(t0.Add(time.Hour))) || onTime.PeriodAmount != pro.MonthlyPrice {
		t.Errorf("on time: shortfall %d, end %v, amount %d", sf, onTime.PeriodEnd, onTime.PeriodAmount)
	}
	// Two pending checkouts of the same quote, both paid: the credit is spent once. The second
	// change turns the first Pro period into credit, so what the business holds (the new
	// period plus its credit) is what it paid in cash, never more.
	twice := s
	twice.ApplyPayment(pay(change, pro, PeriodMonthly), "", "", t0.Add(time.Hour))
	twice.ApplyPayment(pay(change, pro, PeriodMonthly), "", "", t0.Add(2*time.Hour))
	cash := q.Amount + 2*change.Amount
	hour := pro.MonthlyPrice / 720 // the hour of Pro used between the two payments
	if held := twice.PeriodAmount + twice.Credit; held > cash || cash-held > hour+200 {
		t.Errorf("after two payments: holds %d, paid %d", held, cash)
	}
}
