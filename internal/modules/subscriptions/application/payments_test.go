package application_test

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/lhbotero1985/booking-platform-backend/internal/modules/identity/contract"
	"github.com/lhbotero1985/booking-platform-backend/internal/modules/subscriptions/application"
	"github.com/lhbotero1985/booking-platform-backend/internal/modules/subscriptions/application/subtest"
	"github.com/lhbotero1985/booking-platform-backend/internal/modules/subscriptions/domain"
	"github.com/lhbotero1985/booking-platform-backend/internal/platform/clock"
)

// testGateway signs events with a fixed word; Fail makes the checkout fail; Charges answers the
// renewal charges in order (APPROVED when empty) and Charged records them.
type testGateway struct {
	Fail    error
	Charges *[]domain.PaymentStatus
	Charged *[]application.ChargeRequest
}

func (g testGateway) Charge(_ context.Context, r application.ChargeRequest) (application.ChargeResult, error) {
	if g.Charged != nil {
		*g.Charged = append(*g.Charged, r)
	}
	st := domain.PaymentApproved
	if g.Charges != nil && len(*g.Charges) > 0 {
		st, *g.Charges = (*g.Charges)[0], (*g.Charges)[1:]
	}
	if st == "" {
		return application.ChargeResult{}, errors.New("network")
	}
	return application.ChargeResult{Status: st, Transaction: "ch-" + r.Reference}, nil
}

func (testGateway) Name() string { return "test" }

func (g testGateway) CreateCheckout(_ context.Context, r application.CheckoutRequest) (string, error) {
	if g.Fail != nil {
		return "", g.Fail
	}
	return "https://gateway.test/pay/" + r.Reference + "?back=" + r.ReturnURL, nil
}

func (testGateway) ParseEvent(body []byte, header func(string) string) (application.GatewayEvent, error) {
	if header("X-Sig") == "untracked" {
		return application.GatewayEvent{}, application.ErrUnsupportedEvent
	}
	if header("X-Sig") != "ok" {
		return application.GatewayEvent{}, application.ErrInvalidSignature
	}
	var ev application.GatewayEvent
	if err := json.Unmarshal(body, &ev); err != nil {
		return application.GatewayEvent{}, application.ErrInvalidSignature
	}
	return ev, nil
}

func signed(string) string { return "ok" }

type payEnv struct {
	svc   *application.Service
	st    *subtest.Store
	clk   *clock.Fixed
	biz   uuid.UUID
	owner contract.Principal
}

func newPayEnv(t *testing.T, trial bool) payEnv {
	t.Helper()
	svc, st, clk := newService()
	svc.SetPayments(testGateway{}, "https://app.test/pagos/resultado")
	e := payEnv{svc: svc, st: st, clk: clk, biz: uuid.Must(uuid.NewV7()), owner: contract.Principal{UserID: uuid.Must(uuid.NewV7())}}
	owners[e.biz] = e.owner.UserID
	ownerID := e.owner.UserID
	if !trial {
		// The account already had its demo: this business is pending payment.
		if _, err := svc.StartSubscription(context.Background(), uuid.Must(uuid.NewV7()), ownerID); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := svc.StartSubscription(context.Background(), e.biz, ownerID); err != nil {
		t.Fatal(err)
	}
	return e
}

func (e payEnv) event(t *testing.T, id string, pay domain.Payment, st domain.PaymentStatus, change func(*application.GatewayEvent)) error {
	t.Helper()
	ev := application.GatewayEvent{
		ID: id, Reference: pay.Reference, Transaction: "tx-" + id, Status: st, Amount: pay.Amount, Currency: pay.Currency,
		Token: "tok-" + id, MethodLabel: "VISA •••• 4242",
	}
	if change != nil {
		change(&ev)
	}
	body, _ := json.Marshal(ev)
	return e.svc.HandlePaymentEvent(context.Background(), "test", body, signed)
}

// Paying during the demo: the gateway's approval activates the plan; the period starts when
// the demo ends; the card is kept for the renewal; events are applied once.
func TestCheckoutAndApproval(t *testing.T) {
	ctx := context.Background()
	e := newPayEnv(t, true)
	res, err := e.svc.Checkout(ctx, e.owner, e.biz, application.CheckoutInput{Plan: "pro", Period: "MONTHLY"})
	if err != nil {
		t.Fatal(err)
	}
	pay := res.Payment
	if pay.Status != domain.PaymentPending || pay.Amount != 5990000 || pay.Kind != domain.KindSubscribe || pay.Gateway != "test" ||
		!strings.HasPrefix(pay.Reference, "bk_") || len(pay.Reference) != 35 {
		t.Fatalf("payment = %+v", pay)
	}
	want := "https://gateway.test/pay/" + pay.Reference + "?back=https://app.test/pagos/resultado?businessId=" + e.biz.String() + "&paymentId=" + pay.ID.String()
	if res.CheckoutURL != want || pay.CheckoutURL != want {
		t.Errorf("checkout URL = %q, want %q", res.CheckoutURL, want)
	}
	if sum, _ := e.svc.SummaryOf(ctx, e.biz); sum.Status != "TRIALING" || sum.PlanKey != "" {
		t.Error("nothing changes before the gateway approves")
	}

	// A forged event, then the approval (twice: the retry changes nothing).
	if err := e.svc.HandlePaymentEvent(ctx, "test", []byte(`{}`), func(string) string { return "forged" }); !errors.Is(err, application.ErrInvalidSignature) {
		t.Fatalf("forged event: %v", err)
	}
	if err := e.svc.HandlePaymentEvent(ctx, "other", []byte(`{}`), signed); !errors.Is(err, application.ErrPaymentsDisabled) {
		t.Errorf("another gateway: %v", err)
	}
	// A verified event payments do not track (a Nequi token of Wompi) is acknowledged.
	if err := e.svc.HandlePaymentEvent(ctx, "test", []byte(`{}`), func(string) string { return "untracked" }); err != nil {
		t.Errorf("untracked event: %v", err)
	}
	for range 2 {
		if err := e.event(t, "evt-1", pay, domain.PaymentApproved, nil); err != nil {
			t.Fatal(err)
		}
	}
	sub, _ := e.st.Get(e.biz)
	demoEnd := sub.TrialEndsAt
	if sub.Status != domain.StatusActive || sub.PlanKey != "pro" || sub.Period != domain.PeriodMonthly || !sub.PeriodStart.Equal(*demoEnd) ||
		sub.PaymentToken != "tok-evt-1" || sub.PaymentMethodLabel != "VISA •••• 4242" {
		t.Fatalf("subscription after the approval = %+v", sub)
	}
	got, err := e.svc.Payment(ctx, e.owner, e.biz, pay.ID)
	if err != nil || got.Status != domain.PaymentApproved || got.GatewayTransaction != "tx-evt-1" || got.DecidedAt == nil {
		t.Fatalf("payment after the approval = %+v %v", got, err)
	}
	if n := countActions(e.st.AuditActions(), application.AuditPaid); n != 1 {
		t.Errorf("subscription.paid audited %d times, want 1", n)
	}
	// A later decline of the same payment changes nothing; the summary shows the paid period.
	if err := e.event(t, "evt-2", pay, domain.PaymentDeclined, nil); err != nil {
		t.Fatal(err)
	}
	if got, _ := e.svc.Payment(ctx, e.owner, e.biz, pay.ID); got.Status != domain.PaymentApproved {
		t.Error("a decided payment must not change")
	}
	sum, _ := e.svc.SummaryOf(ctx, e.biz)
	if sum.BillingPeriod != "MONTHLY" || sum.PeriodEnd == nil || sum.PaymentMethod != "VISA •••• 4242" || sum.Currency != "COP" {
		t.Errorf("summary = %+v", sum)
	}
	// The same plan and period again: it renews automatically.
	if _, err := e.svc.Checkout(ctx, e.owner, e.biz, application.CheckoutInput{Plan: "pro", Period: "MONTHLY"}); !errors.Is(err, domain.ErrAlreadySubscribed) {
		t.Errorf("same plan again: %v", err)
	}
	list, err := e.svc.Payments(ctx, e.owner, e.biz)
	if err != nil || len(list) != 1 {
		t.Errorf("payments = %d %v", len(list), err)
	}
}

func TestDeclineMismatchAndUnknown(t *testing.T) {
	ctx := context.Background()
	e := newPayEnv(t, false)
	res, err := e.svc.Checkout(ctx, e.owner, e.biz, application.CheckoutInput{Plan: "solo", Period: "ANNUAL"})
	if err != nil || res.Payment.Amount != 28704000 {
		t.Fatalf("checkout: %+v %v", res.Payment, err)
	}
	// An event about an unknown payment is acknowledged; a pending event changes nothing.
	if err := e.event(t, "evt-x", domain.Payment{Reference: "bk_unknown", Amount: 1, Currency: "COP"}, domain.PaymentApproved, nil); err != nil {
		t.Fatal(err)
	}
	if err := e.event(t, "evt-p", res.Payment, domain.PaymentPending, nil); err != nil {
		t.Fatal(err)
	}
	if err := e.event(t, "evt-d", res.Payment, domain.PaymentDeclined, nil); err != nil {
		t.Fatal(err)
	}
	if sub, _ := e.st.Get(e.biz); sub.Status != domain.StatusPendingPayment {
		t.Errorf("a decline must not activate: %s", sub.Status)
	}
	if p, _ := e.st.Payment(res.Payment.Reference); p.Status != domain.PaymentDeclined {
		t.Errorf("payment = %s", p.Status)
	}
	// An approval for another amount is refused: ERROR, audited, nothing activated.
	res2, _ := e.svc.Checkout(ctx, e.owner, e.biz, application.CheckoutInput{Plan: "solo", Period: "ANNUAL"})
	if err := e.event(t, "evt-m", res2.Payment, domain.PaymentApproved, func(ev *application.GatewayEvent) { ev.Amount = 100 }); err != nil {
		t.Fatal(err)
	}
	if p, _ := e.st.Payment(res2.Payment.Reference); p.Status != domain.PaymentError {
		t.Errorf("mismatched payment = %s", p.Status)
	}
	if sub, _ := e.st.Get(e.biz); sub.Status != domain.StatusPendingPayment || countActions(e.st.AuditActions(), application.AuditPaymentMismatch) != 1 {
		t.Errorf("mismatch: %s %v", sub.Status, e.st.AuditActions())
	}
}

// A change during a paid period: prorated and at once; a credit that covers it all charges
// nothing (no gateway).
func TestProratedChangeAndCredit(t *testing.T) {
	ctx := context.Background()
	e := newPayEnv(t, false)
	res, _ := e.svc.Checkout(ctx, e.owner, e.biz, application.CheckoutInput{Plan: "premium", Period: "MONTHLY"})
	if err := e.event(t, "evt-1", res.Payment, domain.PaymentApproved, nil); err != nil {
		t.Fatal(err)
	}
	// The same day: Premium unused (8 990 000) pays Solo; 6 000 000 stays as credit.
	down, err := e.svc.Checkout(ctx, e.owner, e.biz, application.CheckoutInput{Plan: "solo", Period: "MONTHLY"})
	if err != nil || down.CheckoutURL != "" || down.Payment.Status != domain.PaymentApproved || down.Payment.Gateway != application.GatewayCredit ||
		down.Payment.Amount != 0 || down.Payment.CreditApplied != 2990000 || down.Payment.Kind != domain.KindChange {
		t.Fatalf("downgrade paid by the credit = %+v %q %v", down.Payment, down.CheckoutURL, err)
	}
	sub, _ := e.st.Get(e.biz)
	if sub.PlanKey != "solo" || sub.Credit != 6000000 || sub.PaymentToken != "tok-evt-1" {
		t.Fatalf("after the downgrade: %+v", sub)
	}
	// Ten days later, Pro: the credit and the unused Solo pay part of it.
	e.clk.Advance(10 * 24 * time.Hour)
	up, err := e.svc.Checkout(ctx, e.owner, e.biz, application.CheckoutInput{Plan: "pro", Period: "MONTHLY"})
	// 20 of 30 days of Solo left: 1 993 300 (rounded down); with the 6 000 000 of credit Pro is
	// paid in full and 2 003 300 stay.
	if err != nil || up.Payment.Kind != domain.KindChange || up.Payment.CreditApplied != 5990000 || up.Payment.Amount != 0 {
		t.Fatalf("upgrade = %+v %v", up.Payment, err)
	}
	if sub, _ := e.st.Get(e.biz); sub.PlanKey != "pro" || sub.Credit != 6000000+1993300-5990000 {
		t.Errorf("after the upgrade: plan %s credit %d", sub.PlanKey, sub.Credit)
	}
}

func TestCheckoutRules(t *testing.T) {
	ctx := context.Background()
	e := newPayEnv(t, false)
	stranger := contract.Principal{UserID: uuid.Must(uuid.NewV7())}
	if _, err := e.svc.Checkout(ctx, stranger, e.biz, application.CheckoutInput{Plan: "pro", Period: "MONTHLY"}); !errors.Is(err, contract.ErrNotFound) {
		t.Errorf("stranger: %v", err)
	}
	var verr *application.ValidationError
	if _, err := e.svc.Checkout(ctx, e.owner, e.biz, application.CheckoutInput{Plan: "", Period: "WEEKLY"}); !errors.As(err, &verr) || len(verr.Fields) != 2 {
		t.Errorf("invalid input: %v", err)
	}
	if _, err := e.svc.Checkout(ctx, e.owner, e.biz, application.CheckoutInput{Plan: "gold", Period: "MONTHLY"}); !errors.Is(err, application.ErrPlanNotFound) {
		t.Errorf("unknown plan: %v", err)
	}
	if _, err := e.svc.Checkout(ctx, e.owner, e.biz, application.CheckoutInput{Plan: "gratis", Period: "MONTHLY"}); !errors.Is(err, application.ErrPlanNotPurchasable) {
		t.Errorf("free plan: %v", err)
	}
	active := counter{e.biz: 3}
	e.svc.SetProfessionalCounter(active)
	var small *application.PlanTooSmallError
	if _, err := e.svc.Checkout(ctx, e.owner, e.biz, application.CheckoutInput{Plan: "solo", Period: "MONTHLY"}); !errors.As(err, &small) {
		t.Errorf("plan too small: %v", err)
	}
	if _, err := e.svc.UpdatePlan(ctx, admin, "pro", application.PlanPatch{Active: ptr(false)}); err != nil {
		t.Fatal(err)
	}
	if _, err := e.svc.Checkout(ctx, e.owner, e.biz, application.CheckoutInput{Plan: "pro", Period: "MONTHLY"}); !errors.Is(err, application.ErrPlanInactive) {
		t.Errorf("inactive plan: %v", err)
	}
	// The gateway fails: 502 for the owner, the payment is left ERROR.
	e.svc.SetPayments(testGateway{Fail: errors.New("timeout")}, "https://app.test/pagos/resultado")
	res, err := e.svc.Checkout(ctx, e.owner, e.biz, application.CheckoutInput{Plan: "premium", Period: "MONTHLY"})
	if !errors.Is(err, application.ErrGateway) || res.Payment.Status != domain.PaymentError {
		t.Errorf("gateway failure: %+v %v", res.Payment, err)
	}
	// Without a gateway.
	e.svc.SetPayments(nil, "")
	if _, err := e.svc.Checkout(ctx, e.owner, e.biz, application.CheckoutInput{Plan: "premium", Period: "MONTHLY"}); !errors.Is(err, application.ErrPaymentsDisabled) {
		t.Errorf("no gateway: %v", err)
	}
	if _, err := e.svc.Payment(ctx, e.owner, e.biz, uuid.Must(uuid.NewV7())); !errors.Is(err, application.ErrPaymentNotFound) {
		t.Errorf("unknown payment: %v", err)
	}
	if _, err := e.svc.Payments(ctx, stranger, e.biz); !errors.Is(err, contract.ErrNotFound) {
		t.Errorf("stranger list: %v", err)
	}
}

func countActions(actions []string, want string) int {
	n := 0
	for _, a := range actions {
		if a == want {
			n++
		}
	}
	return n
}
