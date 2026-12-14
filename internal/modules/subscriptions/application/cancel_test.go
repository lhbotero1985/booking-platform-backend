package application_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/lhbotero1985/booking-platform-backend/internal/modules/identity/contract"
	"github.com/lhbotero1985/booking-platform-backend/internal/modules/subscriptions/application"
	"github.com/lhbotero1985/booking-platform-backend/internal/modules/subscriptions/domain"
)

// A canceled renewal (ADR-0026): the plan stays visible until the end of the period; then it
// expires without a charge, with the expiry notice, and the retention applies.
func TestCancelRenewal(t *testing.T) {
	ctx := context.Background()
	var charged []application.ChargeRequest
	e := paid(t, nil, &charged)
	sub, _ := e.st.Get(e.biz)
	end := *sub.PeriodEnd

	// Not the owner: refused; nothing changes.
	if err := e.svc.CancelRenewal(ctx, contract.Principal{UserID: uuid.Must(uuid.NewV7())}, e.biz); err == nil {
		t.Fatal("a stranger canceled the renewal")
	}
	if err := e.svc.CancelRenewal(ctx, e.owner, e.biz); err != nil {
		t.Fatal(err)
	}
	if err := e.svc.CancelRenewal(ctx, e.owner, e.biz); err != nil { // repeated: no change
		t.Fatal(err)
	}
	if n := notices(e, application.NoticeRenewalCanceled); len(n) != 1 || !n[0].Date.Equal(end) {
		t.Errorf("cancellation notices = %+v, want one with the end of the plan", n)
	}
	if got := countAction(e, application.AuditRenewalCanceled); got != 1 {
		t.Errorf("cancellation audit entries = %d", got)
	}
	if sum, _ := e.svc.SummaryOf(ctx, e.biz); !sum.CancelAtPeriodEnd || !sum.Entitled {
		t.Errorf("summary = %+v: canceled and still visible", sum)
	}

	// The period ends: no charge, EXPIRED at its end, the expiry notice; nothing renews later.
	e.clk.Set(end.Add(time.Minute))
	for range 2 {
		if err := e.svc.RunBilling(ctx); err != nil {
			t.Fatal(err)
		}
	}
	sub, _ = e.st.Get(e.biz)
	if len(charged) != 0 || sub.Status != domain.StatusExpired || !sub.ExpiredAt.Equal(end) || sub.CancelAtPeriodEnd {
		t.Fatalf("after the period: charges %d, %+v", len(charged), sub)
	}
	if ok, _ := e.svc.Entitled(ctx, e.biz); ok {
		t.Error("an ended plan is not visible")
	}
	if n := notices(e, application.NoticeExpired); len(n) != 1 {
		t.Errorf("expiry notices = %d", len(n))
	}
	if d := sub.RetentionDeadline(); d == nil || !d.Equal(end.Add(domain.RetentionPeriod)) {
		t.Errorf("retention deadline = %v", d)
	}
	// Too late to resume: pay a plan instead.
	if err := e.svc.ResumeRenewal(ctx, e.owner, e.biz); !errors.Is(err, domain.ErrNotResumable) {
		t.Errorf("resume after the end: %v", err)
	}
}

// Resume before the end: the card is charged as usual.
func TestResumeRenewal(t *testing.T) {
	ctx := context.Background()
	var charged []application.ChargeRequest
	e := paid(t, nil, &charged)
	if err := e.svc.ResumeRenewal(ctx, e.owner, e.biz); err != nil || countAction(e, application.AuditRenewalResumed) != 0 {
		t.Fatalf("resume a renewal not canceled: %v (no change expected)", err)
	}
	if err := e.svc.CancelRenewal(ctx, e.owner, e.biz); err != nil {
		t.Fatal(err)
	}
	if err := e.svc.ResumeRenewal(ctx, e.owner, e.biz); err != nil {
		t.Fatal(err)
	}
	sub, _ := e.st.Get(e.biz)
	e.clk.Set(sub.PeriodEnd.Add(time.Minute))
	if err := e.svc.RunBilling(ctx); err != nil {
		t.Fatal(err)
	}
	if sub, _ = e.st.Get(e.biz); len(charged) != 1 || sub.Status != domain.StatusActive || countAction(e, application.AuditRenewalResumed) != 1 {
		t.Fatalf("resumed: charges %d, %+v", len(charged), sub)
	}
}

// Removing the card cancels the renewal; resuming needs a card; a PAST_DUE subscription expires
// when canceled; no renewal → ErrNotRenewing.
func TestRemovePaymentMethodAndPastDue(t *testing.T) {
	ctx := context.Background()
	e := paid(t, nil, nil)
	if err := e.svc.RemovePaymentMethod(ctx, e.owner, e.biz); err != nil {
		t.Fatal(err)
	}
	sub, _ := e.st.Get(e.biz)
	if sub.PaymentToken != "" || sub.PaymentMethodLabel != "" || !sub.CancelAtPeriodEnd || sub.Status != domain.StatusActive {
		t.Fatalf("after removing the card = %+v", sub)
	}
	if n := notices(e, application.NoticeRenewalCanceled); len(n) != 1 || countAction(e, application.AuditPaymentMethodRemoved) != 1 {
		t.Errorf("notices %d, audit %d", len(n), countAction(e, application.AuditPaymentMethodRemoved))
	}
	if err := e.svc.RemovePaymentMethod(ctx, e.owner, e.biz); err != nil || countAction(e, application.AuditPaymentMethodRemoved) != 1 {
		t.Errorf("no card left: %v (no change expected)", err)
	}
	if err := e.svc.ResumeRenewal(ctx, e.owner, e.biz); !errors.Is(err, domain.ErrPaymentMethodRequired) {
		t.Errorf("resume without a card: %v", err)
	}

	// PAST_DUE: canceling expires it now (the period is already over; no more retries).
	charges := []domain.PaymentStatus{domain.PaymentDeclined}
	p := paid(t, &charges, nil)
	sub, _ = p.st.Get(p.biz)
	now := sub.PeriodEnd.Add(time.Minute)
	p.clk.Set(now)
	if err := p.svc.RunBilling(ctx); err != nil {
		t.Fatal(err)
	}
	if sub, _ = p.st.Get(p.biz); sub.Status != domain.StatusPastDue {
		t.Fatalf("want PAST_DUE: %+v", sub)
	}
	if err := p.svc.CancelRenewal(ctx, p.owner, p.biz); err != nil {
		t.Fatal(err)
	}
	if sub, _ = p.st.Get(p.biz); sub.Status != domain.StatusExpired || !sub.ExpiredAt.Equal(now) || sub.NextChargeAt != nil {
		t.Fatalf("canceled while PAST_DUE = %+v", sub)
	}
	if n := notices(p, application.NoticeExpired); len(n) != 1 {
		t.Errorf("expiry notices = %d", len(n))
	}

	// A demo does not renew.
	d := newPayEnv(t, true)
	if err := d.svc.CancelRenewal(ctx, d.owner, d.biz); !errors.Is(err, domain.ErrNotRenewing) {
		t.Errorf("cancel a demo: %v", err)
	}
}

func countAction(e payEnv, action string) int {
	n := 0
	for _, a := range e.st.AuditActions() {
		if a == action {
			n++
		}
	}
	return n
}
