package application_test

import (
	"context"
	"errors"
	"sort"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/lhbotero1985/booking-platform-backend/internal/modules/identity/contract"
	"github.com/lhbotero1985/booking-platform-backend/internal/modules/subscriptions/application"
	"github.com/lhbotero1985/booking-platform-backend/internal/modules/subscriptions/domain"
)

// methodGateway stores methods like Wompi: "tok-ok" is stored, "tok-declined" and "tok-accept"
// are refused, "tok-down" fails; atCheckout makes the checkout charge the stored method.
type methodGateway struct {
	testGateway
	saved      *[]application.SaveMethodRequest
	atCheckout bool
}

func (methodGateway) MethodSetup(context.Context) (application.MethodSetup, error) {
	return application.MethodSetup{Gateway: "test", PublicKey: "pub_test_unit", TermsToken: "terms", PersonalDataToken: "data"}, nil
}

func (g methodGateway) SaveMethod(_ context.Context, r application.SaveMethodRequest) (application.SavedMethod, error) {
	*g.saved = append(*g.saved, r)
	switch r.Token {
	case "tok-ok":
		return application.SavedMethod{Token: r.Type + ":3891", Label: "VISA •••• " + r.LastFour}, nil
	case "tok-declined":
		return application.SavedMethod{}, application.ErrMethodDeclined
	case "tok-accept":
		return application.SavedMethod{}, application.ErrInvalidAcceptance
	default:
		return application.SavedMethod{}, errors.New("connection reset")
	}
}

func (g methodGateway) ChargesStoredMethodAtCheckout() bool { return g.atCheckout }

type emails struct{}

func (emails) AccountEmail(context.Context, uuid.UUID) (string, error) {
	return "dueno@example.test", nil
}

func (emails) OwnerEmails(context.Context, uuid.UUID) ([]string, error) {
	return []string{"primero@example.test", "segundo@example.test"}, nil
}

func validMethod() application.SavePaymentMethodInput {
	return application.SavePaymentMethodInput{
		Type: "card", Token: "tok-ok", TermsToken: "eyJhbGciOiJIUzI1NiJ9.e30.sig", PersonalDataToken: "eyJhbGciOiJIUzI1NiJ9.e31.sig",
		Brand: "VISA", LastFour: "4242",
	}
}

// ADR-0036: the owner stores a method tokenized by the client; the gateway stores it first; it
// replaces the previous one and is audited; invalid input, a refusal or a failure stores nothing.
func TestSavePaymentMethod(t *testing.T) {
	ctx := context.Background()
	e := newPayEnv(t, true)
	e.svc.SetEmails(emails{})
	// A gateway that does not store methods.
	if _, err := e.svc.PaymentMethodSetup(ctx, e.owner, e.biz); !errors.Is(err, application.ErrPaymentsDisabled) {
		t.Errorf("setup without method gateway = %v", err)
	}
	if _, err := e.svc.SavePaymentMethod(ctx, e.owner, e.biz, validMethod()); !errors.Is(err, application.ErrPaymentsDisabled) {
		t.Errorf("save without method gateway = %v", err)
	}
	var saved []application.SaveMethodRequest
	e.svc.SetPayments(methodGateway{saved: &saved}, "https://app.test/pagos/resultado")

	if s, err := e.svc.PaymentMethodSetup(ctx, e.owner, e.biz); err != nil || s.PublicKey != "pub_test_unit" || s.TermsToken != "terms" {
		t.Errorf("setup = %+v %v", s, err)
	}
	if _, err := e.svc.PaymentMethodSetup(ctx, someone, e.biz); !errors.Is(err, contract.ErrNotFound) {
		t.Errorf("another account's setup = %v", err)
	}
	if _, err := e.svc.SavePaymentMethod(ctx, someone, e.biz, validMethod()); !errors.Is(err, contract.ErrNotFound) {
		t.Errorf("another account's save = %v", err)
	}

	bad := application.SavePaymentMethodInput{Type: "PSE", Token: "tok with spaces", TermsToken: "", PersonalDataToken: "<x>", Brand: "4242", LastFour: "42"}
	_, err := e.svc.SavePaymentMethod(ctx, e.owner, e.biz, bad)
	var verr *application.ValidationError
	if !errors.As(err, &verr) {
		t.Fatalf("invalid input = %v", err)
	}
	var fields []string
	for _, f := range verr.Fields {
		fields = append(fields, f.Field+"="+f.Code)
	}
	sort.Strings(fields)
	want := []string{"brand=INVALID_BRAND", "lastFour=INVALID_LAST_FOUR", "personalDataAcceptanceToken=INVALID_TOKEN",
		"termsAcceptanceToken=REQUIRED", "token=INVALID_TOKEN", "type=INVALID_METHOD_TYPE"}
	if len(fields) != len(want) {
		t.Fatalf("fields = %v, want %v", fields, want)
	}
	for i := range want {
		if fields[i] != want[i] {
			t.Errorf("fields = %v, want %v", fields, want)
			break
		}
	}
	for tok, wantErr := range map[string]error{"tok-declined": application.ErrMethodDeclined, "tok-accept": application.ErrInvalidAcceptance, "tok-down": application.ErrGateway} {
		in := validMethod()
		in.Token = tok
		if _, err := e.svc.SavePaymentMethod(ctx, e.owner, e.biz, in); !errors.Is(err, wantErr) {
			t.Errorf("%s = %v, want %v", tok, err, wantErr)
		}
	}
	if sub, _ := e.st.Get(e.biz); sub.PaymentToken != "" || countActions(e.st.AuditActions(), application.AuditPaymentMethodSaved) != 0 {
		t.Fatalf("a refused method must not be stored: %+v", sub)
	}
	if len(saved) != 3 {
		t.Fatalf("the gateway was asked %d times, want 3 (never with invalid input)", len(saved))
	}

	label, err := e.svc.SavePaymentMethod(ctx, e.owner, e.biz, validMethod())
	if err != nil || label != "VISA •••• 4242" {
		t.Fatalf("save = %q %v", label, err)
	}
	r := saved[len(saved)-1]
	if r.Type != "CARD" || r.CustomerEmail != "dueno@example.test" || r.TermsToken != validMethod().TermsToken || r.Brand != "VISA" || r.LastFour != "4242" {
		t.Errorf("request to the gateway = %+v", r)
	}
	sub, _ := e.st.Get(e.biz)
	if sub.PaymentToken != "CARD:3891" || sub.PaymentMethodLabel != "VISA •••• 4242" || sub.Status != domain.StatusTrialing {
		t.Errorf("subscription = %+v", sub)
	}
	if countActions(e.st.AuditActions(), application.AuditPaymentMethodSaved) != 1 {
		t.Error("the stored method must be audited")
	}
	if sum, _ := e.svc.SummaryOf(ctx, e.biz); sum.PaymentMethod != "VISA •••• 4242" {
		t.Errorf("summary = %+v", sum)
	}
}

// ADR-0036: with Wompi the checkout charges the stored method (no checkout page): approved
// activates the plan; a decline leaves the subscription as it was (no PAST_DUE); a failure is
// ErrGateway with an ERROR payment. Without a stored method the checkout page is used.
func TestCheckoutChargesStoredMethod(t *testing.T) {
	ctx := context.Background()
	e := newPayEnv(t, false)
	e.svc.SetEmails(emails{})
	var saved []application.SaveMethodRequest
	var charged []application.ChargeRequest
	charges := []domain.PaymentStatus{domain.PaymentApproved, domain.PaymentDeclined, ""}
	gw := methodGateway{testGateway: testGateway{Charges: &charges, Charged: &charged}, saved: &saved, atCheckout: true}
	e.svc.SetPayments(gw, "https://app.test/pagos/resultado")

	res, err := e.svc.Checkout(ctx, e.owner, e.biz, application.CheckoutInput{Plan: "solo", Period: "MONTHLY"})
	if err != nil || res.CheckoutURL == "" || len(charged) != 0 {
		t.Fatalf("without a stored method = %+v %v (charges %d)", res, err, len(charged))
	}
	if _, err := e.svc.SavePaymentMethod(ctx, e.owner, e.biz, validMethod()); err != nil {
		t.Fatal(err)
	}
	res, err = e.svc.Checkout(ctx, e.owner, e.biz, application.CheckoutInput{Plan: "pro", Period: "MONTHLY"})
	if err != nil || res.CheckoutURL != "" || res.Payment.Status != domain.PaymentApproved || res.Payment.GatewayTransaction == "" {
		t.Fatalf("charged at the checkout = %+v %v", res, err)
	}
	if c := charged[0]; c.Token != "CARD:3891" || c.CustomerEmail != "dueno@example.test" || c.Amount != res.Payment.Amount || c.Reference != res.Payment.Reference {
		t.Errorf("charge = %+v", c)
	}
	if sub, _ := e.st.Get(e.biz); sub.Status != domain.StatusActive || sub.PlanKey != "pro" || sub.PaymentToken != "CARD:3891" {
		t.Fatalf("subscription after the charge = %+v", sub)
	}
	// A change of plan declined: the payment is DECLINED and the plan stays.
	res, err = e.svc.Checkout(ctx, e.owner, e.biz, application.CheckoutInput{Plan: "premium", Period: "MONTHLY"})
	if err != nil || res.Payment.Status != domain.PaymentDeclined || res.CheckoutURL != "" {
		t.Fatalf("declined = %+v %v", res, err)
	}
	if sub, _ := e.st.Get(e.biz); sub.Status != domain.StatusActive || sub.PlanKey != "pro" || sub.RenewalFailures != 0 {
		t.Errorf("a declined checkout must not change the subscription: %+v", sub)
	}
	// The gateway fails: ErrGateway and an ERROR payment.
	res, err = e.svc.Checkout(ctx, e.owner, e.biz, application.CheckoutInput{Plan: "premium", Period: "MONTHLY"})
	if !errors.Is(err, application.ErrGateway) || res.Payment.Status != domain.PaymentError {
		t.Errorf("failure = %+v %v", res.Payment, err)
	}
}

// The renewal charge carries the e-mail of the business's first owner (the gateway's receipt).
func TestRenewalChargeCarriesOwnerEmail(t *testing.T) {
	ctx := context.Background()
	e := newPayEnv(t, false)
	e.svc.SetEmails(emails{})
	var charged []application.ChargeRequest
	e.svc.SetPayments(testGateway{Charged: &charged}, "https://app.test/pagos/resultado")
	res, err := e.svc.Checkout(ctx, e.owner, e.biz, application.CheckoutInput{Plan: "solo", Period: "MONTHLY"})
	if err != nil {
		t.Fatal(err)
	}
	if err := e.event(t, "evt-1", res.Payment, domain.PaymentApproved, nil); err != nil {
		t.Fatal(err)
	}
	e.clk.Advance(32 * 24 * time.Hour)
	if err := e.svc.RunBilling(ctx); err != nil {
		t.Fatal(err)
	}
	if len(charged) != 1 || charged[0].CustomerEmail != "primero@example.test" {
		t.Errorf("renewal charges = %+v", charged)
	}
}
