package app

import (
	"net/http"
	"regexp"
	"strings"
	"testing"

	"github.com/lhbotero1985/booking-platform-backend/internal/modules/geography/application/geotest"
)

// TestContractPaymentMethod (ADR-0036): the OWNER reads the setup and stores a payment method
// tokenized by the client (simulated gateway: fake_tok_ok / fake_tok_fails); invalid input is 400,
// a refused method 409; nobody else can.
func TestContractPaymentMethod(t *testing.T) {
	c := loadContract(t)
	e := newGeoServer(t)
	ownerTok := e.signIn(t, "dueno@example.com")
	otherTok := e.signIn(t, "otro@example.com")
	cali := geotest.CaliID.String()
	body := c.callAuth(t, e.srv, http.MethodPost, "/api/v1/businesses", `{"types":["barberia"],"name":"Barbería Tarjeta","contactPhone":"3001234567","cityId":"`+cali+`","addressLine":"Calle 1"}`, ownerTok, http.StatusCreated)
	m := regexp.MustCompile(`"id":"([^"]+)"`).FindStringSubmatch(body)
	if m == nil {
		t.Fatalf("no id in %s", body)
	}
	base := "/api/v1/business/" + m[1] + "/subscription/payment-method"

	if b := c.callAuth(t, e.srv, http.MethodGet, base+"/setup", "", ownerTok, http.StatusOK); !strings.Contains(b, `"gateway":"fake"`) {
		t.Errorf("setup: %s", b)
	}
	method := func(token string) string {
		return `{"type":"CARD","token":"` + token + `","termsAcceptanceToken":"t.a.b","personalDataAcceptanceToken":"d.a.b","brand":"VISA","lastFour":"4242"}`
	}
	if b := c.callAuth(t, e.srv, http.MethodPut, base, method("fake_tok_ok"), ownerTok, http.StatusOK); !strings.Contains(b, `"paymentMethod":"VISA •••• 4242"`) {
		t.Errorf("save: %s", b)
	}
	if b := c.callAuth(t, e.srv, http.MethodGet, "/api/v1/business/"+m[1], "", ownerTok, http.StatusOK); !strings.Contains(b, `"paymentMethod":"VISA •••• 4242"`) {
		t.Errorf("the business does not show the method: %s", b)
	}
	if b := c.callAuth(t, e.srv, http.MethodPut, base, method("tok_test_desconocido"), ownerTok, http.StatusConflict); !strings.Contains(b, `"PAYMENT_METHOD_DECLINED"`) {
		t.Errorf("refused method: %s", b)
	}
	b := c.callAuth(t, e.srv, http.MethodPut, base, `{"type":"PSE","token":"","termsAcceptanceToken":"t","personalDataAcceptanceToken":"d"}`, ownerTok, http.StatusBadRequest)
	for _, want := range []string{`"INVALID_METHOD_TYPE"`, `"field":"token"`} {
		if !strings.Contains(b, want) {
			t.Errorf("invalid input lacks %s: %s", want, b)
		}
	}
	// Only its OWNER.
	c.callAuth(t, e.srv, http.MethodGet, base+"/setup", "", otherTok, http.StatusNotFound)
	c.callAuth(t, e.srv, http.MethodPut, base, method("fake_tok_ok"), otherTok, http.StatusNotFound)
	c.callAuth(t, e.srv, http.MethodPut, base, method("fake_tok_ok"), "", http.StatusUnauthorized)
}
