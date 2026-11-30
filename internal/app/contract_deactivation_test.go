package app

import (
	"net/http"
	"regexp"
	"strings"
	"testing"

	"github.com/lhbotero1985/booking-platform-backend/internal/modules/geography/application/geotest"
)

// TestContractAccountDeactivation (ADR-0029, T2): a customer, a professional and an owner
// deactivate their accounts; each module does its part; signing in says ACCOUNT_DEACTIVATED and
// reactivating brings the account back (what it paused stays paused). Against api/openapi.yaml.
func TestContractAccountDeactivation(t *testing.T) {
	c := loadContract(t)
	e := newGeoServer(t)
	const pw = `{"password":"una clave suficientemente larga"}`
	login := func(email, path string, want int) string {
		return c.callAuth(t, e.srv, http.MethodPost, path, `{"email":"`+email+`","password":"una clave suficientemente larga","clientType":"MOBILE"}`, "", want)
	}
	owner := e.signIn(t, "dueno@example.com")
	barber := e.signIn(t, "juan@example.com")
	ana := e.signIn(t, "ana@example.com")
	bob := e.signIn(t, "bob@example.com")
	idOf := func(s string) string { return regexp.MustCompile(`"id":"([^"]+)"`).FindStringSubmatch(s)[1] }
	biz := idOf(c.callAuth(t, e.srv, http.MethodPost, "/api/v1/businesses", `{"types":["barberia"],"name":"Barbería Bajas","contactPhone":"3001234567","cityId":"`+geotest.CaliID.String()+`","addressLine":"Calle 1"}`, owner, http.StatusCreated))
	base := "/api/v1/business/" + biz
	c.callAuth(t, e.srv, http.MethodPost, base+"/members", `{"email":"juan@example.com","role":"PROFESSIONAL"}`, owner, http.StatusCreated)
	juan := idOf(c.callAuth(t, e.srv, http.MethodPost, base+"/professionals", `{"email":"juan@example.com","displayName":"Juan"}`, owner, http.StatusCreated))
	svc := idOf(c.callAuth(t, e.srv, http.MethodPost, base+"/services", `{"name":"Corte","durationMinutes":30,"priceMinor":2500000}`, owner, http.StatusCreated))
	c.callAuth(t, e.srv, http.MethodPut, base+"/professionals/"+juan+"/schedule", `{"days":[{"weekday":"TUESDAY","workingHours":[{"start":"09:00","end":"12:00"}]}]}`, owner, http.StatusOK)
	c.callAuth(t, e.srv, http.MethodPut, base+"/professionals/"+juan+"/services", `{"serviceIds":["`+svc+`"]}`, owner, http.StatusOK)
	book := func(tok, start, key string) string {
		return idOf(c.callWith(t, e.srv, http.MethodPost, "/api/v1/appointments", `{"businessId":"`+biz+`","serviceId":"`+svc+`","professionalId":"`+juan+`","startAt":"`+start+`"}`, tok, map[string]string{"Idempotency-Key": key}, http.StatusCreated))
	}
	anaAppt := book(ana, "2026-11-24T14:00:00Z", "ana-baja-000001")
	bobAppt := book(bob, "2026-11-24T15:00:00Z", "bob-baja-000001")

	// The customer: a wrong password changes nothing; then her appointment is canceled.
	if got := c.callAuth(t, e.srv, http.MethodPost, "/api/v1/me/deactivate", `{"password":"no es la clave"}`, ana, http.StatusBadRequest); !strings.Contains(got, `"INVALID_PASSWORD"`) {
		t.Errorf("wrong password: %s", got)
	}
	c.callAuth(t, e.srv, http.MethodPost, "/api/v1/me/deactivate", pw, ana, http.StatusNoContent)
	c.callAuth(t, e.srv, http.MethodGet, "/api/v1/me", "", ana, http.StatusUnauthorized)                                                                        // sessions revoked
	if got := c.callAuth(t, e.srv, http.MethodGet, base+"/appointments/"+anaAppt+"/history", "", owner, http.StatusOK); !strings.Contains(got, `"CANCELLED"`) { //nolint:misspell // stored value
		t.Errorf("ana's appointment: %s", got)
	}
	if got := login("ana@example.com", "/api/v1/auth/login", http.StatusForbidden); !strings.Contains(got, `"ACCOUNT_DEACTIVATED"`) {
		t.Errorf("login: %s", got)
	}
	login("ana@example.com", "/api/v1/auth/reactivate", http.StatusOK)
	login("ana@example.com", "/api/v1/auth/login", http.StatusOK)

	// The professional: his profile becomes inactive, Bob's appointment is to reassign.
	c.callAuth(t, e.srv, http.MethodPost, "/api/v1/me/deactivate", pw, barber, http.StatusNoContent)
	if got := c.callAuth(t, e.srv, http.MethodGet, base+"/professionals", "", owner, http.StatusOK); !strings.Contains(got, `"status":"INACTIVE"`) {
		t.Errorf("juan's profile: %s", got)
	}
	if got := c.callAuth(t, e.srv, http.MethodGet, base+"/appointments/to-reassign", "", owner, http.StatusOK); !strings.Contains(got, bobAppt) {
		t.Errorf("to reassign: %s", got)
	}
	login("juan@example.com", "/api/v1/auth/reactivate", http.StatusOK)
	if got := c.callAuth(t, e.srv, http.MethodGet, base+"/professionals", "", owner, http.StatusOK); !strings.Contains(got, `"status":"INACTIVE"`) {
		t.Errorf("juan's profile came back by itself: %s", got)
	}

	// The owner (the only one): his business is paused and stays paused when he comes back.
	c.callAuth(t, e.srv, http.MethodPost, "/api/v1/me/deactivate", pw, owner, http.StatusNoContent)
	tok := regexp.MustCompile(`"token":"([^"]+)"`).FindStringSubmatch(login("dueno@example.com", "/api/v1/auth/reactivate", http.StatusOK))[1]
	if got := c.callAuth(t, e.srv, http.MethodGet, base, "", tok, http.StatusOK); !strings.Contains(got, `"status":"INACTIVE"`) {
		t.Errorf("the owner's business: %s", got)
	}
	c.callAuth(t, e.srv, http.MethodPost, base+"/reactivate", pw, tok, http.StatusOK)
	c.callAuth(t, e.srv, http.MethodPost, "/api/v1/me/deactivate", pw, "", http.StatusUnauthorized)
}

// TestContractAccountDeletion (ADR-0029, T3): the deletion request closes the account like the
// pause; signing in says ACCOUNT_DELETION_PENDING and reactivating brings it back within 30 days.
func TestContractAccountDeletion(t *testing.T) {
	c := loadContract(t)
	e := newGeoServer(t)
	ana := e.signIn(t, "ana@example.com")
	login := func(path string, want int) string {
		return c.callAuth(t, e.srv, http.MethodPost, path, `{"email":"ana@example.com","password":"una clave suficientemente larga","clientType":"MOBILE"}`, "", want)
	}
	if got := c.callAuth(t, e.srv, http.MethodPost, "/api/v1/me/delete", `{"password":"no es la clave"}`, ana, http.StatusBadRequest); !strings.Contains(got, `"INVALID_PASSWORD"`) {
		t.Errorf("wrong password: %s", got)
	}
	c.callAuth(t, e.srv, http.MethodPost, "/api/v1/me/delete", `{"password":"una clave suficientemente larga"}`, ana, http.StatusNoContent)
	c.callAuth(t, e.srv, http.MethodGet, "/api/v1/me", "", ana, http.StatusUnauthorized)
	if got := login("/api/v1/auth/login", http.StatusForbidden); !strings.Contains(got, `"ACCOUNT_DELETION_PENDING"`) {
		t.Errorf("login: %s", got)
	}
	tok := regexp.MustCompile(`"token":"([^"]+)"`).FindStringSubmatch(login("/api/v1/auth/reactivate", http.StatusOK))[1]
	if got := c.callAuth(t, e.srv, http.MethodGet, "/api/v1/me", "", tok, http.StatusOK); !strings.Contains(got, `"status":"ACTIVE"`) {
		t.Errorf("back: %s", got)
	}
	c.callAuth(t, e.srv, http.MethodPost, "/api/v1/me/delete", `{"password":"una clave suficientemente larga"}`, "", http.StatusUnauthorized)
}
