package application_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/lhbotero1985/booking-platform-backend/internal/modules/subscriptions/application"
	"github.com/lhbotero1985/booking-platform-backend/internal/modules/subscriptions/domain"
)

// lookupGateway answers the lookups of the reconciliation from a map of references.
type lookupGateway struct {
	testGateway
	tx    map[string]application.GatewayEvent
	fail  map[string]bool
	asked *[]string
}

func (g lookupGateway) LookupTransaction(_ context.Context, ref string) (application.GatewayEvent, bool, error) {
	*g.asked = append(*g.asked, ref)
	if g.fail[ref] {
		return application.GatewayEvent{}, false, errors.New("timeout")
	}
	ev, ok := g.tx[ref]
	return ev, ok, nil
}

// ADR-0036: the payments pending for 10 minutes to 48 hours are looked up; a final status is
// applied once (the event that arrives later changes nothing); not found, still pending or a
// failed lookup leave them pending; a gateway without lookups does nothing.
func TestReconcilePayments(t *testing.T) {
	ctx := context.Background()
	e := newPayEnv(t, false)
	if n, err := e.svc.ReconcilePayments(ctx); n != 0 || err != nil {
		t.Fatalf("gateway without lookups = %d %v", n, err)
	}
	var asked []string
	gw := lookupGateway{tx: map[string]application.GatewayEvent{}, fail: map[string]bool{}, asked: &asked}
	e.svc.SetPayments(gw, "https://app.test/pagos/resultado")

	checkout := func() domain.Payment {
		t.Helper()
		res, err := e.svc.Checkout(ctx, e.owner, e.biz, application.CheckoutInput{Plan: "solo", Period: "MONTHLY"})
		if err != nil {
			t.Fatal(err)
		}
		return res.Payment
	}
	old := checkout() // abandoned: older than the window
	e.clk.Advance(49 * time.Hour)
	failing, missing, pending, approved := checkout(), checkout(), checkout(), checkout()
	e.clk.Advance(application.ReconcileAfter)
	recent := checkout() // its event may still arrive
	gw.fail[failing.Reference] = true
	gw.tx[pending.Reference] = application.GatewayEvent{ID: "tx-p:PENDING", Reference: pending.Reference, Transaction: "tx-p", Status: domain.PaymentPending, Amount: pending.Amount, Currency: pending.Currency}
	gw.tx[approved.Reference] = application.GatewayEvent{ID: "tx-a:APPROVED", Reference: approved.Reference, Transaction: "tx-a", Status: domain.PaymentApproved, Amount: approved.Amount, Currency: approved.Currency}
	gw.tx[recent.Reference] = application.GatewayEvent{ID: "tx-r:APPROVED", Reference: recent.Reference, Transaction: "tx-r", Status: domain.PaymentApproved, Amount: recent.Amount, Currency: recent.Currency}

	n, err := e.svc.ReconcilePayments(ctx)
	if n != 1 || err == nil {
		t.Fatalf("reconcile = %d %v, want 1 and the failed lookup", n, err)
	}
	want := map[string]bool{failing.Reference: true, missing.Reference: true, pending.Reference: true, approved.Reference: true}
	if len(asked) != len(want) {
		t.Errorf("asked %d payments, want %d", len(asked), len(want))
	}
	for _, ref := range asked {
		if !want[ref] {
			t.Errorf("looked up %s (outside the window)", ref)
		}
	}
	for ref, st := range map[string]domain.PaymentStatus{
		old.Reference: domain.PaymentPending, failing.Reference: domain.PaymentPending, missing.Reference: domain.PaymentPending,
		pending.Reference: domain.PaymentPending, approved.Reference: domain.PaymentApproved, recent.Reference: domain.PaymentPending,
	} {
		if p, _ := e.st.Payment(ref); p.Status != st {
			t.Errorf("%s = %s, want %s", ref, p.Status, st)
		}
	}
	if sub, _ := e.st.Get(e.biz); sub.Status != domain.StatusActive || sub.PlanKey != "solo" {
		t.Errorf("the approved payment must activate the plan: %+v", sub)
	}
	// The webhook of the same transaction and status arrives late: applied once.
	if err := e.event(t, "tx-a:APPROVED", approved, domain.PaymentApproved, nil); err != nil {
		t.Fatal(err)
	}
	if n := countActions(e.st.AuditActions(), application.AuditPaid); n != 1 {
		t.Errorf("subscription.paid audited %d times, want 1", n)
	}
}
