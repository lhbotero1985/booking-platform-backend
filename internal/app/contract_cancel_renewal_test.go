package app

import (
	"net/http"
	"regexp"
	"strings"
	"testing"

	"github.com/lhbotero1985/booking-platform-backend/internal/modules/geography/application/geotest"
)

// TestContractCancelRenewal (P-15, ADR-0026): the OWNER cancels the automatic renewal (the plan
// stays until the end of the period), resumes it, removes the card (which cancels it); without a
// renewal 409; nobody else can.
func TestContractCancelRenewal(t *testing.T) {
	c := loadContract(t)
	e := newGeoServer(t)
	ownerTok := e.signIn(t, "dueno@example.com")
	otherTok := e.signIn(t, "otro@example.com")
	field := func(body, name string) string {
		m := regexp.MustCompile(`"` + name + `":"([^"]+)"`).FindStringSubmatch(body)
		if m == nil {
			t.Fatalf("no %s in %s", name, body)
		}
		return m[1]
	}
	cali := geotest.CaliID.String()
	biz := field(c.callAuth(t, e.srv, http.MethodPost, "/api/v1/businesses", `{"types":["barberia"],"name":"Barbería Cancela","contactPhone":"3001234567","cityId":"`+cali+`","addressLine":"Calle 1"}`, ownerTok, http.StatusCreated), "id")
	base := "/api/v1/business/" + biz + "/subscription/"
	managed := func() string {
		return c.callAuth(t, e.srv, http.MethodGet, "/api/v1/business/"+biz, "", ownerTok, http.StatusOK)
	}
	wantIn := func(body string, want ...string) {
		t.Helper()
		for _, w := range want {
			if !strings.Contains(body, w) {
				t.Errorf("lacks %s: %s", w, body)
			}
		}
	}

	// The demo does not renew: nothing to cancel or resume, no card to remove.
	if b := c.callAuth(t, e.srv, http.MethodPost, base+"cancel", "", ownerTok, http.StatusConflict); !strings.Contains(b, `"NOT_RENEWING"`) {
		t.Errorf("cancel a demo: %s", b)
	}
	if b := c.callAuth(t, e.srv, http.MethodPost, base+"resume", "", ownerTok, http.StatusConflict); !strings.Contains(b, `"NOT_RESUMABLE"`) {
		t.Errorf("resume a demo: %s", b)
	}
	c.callAuth(t, e.srv, http.MethodDelete, base+"payment-method", "", ownerTok, http.StatusNoContent)

	// Pay a plan: it renews with the card.
	url := field(c.callAuth(t, e.srv, http.MethodPost, base+"checkout", `{"plan":"solo","period":"MONTHLY"}`, ownerTok, http.StatusCreated), "checkoutUrl")
	ref := url[strings.LastIndex(url, "/")+1:]
	c.callAuth(t, e.srv, http.MethodPost, "/api/v1/payments/fake-checkout/"+ref, `{"outcome":"APPROVED"}`, "", http.StatusOK)
	wantIn(managed(), `"status":"ACTIVE"`, `"cancelAtPeriodEnd":false`, `"paymentMethod":"VISA •••• 4242"`)

	// Only its OWNER.
	c.callAuth(t, e.srv, http.MethodPost, base+"cancel", "", otherTok, http.StatusNotFound)
	c.callAuth(t, e.srv, http.MethodDelete, base+"payment-method", "", otherTok, http.StatusNotFound)
	c.callAuth(t, e.srv, http.MethodPost, base+"cancel", "", "", http.StatusUnauthorized)

	// Cancel (twice: no change), resume.
	c.callAuth(t, e.srv, http.MethodPost, base+"cancel", "", ownerTok, http.StatusNoContent)
	c.callAuth(t, e.srv, http.MethodPost, base+"cancel", "", ownerTok, http.StatusNoContent)
	wantIn(managed(), `"status":"ACTIVE"`, `"entitled":true`, `"cancelAtPeriodEnd":true`)
	c.callAuth(t, e.srv, http.MethodPost, base+"resume", "", ownerTok, http.StatusNoContent)
	wantIn(managed(), `"cancelAtPeriodEnd":false`)

	// Removing the card cancels the renewal; resuming then needs a card.
	c.callAuth(t, e.srv, http.MethodDelete, base+"payment-method", "", ownerTok, http.StatusNoContent)
	wantIn(managed(), `"paymentMethod":null`, `"cancelAtPeriodEnd":true`, `"status":"ACTIVE"`)
	if b := c.callAuth(t, e.srv, http.MethodPost, base+"resume", "", ownerTok, http.StatusConflict); !strings.Contains(b, `"PAYMENT_METHOD_REQUIRED"`) {
		t.Errorf("resume without a card: %s", b)
	}

	// Paying a plan with a card again goes on: the cancellation is cleared.
	url = field(c.callAuth(t, e.srv, http.MethodPost, base+"checkout", `{"plan":"pro","period":"MONTHLY"}`, ownerTok, http.StatusCreated), "checkoutUrl")
	ref = url[strings.LastIndex(url, "/")+1:]
	c.callAuth(t, e.srv, http.MethodPost, "/api/v1/payments/fake-checkout/"+ref, `{"outcome":"APPROVED"}`, "", http.StatusOK)
	wantIn(managed(), `"plan":{"key":"pro","name":"Booka Pro"}`, `"cancelAtPeriodEnd":false`, `"paymentMethod":"VISA •••• 4242"`)
}
