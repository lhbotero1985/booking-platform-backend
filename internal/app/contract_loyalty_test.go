package app

import (
	"net/http"
	"regexp"
	"strings"
	"testing"

	"github.com/lhbotero1985/booking-platform-backend/internal/modules/geography/application/geotest"
)

// TestContractLoyaltyProgram (FID-1, ADR-0043): the OWNER configures the stamp card; the staff
// reads it; validation and another business's services, against api/openapi.yaml.
func TestContractLoyaltyProgram(t *testing.T) {
	c := loadContract(t)
	e := newGeoServer(t)
	owner := e.signIn(t, "dueno@example.com")
	barber := e.signIn(t, "juan@example.com")
	ana := e.signIn(t, "ana@example.com")
	idOf := func(s string) string { return regexp.MustCompile(`"id":"([^"]+)"`).FindStringSubmatch(s)[1] }
	newBiz := func(name, token string) string {
		return idOf(c.callAuth(t, e.srv, http.MethodPost, "/api/v1/businesses", `{"types":["barberia"],"name":"`+name+`","contactPhone":"3001234567","cityId":"`+geotest.CaliID.String()+`","addressLine":"Calle 1"}`, token, http.StatusCreated))
	}
	biz := newBiz("Barbería Sellos", owner)
	base := "/api/v1/business/" + biz
	c.callAuth(t, e.srv, http.MethodPost, base+"/members", `{"email":"juan@example.com","role":"PROFESSIONAL"}`, owner, http.StatusCreated)
	corte := idOf(c.callAuth(t, e.srv, http.MethodPost, base+"/services", `{"name":"Corte","durationMinutes":30,"priceMinor":2500000}`, owner, http.StatusCreated))
	barba := idOf(c.callAuth(t, e.srv, http.MethodPost, base+"/services", `{"name":"Barba","durationMinutes":20,"priceMinor":1500000}`, owner, http.StatusCreated))
	ajeno := idOf(c.callAuth(t, e.srv, http.MethodPost, "/api/v1/business/"+newBiz("Otra Barbería", ana)+"/services", `{"name":"Corte","durationMinutes":30,"priceMinor":2000000}`, ana, http.StatusCreated))
	const path = "/loyalty-program"

	if got := c.callAuth(t, e.srv, http.MethodGet, base+path, "", barber, http.StatusOK); strings.TrimSpace(got) != `{"program":null}` {
		t.Errorf("before = %s", got)
	}
	body := `{"stampsRequired":5,"active":true,"earnServiceIds":null,"rewardServiceIds":["` + corte + `"]}`
	c.callAuth(t, e.srv, http.MethodPut, base+path, body, barber, http.StatusForbidden)
	c.callAuth(t, e.srv, http.MethodPut, base+path, body, ana, http.StatusNotFound) // not a member
	p := c.callAuth(t, e.srv, http.MethodPut, base+path, body, owner, http.StatusOK)
	if !strings.Contains(p, `"stampsRequired":5,"active":true,"earnServiceIds":null,"rewardServiceIds":["`+corte+`"],"activatedAt":"2026-11-23T12:00:00Z"`) {
		t.Errorf("created = %s", p)
	}
	if got := c.callAuth(t, e.srv, http.MethodGet, base+path, "", barber, http.StatusOK); !strings.Contains(got, `"program":{"stampsRequired":5`) {
		t.Errorf("staff reads it = %s", got)
	}

	// Paused with both lists: activatedAt null.
	p = c.callAuth(t, e.srv, http.MethodPut, base+path, `{"stampsRequired":10,"active":false,"earnServiceIds":["`+corte+`","`+barba+`"],"rewardServiceIds":null}`, owner, http.StatusOK)
	if !strings.Contains(p, `"active":false`) || !strings.Contains(p, `"activatedAt":null`) || !strings.Contains(p, `"rewardServiceIds":null`) || strings.Count(p, `"`+barba+`"`) != 1 {
		t.Errorf("paused = %s", p)
	}

	// Validation: every field required, the codes of each field, another business's service.
	if got := c.callAuth(t, e.srv, http.MethodPut, base+path, `{}`, owner, http.StatusBadRequest); strings.Count(got, `"message":"REQUIRED"`) != 4 {
		t.Errorf("empty = %s", got)
	}
	got := c.callAuth(t, e.srv, http.MethodPut, base+path, `{"stampsRequired":1,"active":true,"earnServiceIds":[],"rewardServiceIds":"todo"}`, owner, http.StatusBadRequest)
	for _, want := range []string{`{"field":"stampsRequired","message":"INVALID_STAMPS_REQUIRED"}`, `{"field":"earnServiceIds","message":"INVALID_SERVICES"}`, `{"field":"rewardServiceIds","message":"INVALID_SERVICES"}`} {
		if !strings.Contains(got, want) {
			t.Errorf("invalid: missing %s in %s", want, got)
		}
	}
	if got := c.callAuth(t, e.srv, http.MethodPut, base+path, `{"stampsRequired":5,"active":true,"earnServiceIds":["`+ajeno+`"],"rewardServiceIds":null}`, owner, http.StatusBadRequest); !strings.Contains(got, `{"field":"earnServiceIds","message":"SERVICE_NOT_FOUND"}`) {
		t.Errorf("foreign service = %s", got)
	}
	c.callAuth(t, e.srv, http.MethodPut, base+path, `{"stampsRequired":5,"active":true,"earnServiceIds":null,"rewardServiceIds":null,"extra":1}`, owner, http.StatusBadRequest)
}

// TestContractLoyaltyCards (FID-4, ADR-0043): the card in the customer's file and its manual
// adjustments, the customer's cards and the public program, against api/openapi.yaml.
func TestContractLoyaltyCards(t *testing.T) {
	c := loadContract(t)
	e := newGeoServer(t)
	owner := e.signIn(t, "dueno@example.com")
	barber := e.signIn(t, "juan@example.com")
	ana := e.signIn(t, "ana@example.com")
	idOf := func(s string) string { return regexp.MustCompile(`"id":"([^"]+)"`).FindStringSubmatch(s)[1] }
	created := c.callAuth(t, e.srv, http.MethodPost, "/api/v1/businesses", `{"types":["barberia"],"name":"Barbería Tarjetas","contactPhone":"3001234567","cityId":"`+geotest.CaliID.String()+`","addressLine":"Calle 1"}`, owner, http.StatusCreated)
	biz, slug := idOf(created), regexp.MustCompile(`"slug":"([^"]+)"`).FindStringSubmatch(created)[1]
	base := "/api/v1/business/" + biz
	c.callAuth(t, e.srv, http.MethodPost, base+"/members", `{"email":"juan@example.com","role":"PROFESSIONAL"}`, owner, http.StatusCreated)
	carlos := idOf(c.callAuth(t, e.srv, http.MethodPost, base+"/customers", `{"fullName":"Carlos Pérez","phone":"300 555 0101"}`, owner, http.StatusCreated))
	card := base + "/customers/" + carlos + "/loyalty"

	if got := c.callAuth(t, e.srv, http.MethodGet, card, "", barber, http.StatusOK); !strings.Contains(got, `"program":null,"stamps":0`) || !strings.Contains(got, `"history":[]`) {
		t.Errorf("empty card = %s", got)
	}
	c.callAuth(t, e.srv, http.MethodGet, card, "", ana, http.StatusNotFound)
	c.callAuth(t, e.srv, http.MethodGet, base+"/customers/01a20aae-0000-7000-8000-000000000000/loyalty", "", owner, http.StatusNotFound)
	c.callAuth(t, e.srv, http.MethodGet, base+"/customers/x/loyalty", "", owner, http.StatusNotFound)
	if got := c.callAuth(t, e.srv, http.MethodPost, card+"/adjustments", `{"delta":1,"reason":"Se olvidó el sello"}`, owner, http.StatusConflict); !strings.Contains(got, "LOYALTY_PROGRAM_NOT_FOUND") {
		t.Errorf("no program = %s", got)
	}
	c.callAuth(t, e.srv, http.MethodPut, base+"/loyalty-program", `{"stampsRequired":2,"active":true,"earnServiceIds":null,"rewardServiceIds":null}`, owner, http.StatusOK)
	c.callAuth(t, e.srv, http.MethodPost, card+"/adjustments", `{"delta":1,"reason":"Se olvidó el sello"}`, barber, http.StatusForbidden)
	if got := c.callAuth(t, e.srv, http.MethodPost, card+"/adjustments", `{"delta":3,"reason":"x"}`, owner, http.StatusBadRequest); !strings.Contains(got, "INVALID_DELTA") || !strings.Contains(got, "INVALID_REASON") {
		t.Errorf("invalid = %s", got)
	}
	if got := c.callAuth(t, e.srv, http.MethodPost, card+"/adjustments", `{"delta":-1,"reason":"Sello de más"}`, owner, http.StatusConflict); !strings.Contains(got, "LOYALTY_NO_STAMPS") {
		t.Errorf("nothing to remove = %s", got)
	}
	c.callAuth(t, e.srv, http.MethodPost, card+"/adjustments", `{"delta":1,"reason":"Se olvidó el sello"}`, owner, http.StatusOK)
	got := c.callAuth(t, e.srv, http.MethodPost, card+"/adjustments", `{"delta":1,"reason":"Cita sin cerrar"}`, owner, http.StatusOK)
	if !strings.Contains(got, `"stamps":0,"totalStamps":2,"availableRewards":1`) || strings.Count(got, `"delta":1`) != 2 {
		t.Errorf("two stamps make a reward = %s", got)
	}

	// The owner's figures (FID-7): manual stamps count for the customer, not as appointment stamps.
	c.callAuth(t, e.srv, http.MethodGet, base+"/loyalty/metrics", "", barber, http.StatusForbidden)
	c.callAuth(t, e.srv, http.MethodGet, base+"/loyalty/metrics", "", ana, http.StatusNotFound)
	if got := c.callAuth(t, e.srv, http.MethodGet, base+"/loyalty/metrics", "", owner, http.StatusOK); !strings.Contains(got,
		`{"rewardsEarned":1,"rewardsAvailable":1,"rewardsReserved":0,"rewardsRedeemed":0,"appointmentStamps":0,"customersWithStamps":1,"returningCustomers":0}`) {
		t.Errorf("metrics = %s", got)
	}

	// The customer's cards (Ana is no customer here) and the public program.
	if got := c.callAuth(t, e.srv, http.MethodGet, "/api/v1/me/loyalty", "", ana, http.StatusOK); strings.TrimSpace(got) != `{"cards":[]}` {
		t.Errorf("my cards = %s", got)
	}
	c.callAuth(t, e.srv, http.MethodGet, "/api/v1/me/loyalty", "", "", http.StatusUnauthorized)
	c.callAuth(t, e.srv, http.MethodGet, "/api/v1/businesses/no-existe/loyalty-program", "", "", http.StatusNotFound)
	if got := c.callAuth(t, e.srv, http.MethodGet, "/api/v1/businesses/"+slug+"/loyalty-program", "", "", http.StatusOK); !strings.Contains(got, `"program":{"stampsRequired":2,"earnServices":[],"rewardServices":[]}`) {
		t.Errorf("public program = %s", got)
	}
}
