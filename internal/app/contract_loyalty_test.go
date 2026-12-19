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
