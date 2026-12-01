package app

import (
	"net/http"
	"regexp"
	"strings"
	"testing"

	"github.com/lhbotero1985/booking-platform-backend/internal/modules/geography/application/geotest"
)

// TestContractAgenda (T6.5): agenda and "my appointments" against api/openapi.yaml, with who may
// see what. Tuesday 2026-11-24 in Cali; the test clock is Monday 2026-11-23 12:00 UTC.
func TestContractAgenda(t *testing.T) {
	c := loadContract(t)
	e := newGeoServer(t)
	owner := e.signIn(t, "dueno@example.com")
	barber := e.signIn(t, "juan@example.com")
	ana := e.signIn(t, "ana@example.com")
	bob := e.signIn(t, "bob@example.com")
	idOf := func(s string) string { return regexp.MustCompile(`"id":"([^"]+)"`).FindStringSubmatch(s)[1] }
	biz := idOf(c.callAuth(t, e.srv, http.MethodPost, "/api/v1/businesses", `{"types":["barberia"],"name":"Barbería Agenda Semanal","contactPhone":"3001234567","cityId":"`+geotest.CaliID.String()+`","addressLine":"Calle 1"}`, owner, http.StatusCreated))
	base := "/api/v1/business/" + biz
	c.callAuth(t, e.srv, http.MethodPost, base+"/members", `{"email":"juan@example.com","role":"PROFESSIONAL"}`, owner, http.StatusCreated)
	juan := idOf(c.callAuth(t, e.srv, http.MethodPost, base+"/professionals", `{"email":"juan@example.com","displayName":"Juan"}`, owner, http.StatusCreated))
	boss := idOf(c.callAuth(t, e.srv, http.MethodPost, base+"/professionals", `{"email":"dueno@example.com","displayName":"El Dueño"}`, owner, http.StatusCreated))
	svc := idOf(c.callAuth(t, e.srv, http.MethodPost, base+"/services", `{"name":"Corte","durationMinutes":30,"priceMinor":2500000}`, owner, http.StatusCreated))
	for _, p := range []string{juan, boss} {
		c.callAuth(t, e.srv, http.MethodPut, base+"/professionals/"+p+"/schedule", `{"days":[{"weekday":"TUESDAY","workingHours":[{"start":"09:00","end":"12:00"}]}]}`, owner, http.StatusOK)
		c.callAuth(t, e.srv, http.MethodPut, base+"/professionals/"+p+"/services", `{"serviceIds":["`+svc+`"]}`, owner, http.StatusOK)
	}
	key := func(k string) map[string]string { return map[string]string{"Idempotency-Key": k} }
	appt := idOf(c.callWith(t, e.srv, http.MethodPost, "/api/v1/appointments", `{"businessId":"`+biz+`","serviceId":"`+svc+`","professionalId":"`+juan+`","startAt":"2026-11-24T14:00:00Z"}`, ana, key("ana-agenda-0001"), http.StatusCreated))
	lauraAppt := idOf(c.callWith(t, e.srv, http.MethodPost, base+"/appointments", `{"professionalId":"`+boss+`","serviceId":"`+svc+`","startAt":"2026-11-24T15:00:00Z","customer":{"fullName":"Laura","phone":"3115550303"}}`, owner, key("owner-agenda-0001"), http.StatusCreated))

	agenda := func(tok, query string, want int) string {
		return c.callAuth(t, e.srv, http.MethodGet, base+"/agenda"+query, "", tok, want)
	}
	if got := agenda(owner, "?view=week&date=2026-11-24", http.StatusOK); strings.Count(got, `"professionalName"`) != 2 ||
		!strings.Contains(got, `"from":"2026-11-23"`) || !strings.Contains(got, `"to":"2026-11-29"`) || !strings.Contains(got, `"startLocal":"2026-11-24T09:00:00-05:00"`) {
		t.Errorf("owner, week = %s", got)
	}
	if got := agenda(owner, "?view=day&date=2026-11-24&professionalId="+boss, http.StatusOK); strings.Count(got, `"professionalName"`) != 1 || !strings.Contains(got, `"name":"Laura"`) {
		t.Errorf("owner, his own agenda = %s", got)
	}
	if got := agenda(barber, "?view=month&date=2026-11-24", http.StatusOK); strings.Count(got, `"professionalName":"Juan"`) != 1 || strings.Contains(got, "Laura") {
		t.Errorf("barber, his month = %s", got)
	}
	agenda(barber, "?date=2026-11-24&professionalId="+boss, http.StatusForbidden)
	agenda(ana, "?date=2026-11-24", http.StatusNotFound) // a customer is not staff
	agenda(owner, "?view=decade", http.StatusBadRequest)
	if got := agenda(owner, "?view=day&date=2026-11-24&limit=1", http.StatusOK); !strings.Contains(got, `"nextCursor":"`) {
		t.Errorf("paginated = %s", got)
	}

	mine := c.callAuth(t, e.srv, http.MethodGet, "/api/v1/me/appointments", "", ana, http.StatusOK)
	if !strings.Contains(mine, `"name":"Barbería Agenda Semanal"`) || !strings.Contains(mine, `"name":"Juan"`) || !strings.Contains(mine, `"nextCursor":null`) {
		t.Errorf("my appointments = %s", mine)
	}
	if !strings.Contains(mine, `"serviceId":"`+svc+`"`) { // P-8
		t.Errorf("my appointments without the service id = %s", mine)
	}
	c.callAuth(t, e.srv, http.MethodGet, "/api/v1/me/appointments?scope=past", "", ana, http.StatusOK)
	c.callAuth(t, e.srv, http.MethodGet, "/api/v1/me/appointments?scope=all", "", ana, http.StatusBadRequest)
	c.callAuth(t, e.srv, http.MethodGet, "/api/v1/me/appointments/"+appt, "", ana, http.StatusOK)
	other := c.callAuth(t, e.srv, http.MethodGet, "/api/v1/me/appointments/"+appt, "", bob, http.StatusNotFound)
	missing := c.callAuth(t, e.srv, http.MethodGet, "/api/v1/me/appointments/01a20aae-0000-7000-8000-000000000000", "", bob, http.StatusNotFound)
	strip := regexp.MustCompile(`"(instance|requestId)":"[^"]*"`)
	if strip.ReplaceAllString(other, "") != strip.ReplaceAllString(missing, "") {
		t.Errorf("another customer's appointment differs from a missing one:\n%s\n%s", other, missing)
	}

	// P-9: the staff's free times. Ana's 09:00 with Juan is busy, unless it is the one being moved.
	avail := func(tok, query string, want int) string {
		return c.callAuth(t, e.srv, http.MethodGet, base+"/availability"+query, "", tok, want)
	}
	juanTuesday := "?serviceId=" + svc + "&professionalId=" + juan + "&date=2026-11-24"
	nine := `"startLocal":"2026-11-24T09:00:00-05:00"`
	if got := avail(owner, juanTuesday, http.StatusOK); strings.Contains(got, nine) || !strings.Contains(got, `"durationMinutes":30`) {
		t.Errorf("staff availability = %s", got)
	}
	if got := avail(barber, juanTuesday+"&excludeAppointmentId="+appt, http.StatusOK); !strings.Contains(got, nine) {
		t.Errorf("moving Ana's appointment = %s", got)
	}
	avail(barber, "?serviceId="+svc+"&professionalId="+boss+"&date=2026-11-24", http.StatusForbidden)
	avail(ana, juanTuesday, http.StatusNotFound) // a customer is not staff
	avail(owner, "?serviceId="+svc+"&professionalId="+juan+"&date=24-11-2026", http.StatusBadRequest)

	// P-10: a customer's appointments; Laura's is with the owner's own profile.
	laura := idOf(c.callAuth(t, e.srv, http.MethodGet, base+"/customers?q=Laura", "", owner, http.StatusOK))
	history := func(tok, customer, query string, want int) string {
		return c.callAuth(t, e.srv, http.MethodGet, base+"/customers/"+customer+"/appointments"+query, "", tok, want)
	}
	if got := history(owner, laura, "", http.StatusOK); !strings.Contains(got, `"professionalName":"El Dueño"`) || !strings.Contains(got, `"timeZone":"America/Bogota"`) || !strings.Contains(got, `"nextCursor":null`) {
		t.Errorf("owner, Laura's appointments = %s", got)
	}
	if got := history(barber, laura, "", http.StatusOK); strings.Contains(got, "El Dueño") {
		t.Errorf("barber sees another agenda's appointment = %s", got)
	}
	history(owner, laura, "?scope=past", http.StatusOK)
	history(owner, laura, "?scope=all", http.StatusBadRequest)
	history(owner, "01a20aae-0000-7000-8000-000000000000", "", http.StatusNotFound)
	history(ana, laura, "", http.StatusNotFound)

	// P-1: the memberships come with their business.
	for _, tok := range []string{owner, barber} {
		if got := c.callAuth(t, e.srv, http.MethodGet, "/api/v1/me/memberships", "", tok, http.StatusOK); !strings.Contains(got,
			`"business":{"name":"Barbería Agenda Semanal","slug":"barberia-agenda-semanal","status":"ACTIVE","timeZone":"America/Bogota","entitled":true}`) {
			t.Errorf("memberships = %s", got)
		}
	}

	// P-4: one appointment and one customer, from a link.
	detail := func(tok, id string, want int) string {
		return c.callAuth(t, e.srv, http.MethodGet, base+"/appointments/"+id, "", tok, want)
	}
	if got := detail(owner, lauraAppt, http.StatusOK); !strings.Contains(got, `"professionalName":"El Dueño"`) || !strings.Contains(got, `"version":`) ||
		!strings.Contains(got, `"timeZone":"America/Bogota"`) || !strings.Contains(got, `"startLocal":"2026-11-24T10:00:00-05:00"`) || !strings.Contains(got, `"cancelledAt":null`) {
		t.Errorf("owner, Laura's appointment = %s", got)
	}
	if got := detail(barber, appt, http.StatusOK); !strings.Contains(got, `"hasAccount":true`) || !strings.Contains(got, `"serviceId":"`+svc+`"`) {
		t.Errorf("barber, his own appointment = %s", got)
	}
	detail(barber, lauraAppt, http.StatusForbidden) // another professional's agenda
	detail(ana, appt, http.StatusNotFound)          // a customer is not staff
	detail(owner, "01a20aae-0000-7000-8000-000000000000", http.StatusNotFound)
	if got := c.callAuth(t, e.srv, http.MethodGet, base+"/customers/"+laura, "", barber, http.StatusOK); !strings.Contains(got, `"fullName":"Laura"`) {
		t.Errorf("Laura's card = %s", got)
	}
	c.callAuth(t, e.srv, http.MethodGet, base+"/customers/01a20aae-0000-7000-8000-000000000000", "", owner, http.StatusNotFound)
	c.callAuth(t, e.srv, http.MethodGet, base+"/customers/"+laura, "", ana, http.StatusNotFound)

	// P-12: statistics. Juan's and the owner's Tuesday 09:00–12:00 (180 min each), two booked
	// appointments of 30 min.
	stats := func(tok, path string, want int) string {
		return c.callAuth(t, e.srv, http.MethodGet, path, "", tok, want)
	}
	week := "?from=2026-11-23&to=2026-11-29"
	if got := stats(owner, base+"/stats"+week, http.StatusOK); !strings.Contains(got, `"currency":"COP"`) || strings.Count(got, `"period":`) != 7 ||
		!strings.Contains(got, `"bookedMinutes":60,"availableMinutes":360,"occupancyPercent":17`) || !strings.Contains(got, `"byProfessional":[`) {
		t.Errorf("owner stats = %s", got)
	}
	if got := stats(barber, base+"/stats"+week+"&groupBy=month", http.StatusOK); strings.Contains(got, "byProfessional") || !strings.Contains(got, `"period":"2026-11"`) ||
		!strings.Contains(got, `"bookedMinutes":30,"availableMinutes":180`) {
		t.Errorf("barber stats = %s", got)
	}
	stats(barber, base+"/stats"+week+"&professionalId="+boss, http.StatusForbidden)
	stats(ana, base+"/stats"+week, http.StatusNotFound)
	if got := stats(owner, base+"/stats?from=2026-11-29&to=2026-11-23", http.StatusBadRequest); !strings.Contains(got, `"INVALID_RANGE"`) {
		t.Errorf("reversed range = %s", got)
	}
	stats(owner, base+"/stats?from=2026-11-23", http.StatusBadRequest)
	if got := stats(owner, "/api/v1/me/stats"+week+"&groupBy=year", http.StatusOK); !strings.Contains(got, `"byBusiness":[{"businessId":"`+biz+`"`) || !strings.Contains(got, `"totalsByCurrency":[{"currency":"COP"`) {
		t.Errorf("my stats = %s", got)
	}
	if got := stats(barber, "/api/v1/me/stats"+week, http.StatusOK); !strings.Contains(got, `"byBusiness":[]`) || !strings.Contains(got, `"currency":null`) {
		t.Errorf("my stats, not an owner = %s", got)
	}
	stats(owner, "/api/v1/me/stats?from=2026-11-23&to=2027-11-29", http.StatusBadRequest)
}
