package application_test

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/lhbotero1985/booking-platform-backend/internal/modules/subscriptions/application"
	"github.com/lhbotero1985/booking-platform-backend/internal/modules/subscriptions/domain"
)

// purger records the deletions (the in-memory store cannot be changed inside its transaction).
type purger struct {
	st     interface{ Purge(uuid.UUID) }
	purged []uuid.UUID
	files  []uuid.UUID
	err    error
}

func (p *purger) PurgeBusiness(_ context.Context, id uuid.UUID) error {
	if p.err != nil {
		return p.err
	}
	p.purged = append(p.purged, id)
	return nil
}

func (p *purger) DeleteFiles(_ context.Context, id uuid.UUID) error {
	p.files = append(p.files, id)
	return nil
}

// paid: a business that paid Pro monthly with a card (the payment approved by the gateway).
func paid(t *testing.T, charges *[]domain.PaymentStatus, charged *[]application.ChargeRequest) payEnv {
	t.Helper()
	e := newPayEnv(t, false)
	e.svc.SetPayments(testGateway{Charges: charges, Charged: charged}, "https://app.test/pagos/resultado")
	res, err := e.svc.Checkout(context.Background(), e.owner, e.biz, application.CheckoutInput{Plan: "pro", Period: "MONTHLY"})
	if err != nil {
		t.Fatal(err)
	}
	if err := e.event(t, "evt-paid", res.Payment, domain.PaymentApproved, nil); err != nil {
		t.Fatal(err)
	}
	return e
}

func notices(e payEnv, kind string) []application.Notice {
	var out []application.Notice
	for _, n := range e.st.Notices {
		if n.Kind == kind && n.BusinessID == e.biz {
			out = append(out, n)
		}
	}
	return out
}

// The period ends: the card is charged once and the next period follows.
func TestRenewalCharged(t *testing.T) {
	ctx := context.Background()
	var charged []application.ChargeRequest
	e := paid(t, nil, &charged)
	sub, _ := e.st.Get(e.biz)
	end := *sub.PeriodEnd
	if err := e.svc.RunBilling(ctx); err != nil || len(charged) != 0 {
		t.Fatalf("nothing is due yet: %v %d", err, len(charged))
	}
	e.clk.Set(end.Add(time.Minute))
	for range 2 { // a second run in the same hour charges nothing
		if err := e.svc.RunBilling(ctx); err != nil {
			t.Fatal(err)
		}
	}
	if len(charged) != 1 || charged[0].Token != "tok-evt-paid" || charged[0].Amount != 5990000 || charged[0].Currency != "COP" {
		t.Fatalf("charges = %+v", charged)
	}
	sub, _ = e.st.Get(e.biz)
	if sub.Status != domain.StatusActive || !sub.PeriodStart.Equal(end) || !sub.PeriodEnd.Equal(end.AddDate(0, 1, 0)) || sub.NextChargeAt != nil {
		t.Fatalf("renewed = %+v", sub)
	}
	list, _ := e.svc.Payments(ctx, e.owner, e.biz)
	if len(list) != 2 || list[0].Kind != domain.KindRenewal && list[1].Kind != domain.KindRenewal {
		t.Errorf("payments = %+v", list)
	}
}

// A declined card: PAST_DUE (still visible), retried once a day 3 times, then EXPIRED; each step
// notices the owners.
func TestRenewalFailsAndExpires(t *testing.T) {
	ctx := context.Background()
	charges := []domain.PaymentStatus{domain.PaymentDeclined, domain.PaymentDeclined, "", domain.PaymentDeclined}
	var charged []application.ChargeRequest
	e := paid(t, &charges, &charged)
	sub, _ := e.st.Get(e.biz)
	now := sub.PeriodEnd.Add(time.Minute)
	e.clk.Set(now)
	if err := e.svc.RunBilling(ctx); err != nil {
		t.Fatal(err)
	}
	sub, _ = e.st.Get(e.biz)
	if sub.Status != domain.StatusPastDue || !sub.NextChargeAt.Equal(now.Add(24*time.Hour)) {
		t.Fatalf("after the first failure = %+v", sub)
	}
	if ok, _ := e.svc.Entitled(ctx, e.biz); !ok {
		t.Error("PAST_DUE stays visible")
	}
	if n := notices(e, application.NoticePaymentFailed); len(n) != 1 || !n[0].Date.Equal(now.Add(24*time.Hour)) {
		t.Errorf("payment failed notices = %+v", n)
	}
	// Retries a day apart (one fails with a network error); after the third it goes down to Booka
	// Gratis (phase PG).
	for day := 1; day <= 3; day++ {
		e.clk.Set(now.Add(time.Duration(day) * 24 * time.Hour))
		if err := e.svc.RunBilling(ctx); err != nil {
			t.Fatal(err)
		}
	}
	sub, _ = e.st.Get(e.biz)
	if !sub.OnFree() || len(charged) != 4 {
		t.Fatalf("after the retries: %s %s, %d charges", sub.Status, sub.PlanKey, len(charged))
	}
	if ok, _ := e.svc.Entitled(ctx, e.biz); !ok {
		t.Error("a business on Booka Gratis stays visible")
	}
	if len(notices(e, application.NoticePaymentFailed)) != 3 || len(notices(e, application.NoticeExpired)) != 1 {
		t.Errorf("notices = %+v", e.st.Notices)
	}
	if countActions(e.st.AuditActions(), application.AuditExpired) != 1 || countActions(e.st.AuditActions(), application.AuditPastDue) != 3 {
		t.Errorf("audit = %v", e.st.AuditActions())
	}
	// Paying by hand reactivates it.
	res, err := e.svc.Checkout(ctx, e.owner, e.biz, application.CheckoutInput{Plan: "pro", Period: "MONTHLY"})
	if err != nil {
		t.Fatal(err)
	}
	if err := e.event(t, "evt-again", res.Payment, domain.PaymentApproved, nil); err != nil {
		t.Fatal(err)
	}
	if sub, _ = e.st.Get(e.biz); sub.Status != domain.StatusActive || sub.RenewalFailures != 0 {
		t.Errorf("reactivated = %+v", sub)
	}
}

// A renewal the credit pays: no charge. A paid subscription without a card: PAST_DUE at once.
func TestRenewalCreditAndNoCard(t *testing.T) {
	ctx := context.Background()
	var charged []application.ChargeRequest
	e := paid(t, nil, &charged)
	// Down to Solo the same day: the unused Pro leaves 3 000 000 of credit, enough for a month of Solo.
	if _, err := e.svc.Checkout(ctx, e.owner, e.biz, application.CheckoutInput{Plan: "solo", Period: "MONTHLY"}); err != nil {
		t.Fatal(err)
	}
	sub, _ := e.st.Get(e.biz)
	e.clk.Set(sub.PeriodEnd.Add(time.Minute))
	if err := e.svc.RunBilling(ctx); err != nil {
		t.Fatal(err)
	}
	if sub, _ = e.st.Get(e.biz); len(charged) != 0 || sub.Status != domain.StatusActive || sub.Credit != 3000000-2990000 {
		t.Fatalf("renewal paid by the credit: %d charges, %+v", len(charged), sub)
	}
	// Without a card: PAST_DUE at once, the owners are told.
	sub.PaymentToken = ""
	e.st.Set(sub)
	e.clk.Set(sub.PeriodEnd.Add(time.Minute))
	if err := e.svc.RunBilling(ctx); err != nil {
		t.Fatal(err)
	}
	if sub, _ = e.st.Get(e.biz); sub.Status != domain.StatusPastDue || len(charged) != 0 {
		t.Errorf("no card: %s, %d charges", sub.Status, len(charged))
	}
}

// The demo ending notice; the demo goes down to Booka Gratis (phase PG, PG-B3) and nothing is
// deleted afterwards, nor a business left EXPIRED or pending payment before the phase.
func TestNoticesAndNoDeletion(t *testing.T) {
	ctx := context.Background()
	e := newPayEnv(t, true)
	p := &purger{st: e.st}
	e.svc.SetPurger(p)
	sub, _ := e.st.Get(e.biz)
	trialEnd := *sub.TrialEndsAt
	e.clk.Set(trialEnd.Add(-3 * 24 * time.Hour))
	_ = e.svc.RunBilling(ctx)
	if len(notices(e, application.NoticeTrialEnding)) != 0 {
		t.Fatal("3 days before is too early")
	}
	e.clk.Set(trialEnd.Add(-47 * time.Hour))
	for range 2 {
		if err := e.svc.RunBilling(ctx); err != nil {
			t.Fatal(err)
		}
	}
	if n := notices(e, application.NoticeTrialEnding); len(n) != 1 || !n[0].Date.Equal(trialEnd) {
		t.Fatalf("trial notices = %+v", n)
	}
	// The demo ends (the hourly job): Booka Gratis, visible, the owners told.
	e.clk.Set(trialEnd.Add(time.Hour))
	if n, err := e.svc.ExpireDueTrials(ctx); n != 1 || err != nil {
		t.Fatalf("expire: %d %v", n, err)
	}
	if sub, _ := e.st.Get(e.biz); !sub.OnFree() || sub.TrialEndsAt != nil || sub.ExpiredAt != nil {
		t.Fatalf("after the demo: %+v", sub)
	}
	if ok, _ := e.svc.Entitled(ctx, e.biz); !ok {
		t.Error("a business on Booka Gratis stays visible")
	}
	if len(notices(e, application.NoticeExpired)) != 1 {
		t.Error("the end of the demo must notice the owners")
	}
	// Legacy rows: one EXPIRED long ago, one pending payment.
	legacy, pending := uuid.Must(uuid.NewV7()), uuid.Must(uuid.NewV7())
	long := trialEnd.Add(-90 * 24 * time.Hour)
	e.st.Set(domain.Subscription{BusinessID: legacy, Status: domain.StatusExpired, ExpiredAt: &long, CreatedAt: long, UpdatedAt: long})
	e.st.Set(domain.Subscription{BusinessID: pending, Status: domain.StatusPendingPayment, CreatedAt: long, UpdatedAt: long})
	for _, d := range []time.Duration{23, 31, 90} {
		e.clk.Set(trialEnd.Add(d * 24 * time.Hour))
		if err := e.svc.RunBilling(ctx); err != nil {
			t.Fatal(err)
		}
	}
	if len(notices(e, application.NoticeDeletionWarning)) != 0 || len(p.purged) != 0 || countActions(e.st.AuditActions(), application.AuditPurged) != 0 {
		t.Fatalf("deletion notices %+v, purged %v", notices(e, application.NoticeDeletionWarning), p.purged)
	}
}
