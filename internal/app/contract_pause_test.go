package app

import (
	"net/http"
	"regexp"
	"strings"
	"testing"

	"github.com/lhbotero1985/booking-platform-backend/internal/modules/geography/application/geotest"
)

// TestContractBusinessPause (ADR-0029, T1): the OWNER pauses its business with its password, its
// future appointments are canceled, it disappears for customers and its staff cannot book; it
// comes back while entitled. Against api/openapi.yaml.
func TestContractBusinessPause(t *testing.T) {
	c := loadContract(t)
	e := newGeoServer(t)
	owner := e.signIn(t, "dueno@example.com")
	barber := e.signIn(t, "juan@example.com")
	ana := e.signIn(t, "ana@example.com")
	idOf := func(s string) string { return regexp.MustCompile(`"id":"([^"]+)"`).FindStringSubmatch(s)[1] }
	created := c.callAuth(t, e.srv, http.MethodPost, "/api/v1/businesses", `{"types":["barberia"],"name":"Barbería Pausa","contactPhone":"3001234567","cityId":"`+geotest.CaliID.String()+`","addressLine":"Calle 1"}`, owner, http.StatusCreated)
	biz, slug := idOf(created), regexp.MustCompile(`"slug":"([^"]+)"`).FindStringSubmatch(created)[1]
	base := "/api/v1/business/" + biz
	c.callAuth(t, e.srv, http.MethodPost, base+"/members", `{"email":"juan@example.com","role":"PROFESSIONAL"}`, owner, http.StatusCreated)
	juan := idOf(c.callAuth(t, e.srv, http.MethodPost, base+"/professionals", `{"email":"juan@example.com","displayName":"Juan"}`, owner, http.StatusCreated))
	svc := idOf(c.callAuth(t, e.srv, http.MethodPost, base+"/services", `{"name":"Corte","durationMinutes":30,"priceMinor":2500000}`, owner, http.StatusCreated))
	c.callAuth(t, e.srv, http.MethodPut, base+"/professionals/"+juan+"/schedule", `{"days":[{"weekday":"TUESDAY","workingHours":[{"start":"09:00","end":"12:00"}]}]}`, owner, http.StatusOK)
	c.callAuth(t, e.srv, http.MethodPut, base+"/professionals/"+juan+"/services", `{"serviceIds":["`+svc+`"]}`, owner, http.StatusOK)
	key := func(k string) map[string]string { return map[string]string{"Idempotency-Key": k} }
	appt := idOf(c.callWith(t, e.srv, http.MethodPost, "/api/v1/appointments", `{"businessId":"`+biz+`","serviceId":"`+svc+`","professionalId":"`+juan+`","startAt":"2026-11-24T14:00:00Z"}`, ana, key("ana-pausa-00001"), http.StatusCreated))

	// Who and which password.
	c.callAuth(t, e.srv, http.MethodPost, base+"/inactivate", `{"password":"una clave suficientemente larga"}`, barber, http.StatusForbidden)
	c.callAuth(t, e.srv, http.MethodPost, base+"/inactivate", `{"password":"una clave suficientemente larga"}`, ana, http.StatusNotFound)
	c.callAuth(t, e.srv, http.MethodPost, base+"/inactivate", `{"password":"una clave suficientemente larga"}`, "", http.StatusUnauthorized)
	if got := c.callAuth(t, e.srv, http.MethodPost, base+"/inactivate", `{"password":"no es la clave"}`, owner, http.StatusBadRequest); !strings.Contains(got, `"INVALID_PASSWORD"`) {
		t.Errorf("wrong password: %s", got)
	}
	if got := c.callAuth(t, e.srv, http.MethodPost, base+"/inactivate", `{"password":""}`, owner, http.StatusBadRequest); !strings.Contains(got, `"REQUIRED"`) {
		t.Errorf("no password: %s", got)
	}

	// Paused: one appointment canceled, hidden for customers, the staff cannot book.
	got := c.callAuth(t, e.srv, http.MethodPost, base+"/inactivate", `{"password":"una clave suficientemente larga"}`, owner, http.StatusOK)
	if !strings.Contains(got, `"status":"INACTIVE"`) || !strings.Contains(got, `"canceledAppointments":1`) {
		t.Fatalf("inactivate: %s", got)
	}
	if mine := c.callAuth(t, e.srv, http.MethodGet, "/api/v1/me/appointments/"+appt, "", ana, http.StatusOK); !strings.Contains(mine, `"status":"CANCELLED"`) { //nolint:misspell // stored value
		t.Errorf("the customer's appointment: %s", mine)
	}
	c.callAuth(t, e.srv, http.MethodGet, "/api/v1/businesses/"+slug, "", "", http.StatusNotFound)
	if list := c.callAuth(t, e.srv, http.MethodGet, "/api/v1/businesses?cityId="+geotest.CaliID.String(), "", "", http.StatusOK); strings.Contains(list, biz) {
		t.Errorf("listed while paused: %s", list)
	}
	if got := c.callWith(t, e.srv, http.MethodPost, base+"/appointments", `{"professionalId":"`+juan+`","serviceId":"`+svc+`","startAt":"2026-11-24T15:00:00Z","customer":{"fullName":"Laura","phone":"3115550303"}}`, owner, key("owner-pausa-0001"), http.StatusConflict); !strings.Contains(got, `"BUSINESS_INACTIVE"`) {
		t.Errorf("staff booking: %s", got)
	}
	if got := c.callAuth(t, e.srv, http.MethodGet, base, "", owner, http.StatusOK); !strings.Contains(got, `"status":"INACTIVE"`) {
		t.Errorf("the owner still sees it: %s", got)
	}
	// Repeating it cancels what is left (nothing).
	if got := c.callAuth(t, e.srv, http.MethodPost, base+"/inactivate", `{"password":"una clave suficientemente larga"}`, owner, http.StatusOK); !strings.Contains(got, `"canceledAppointments":0`) {
		t.Errorf("repeat: %s", got)
	}

	// Back while the demo lasts.
	c.callAuth(t, e.srv, http.MethodPost, base+"/reactivate", `{"password":"no es la clave"}`, owner, http.StatusBadRequest)
	if got := c.callAuth(t, e.srv, http.MethodPost, base+"/reactivate", `{"password":"una clave suficientemente larga"}`, owner, http.StatusOK); !strings.Contains(got, `"status":"ACTIVE"`) {
		t.Errorf("reactivate: %s", got)
	}
	c.callAuth(t, e.srv, http.MethodGet, "/api/v1/businesses/"+slug, "", "", http.StatusOK)
	if got := c.callAuth(t, e.srv, http.MethodPost, base+"/reactivate", `{"password":"una clave suficientemente larga"}`, owner, http.StatusOK); !strings.Contains(got, `"status":"ACTIVE"`) {
		t.Errorf("reactivate an active business: %s", got)
	}
}
