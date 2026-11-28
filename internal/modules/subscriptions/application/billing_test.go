package application_test

import (
	"context"
	"errors"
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
	// Retries a day apart (one fails with a network error); the third expires it.
	for day := 1; day <= 3; day++ {
		e.clk.Set(now.Add(time.Duration(day) * 24 * time.Hour))
		if err := e.svc.RunBilling(ctx); err != nil {
			t.Fatal(err)
		}
	}
	sub, _ = e.st.Get(e.biz)
	if sub.Status != domain.StatusExpired || len(charged) != 4 {
		t.Fatalf("after the retries: %s, %d charges", sub.Status, len(charged))
	}
	if ok, _ := e.svc.Entitled(ctx, e.biz); ok {
		t.Error("an expired subscription is not visible")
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

// The demo ending, the deletion ahead (7 days at least) and the deletion.
func TestNoticesAndRetention(t *testing.T) {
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
	// The demo expires (the hourly expiry): EXPIRED notice.
	e.clk.Set(trialEnd.Add(time.Hour))
	if n, err := e.svc.ExpireDueTrials(ctx); n != 1 || err != nil {
		t.Fatalf("expire: %d %v", n, err)
	}
	if len(notices(e, application.NoticeExpired)) != 1 {
		t.Error("the expiry must notice the owners")
	}
	expiredAt := trialEnd.Add(time.Hour)
	// 23 days later: the deletion notice (for day 30); nothing deleted yet.
	e.clk.Set(expiredAt.Add(23 * 24 * time.Hour))
	if err := e.svc.RunBilling(ctx); err != nil {
		t.Fatal(err)
	}
	if n := notices(e, application.NoticeDeletionWarning); len(n) != 1 || !n[0].Date.Equal(expiredAt.Add(domain.RetentionPeriod)) {
		t.Fatalf("deletion notices = %+v", n)
	}
	e.clk.Set(expiredAt.Add(domain.RetentionPeriod - time.Minute))
	_ = e.svc.RunBilling(ctx)
	if len(p.purged) != 0 {
		t.Fatal("deleted before the deadline")
	}
	// Day 30: deleted, audited, the images removed.
	e.clk.Set(expiredAt.Add(domain.RetentionPeriod + time.Minute))
	if err := e.svc.RunBilling(ctx); err != nil {
		t.Fatal(err)
	}
	if len(p.purged) != 1 || p.purged[0] != e.biz || len(p.files) != 1 || countActions(e.st.AuditActions(), application.AuditPurged) != 1 {
		t.Fatalf("purged %v files %v audit %v", p.purged, p.files, e.st.AuditActions())
	}
	// The real deletion removes the subscription with the business: nothing is due any more.
	e.st.Purge(e.biz)
	if err := e.svc.RunBilling(ctx); err != nil || len(p.purged) != 1 {
		t.Errorf("after the deletion: %v %v", err, p.purged)
	}
}

// A business noticed late (it expired long ago) gets the full 7 days; one that pays in between
// is not deleted; a failing deletion is reported and retried.
func TestRetentionSafety(t *testing.T) {
	ctx := context.Background()
	e := newPayEnv(t, false) // pending payment since now
	p := &purger{st: e.st}
	e.svc.SetPurger(p)
	sub, _ := e.st.Get(e.biz)
	late := sub.CreatedAt.Add(90 * 24 * time.Hour)
	e.clk.Set(late)
	if err := e.svc.RunBilling(ctx); err != nil {
		t.Fatal(err)
	}
	if len(p.purged) != 0 {
		t.Fatal("deleted without 7 days of notice")
	}
	if n := notices(e, application.NoticeDeletionWarning); len(n) != 1 || !n[0].Date.Equal(late.Add(domain.DeletionNoticeLead)) {
		t.Fatalf("late notice = %+v", n)
	}
	// It pays meanwhile: nothing is deleted.
	res, err := e.svc.Checkout(ctx, e.owner, e.biz, application.CheckoutInput{Plan: "solo", Period: "MONTHLY"})
	if err != nil {
		t.Fatal(err)
	}
	if err := e.event(t, "evt-late", res.Payment, domain.PaymentApproved, nil); err != nil {
		t.Fatal(err)
	}
	e.clk.Set(late.Add(8 * 24 * time.Hour))
	if err := e.svc.RunBilling(ctx); err != nil {
		t.Fatal(err)
	}
	if len(p.purged) != 0 {
		t.Error("a business that paid must not be deleted")
	}
	if sub, _ := e.st.Get(e.biz); sub.DeletionNoticeAt != nil {
		t.Error("paying clears the deletion notice")
	}

	// A failing deletion is reported (the job retries) and nothing is half done.
	e2 := newPayEnv(t, false)
	bad := &purger{st: e2.st, err: errors.New("fk violation")}
	e2.svc.SetPurger(bad)
	s2, _ := e2.st.Get(e2.biz)
	e2.clk.Set(s2.CreatedAt.Add(24 * 24 * time.Hour))
	_ = e2.svc.RunBilling(ctx)
	e2.clk.Set(s2.CreatedAt.Add(40 * 24 * time.Hour))
	if err := e2.svc.RunBilling(ctx); err == nil || len(bad.files) != 0 {
		t.Errorf("failing deletion: %v, files %v", err, bad.files)
	}
	if _, ok := e2.st.Get(e2.biz); !ok || countActions(e2.st.AuditActions(), application.AuditPurged) != 0 {
		t.Error("a failed deletion must roll back")
	}
}
