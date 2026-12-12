package fake

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/lhbotero1985/booking-platform-backend/internal/modules/subscriptions/application"
	"github.com/lhbotero1985/booking-platform-backend/internal/modules/subscriptions/domain"
)

func TestSignedEventsRoundTrip(t *testing.T) {
	g := New("secreto", "https://api.test/")
	if url, _ := g.CreateCheckout(context.Background(), application.CheckoutRequest{Reference: "bk_1"}); url != "https://api.test/api/v1/payments/fake-checkout/bk_1" {
		t.Errorf("checkout URL = %q", url)
	}
	body, sig, err := g.SignedEvent("bk_1", OutcomeApproved, 2990000, "COP")
	if err != nil {
		t.Fatal(err)
	}
	header := func(v string) func(string) string {
		return func(k string) string {
			if k == SignatureHeader {
				return v
			}
			return ""
		}
	}
	ev, err := g.ParseEvent(body, header(sig))
	if err != nil || ev.Reference != "bk_1" || ev.Status != domain.PaymentApproved || ev.Amount != 2990000 || ev.Currency != "COP" ||
		!strings.HasPrefix(ev.Token, "fake_tok_") || ev.MethodLabel == "" || ev.ID == "" || ev.Transaction == "" {
		t.Fatalf("parsed = %+v %v", ev, err)
	}
	// A tampered body, another secret, no signature: refused.
	tampered := []byte(strings.Replace(string(body), "2990000", "100", 1))
	for name, tc := range map[string]struct {
		body []byte
		sig  string
		gw   *Gateway
	}{
		"tampered":      {tampered, sig, g},
		"other secret":  {body, sig, New("otro", "")},
		"no signature":  {body, "", g},
		"bad hex":       {body, "sha256=zz", g},
		"no prefix":     {body, strings.TrimPrefix(sig, "sha256="), g},
		"not an event":  {[]byte(`{"x":1}`), g.Sign([]byte(`{"x":1}`)), g},
		"unknown state": {[]byte(`{"id":"e","reference":"r","status":"VOIDED"}`), g.Sign([]byte(`{"id":"e","reference":"r","status":"VOIDED"}`)), g},
	} {
		if _, err := tc.gw.ParseEvent(tc.body, header(tc.sig)); !errors.Is(err, application.ErrInvalidSignature) {
			t.Errorf("%s: %v", name, err)
		}
	}
	// A declined event carries no card; an unknown outcome is refused.
	body, sig, _ = g.SignedEvent("bk_1", OutcomeDeclined, 1, "COP")
	if ev, _ := g.ParseEvent(body, header(sig)); ev.Status != domain.PaymentDeclined || ev.Token != "" {
		t.Errorf("declined = %+v", ev)
	}
	if _, _, err := g.SignedEvent("bk_1", "MAYBE", 1, "COP"); err == nil {
		t.Error("unknown outcome accepted")
	}
	// Without a secret, each gateway signs with its own random key.
	if a, b := New("", ""), New("", ""); a.Sign(body) == b.Sign(body) {
		t.Error("random secrets must differ")
	}
}

// ADR-0036: the simulator stores the methods of TokenOK (approved charges) and TokenFails
// (declined charges) and declines any other token.
func TestFakeSaveMethod(t *testing.T) {
	ctx := context.Background()
	g := New("s", "https://api.test")
	if s, err := g.MethodSetup(ctx); err != nil || s.Gateway != Name || s.PublicKey != "" {
		t.Errorf("setup = %+v %v", s, err)
	}
	ok, err := g.SaveMethod(ctx, application.SaveMethodRequest{Type: application.MethodCard, Token: TokenOK})
	if err != nil || ok.Label != "VISA •••• 4242" {
		t.Fatalf("ok = %+v %v", ok, err)
	}
	if res, _ := g.Charge(ctx, application.ChargeRequest{Token: ok.Token}); res.Status != domain.PaymentApproved {
		t.Errorf("charge of the ok method = %s", res.Status)
	}
	fails, err := g.SaveMethod(ctx, application.SaveMethodRequest{Type: application.MethodCard, Token: TokenFails})
	if err != nil || fails.Label != "VISA •••• 0002" {
		t.Fatalf("fails = %+v %v", fails, err)
	}
	if res, _ := g.Charge(ctx, application.ChargeRequest{Token: fails.Token}); res.Status != domain.PaymentDeclined {
		t.Errorf("charge of the failing method = %s", res.Status)
	}
	if n, _ := g.SaveMethod(ctx, application.SaveMethodRequest{Type: application.MethodNequi, Token: TokenOK}); n.Label != "Nequi •••• 1111" {
		t.Errorf("nequi = %+v", n)
	}
	if _, err := g.SaveMethod(ctx, application.SaveMethodRequest{Type: application.MethodCard, Token: "tok_test_x"}); !errors.Is(err, application.ErrMethodDeclined) {
		t.Errorf("unknown token = %v", err)
	}
}
