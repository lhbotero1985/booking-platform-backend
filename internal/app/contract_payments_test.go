package app

import (
	"context"
	"net/http"
	"regexp"
	"strings"
	"testing"

	"github.com/lhbotero1985/booking-platform-backend/internal/modules/geography/application/geotest"
)

// Payments with the simulated gateway (ADR-0024): checkout, the simulator page, the signed event
// through the webhook path, the plan active; forged events; a decided payment; the owner only.
func TestContractPayments(t *testing.T) {
	c := loadContract(t)
	e := newGeoServer(t)
	ownerTok := e.signIn(t, "dueno@example.com")
	otherTok := e.signIn(t, "otro@example.com")
	e.signIn(t, "admin@example.com")
	if err := e.identity.SetPlatformAdmin(context.Background(), "admin@example.com", true); err != nil {
		t.Fatal(err)
	}
	field := func(body, name string) string {
		m := regexp.MustCompile(`"` + name + `":"([^"]+)"`).FindStringSubmatch(body)
		if m == nil {
			t.Fatalf("no %s in %s", name, body)
		}
		return m[1]
	}
	cali := geotest.CaliID.String()
	biz := field(c.callAuth(t, e.srv, http.MethodPost, "/api/v1/businesses", `{"types":["barberia"],"name":"Barbería Paga","contactPhone":"3001234567","cityId":"`+cali+`","addressLine":"Calle 1"}`, ownerTok, http.StatusCreated), "id")
	checkout := "/api/v1/business/" + biz + "/subscription/checkout"

	// Validation, authorization.
	c.callAuth(t, e.srv, http.MethodPost, checkout, `{"plan":"pro","period":"WEEKLY"}`, ownerTok, http.StatusBadRequest)
	c.callAuth(t, e.srv, http.MethodPost, checkout, `{"plan":"gold","period":"MONTHLY"}`, ownerTok, http.StatusNotFound)
	c.callAuth(t, e.srv, http.MethodPost, checkout, `{"plan":"pro","period":"MONTHLY"}`, otherTok, http.StatusNotFound)
	c.callAuth(t, e.srv, http.MethodPost, checkout, `{"plan":"pro","period":"MONTHLY"}`, "", http.StatusUnauthorized)

	// Checkout during the demo: a pending payment and the simulator's page.
	body := c.callAuth(t, e.srv, http.MethodPost, checkout, `{"plan":"pro","period":"ANNUAL"}`, ownerTok, http.StatusCreated)
	for _, want := range []string{`"status":"PENDING"`, `"amount":57504000`, `"kind":"SUBSCRIBE"`, `"creditApplied":0`, "/api/v1/payments/fake-checkout/bk_"} {
		if !strings.Contains(body, want) {
			t.Errorf("checkout lacks %s: %s", want, body)
		}
	}
	payID := field(body, "id")
	pageURL := field(body, "checkoutUrl")
	ref := pageURL[strings.LastIndex(pageURL, "/")+1:]
	page := c.callAuth(t, e.srv, http.MethodGet, "/api/v1/payments/fake-checkout/"+ref, "", "", http.StatusOK)
	if !strings.Contains(page, "$ 575.040 COP") || !strings.Contains(page, `value="APPROVED"`) {
		t.Errorf("simulator page: %s", page)
	}
	c.callAuth(t, e.srv, http.MethodGet, "/api/v1/payments/fake-checkout/bk_desconocida", "", "", http.StatusNotFound)

	// Forged events and an unknown gateway are refused.
	c.callAuth(t, e.srv, http.MethodPost, "/api/v1/payments/webhooks/fake", `{"id":"evt","reference":"`+ref+`","status":"APPROVED","amount":57504000,"currency":"COP"}`, "", http.StatusUnauthorized)
	c.callAuth(t, e.srv, http.MethodPost, "/api/v1/payments/webhooks/wompi", `{}`, "", http.StatusNotFound)
	c.callAuth(t, e.srv, http.MethodPost, "/api/v1/payments/fake-checkout/"+ref, `{"outcome":"MAYBE"}`, "", http.StatusBadRequest)

	// The payer approves: the plan is active, the card kept; the payment cannot be decided again.
	res := c.callAuth(t, e.srv, http.MethodPost, "/api/v1/payments/fake-checkout/"+ref, `{"outcome":"APPROVED"}`, "", http.StatusOK)
	if !strings.Contains(res, `"status":"APPROVED"`) || !strings.Contains(res, "paymentId="+payID) {
		t.Errorf("simulated approval: %s", res)
	}
	if b := c.callAuth(t, e.srv, http.MethodPost, "/api/v1/payments/fake-checkout/"+ref, `{"outcome":"DECLINED"}`, "", http.StatusConflict); !strings.Contains(b, `"PAYMENT_NOT_PENDING"`) {
		t.Errorf("second decision: %s", b)
	}
	managed := c.callAuth(t, e.srv, http.MethodGet, "/api/v1/business/"+biz, "", ownerTok, http.StatusOK)
	for _, want := range []string{`"status":"ACTIVE"`, `"plan":{"key":"pro","name":"Booka Pro"}`, `"billingPeriod":"ANNUAL"`, `"paymentMethod":"VISA •••• 4242"`, `"credit":0`, `"currency":"COP"`} {
		if !strings.Contains(managed, want) {
			t.Errorf("owner's view lacks %s: %s", want, managed)
		}
	}
	got := c.callAuth(t, e.srv, http.MethodGet, "/api/v1/business/"+biz+"/payments/"+payID, "", ownerTok, http.StatusOK)
	if !strings.Contains(got, `"status":"APPROVED"`) || !strings.Contains(got, `"checkoutUrl":null`) {
		t.Errorf("payment: %s", got)
	}
	c.callAuth(t, e.srv, http.MethodGet, "/api/v1/business/"+biz+"/payments/01a20aae-0000-7000-8000-000000000000", "", ownerTok, http.StatusNotFound)
	c.callAuth(t, e.srv, http.MethodGet, "/api/v1/business/"+biz+"/payments", "", otherTok, http.StatusNotFound)
	if b := c.callAuth(t, e.srv, http.MethodPost, checkout, `{"plan":"pro","period":"ANNUAL"}`, ownerTok, http.StatusConflict); !strings.Contains(b, `"ALREADY_SUBSCRIBED"`) {
		t.Errorf("same plan again: %s", b)
	}

	// A change to monthly Solo: the unused annual Pro pays it, nothing is charged.
	down := c.callAuth(t, e.srv, http.MethodPost, checkout, `{"plan":"solo","period":"MONTHLY"}`, ownerTok, http.StatusCreated)
	if !strings.Contains(down, `"checkoutUrl":null`) || !strings.Contains(down, `"status":"APPROVED"`) || !strings.Contains(down, `"amount":0`) || !strings.Contains(down, `"kind":"CHANGE"`) {
		t.Errorf("change paid by the credit: %s", down)
	}
	if b := c.callAuth(t, e.srv, http.MethodGet, "/api/v1/business/"+biz+"/payments", "", ownerTok, http.StatusOK); strings.Count(b, `"id":`) != 2 {
		t.Errorf("payments: %s", b)
	}

	// A second business (on Booka Gratis): the payer declines with the form; it stays on Gratis.
	biz2 := field(c.callAuth(t, e.srv, http.MethodPost, "/api/v1/businesses", `{"types":["spa"],"name":"Spa Pago","contactPhone":"3001234567","cityId":"`+cali+`","addressLine":"Calle 2"}`, ownerTok, http.StatusCreated), "id")
	url2 := field(c.callAuth(t, e.srv, http.MethodPost, "/api/v1/business/"+biz2+"/subscription/checkout", `{"plan":"solo","period":"MONTHLY"}`, ownerTok, http.StatusCreated), "checkoutUrl")
	ref2 := url2[strings.LastIndex(url2, "/")+1:]
	form := c.callWith(t, e.srv, http.MethodPost, "/api/v1/payments/fake-checkout/"+ref2, "outcome=DECLINED", "",
		map[string]string{"Content-Type": "application/x-www-form-urlencoded"}, http.StatusOK)
	if !strings.Contains(form, "DECLINED") || !strings.Contains(form, "Volver a Booka") {
		t.Errorf("form result page: %s", form)
	}
	if b := c.callAuth(t, e.srv, http.MethodGet, "/api/v1/business/"+biz2, "", ownerTok, http.StatusOK); !strings.Contains(b, `"status":"ACTIVE"`) || !strings.Contains(b, `"plan":{"key":"gratis","name":"Booka Gratis"}`) {
		t.Errorf("declined business: %s", b)
	}
}
