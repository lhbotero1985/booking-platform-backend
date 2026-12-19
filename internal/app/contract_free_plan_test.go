package app

import (
	"net/http"
	"regexp"
	"strings"
	"testing"

	"github.com/google/uuid"

	"github.com/lhbotero1985/booking-platform-backend/internal/modules/geography/application/geotest"
	scheddomain "github.com/lhbotero1985/booking-platform-backend/internal/modules/scheduling/domain"
	"github.com/lhbotero1985/booking-platform-backend/internal/modules/subscriptions/domain"
)

// Phase PG (Booka Gratis): the public page of a business says whether its plan shows
// "Hecho con Booka"; the demo does not, the free plan does.
func TestContractPublicPoweredByBooka(t *testing.T) {
	c := loadContract(t)
	e := newGeoServer(t)
	owner := e.signIn(t, "dueno@example.com")
	body := `{"types":["barberia"],"name":"Barbería Gratis","contactPhone":"3001234567","cityId":"` + geotest.CaliID.String() + `","addressLine":"Calle 1"}`
	created := c.callAuth(t, e.srv, http.MethodPost, "/api/v1/businesses", body, owner, http.StatusCreated)
	id := uuid.MustParse(regexp.MustCompile(`"id":"([^"]+)"`).FindStringSubmatch(created)[1])
	slug := regexp.MustCompile(`"slug":"([^"]+)"`).FindStringSubmatch(created)[1]

	if got := c.callAuth(t, e.srv, http.MethodGet, "/api/v1/businesses/"+slug, "", "", http.StatusOK); !strings.Contains(got, `"poweredByBooka":false`) {
		t.Errorf("demo page = %s", got)
	}
	sub, ok := e.subs.Get(id)
	if !ok {
		t.Fatal("no subscription")
	}
	sub.Status, sub.PlanKey, sub.TrialEndsAt = domain.StatusActive, "gratis", nil
	e.subs.Set(sub)
	if got := c.callAuth(t, e.srv, http.MethodGet, "/api/v1/businesses/"+slug, "", "", http.StatusOK); !strings.Contains(got, `"poweredByBooka":true`) {
		t.Errorf("free plan page = %s", got)
	}
	// The list keeps its shape: no poweredByBooka there.
	if got := c.callAuth(t, e.srv, http.MethodGet, "/api/v1/businesses?cityId="+geotest.CaliID.String(), "", "", http.StatusOK); strings.Contains(got, "poweredByBooka") {
		t.Errorf("list = %s", got)
	}
}

// Phase PG (PG-B2): Booka Gratis takes 50 online appointments a month. The staff's view of the
// business shows the use; past the cap the public page stops taking bookings and a booking is
// 409 PLAN_APPOINTMENT_LIMIT.
func TestContractPlanAppointmentLimit(t *testing.T) {
	c := loadContract(t)
	e := newGeoServer(t)
	owner := e.signIn(t, "dueno@example.com")
	body := `{"types":["barberia"],"name":"Barbería Cupo","contactPhone":"3001234567","cityId":"` + geotest.CaliID.String() + `","addressLine":"Calle 1"}`
	created := c.callAuth(t, e.srv, http.MethodPost, "/api/v1/businesses", body, owner, http.StatusCreated)
	id := uuid.MustParse(regexp.MustCompile(`"id":"([^"]+)"`).FindStringSubmatch(created)[1])
	slug := regexp.MustCompile(`"slug":"([^"]+)"`).FindStringSubmatch(created)[1]

	// The demo: unlimited.
	if got := c.callAuth(t, e.srv, http.MethodGet, "/api/v1/business/"+id.String(), "", owner, http.StatusOK); !strings.Contains(got, `"usage":{"onlineAppointments":0,"monthlyAppointments":null}`) {
		t.Errorf("demo usage = %s", got)
	}
	sub, _ := e.subs.Get(id)
	sub.Status, sub.PlanKey, sub.TrialEndsAt = domain.StatusActive, "gratis", nil
	e.subs.Set(sub)
	if got := c.callAuth(t, e.srv, http.MethodGet, "/api/v1/businesses/"+slug, "", "", http.StatusOK); !strings.Contains(got, `"acceptingBookings":true,"bookingsClosedReason":null`) {
		t.Errorf("free plan page = %s", got)
	}
	for range 50 {
		a := uuid.Must(uuid.NewV7())
		e.sched.Appointments[a] = scheddomain.Appointment{ID: a, BusinessID: id, CreatedVia: scheddomain.ViaApp, Status: scheddomain.StatusConfirmed, CreatedAt: e.clock.Now()}
	}
	if got := c.callAuth(t, e.srv, http.MethodGet, "/api/v1/business/"+id.String(), "", owner, http.StatusOK); !strings.Contains(got, `"usage":{"onlineAppointments":50,"monthlyAppointments":50}`) {
		t.Errorf("free plan usage = %s", got)
	}
	if got := c.callAuth(t, e.srv, http.MethodGet, "/api/v1/businesses/"+slug, "", "", http.StatusOK); !strings.Contains(got, `"acceptingBookings":false,"bookingsClosedReason":"PLAN_APPOINTMENT_LIMIT"`) {
		t.Errorf("page past the cap = %s", got)
	}
}
