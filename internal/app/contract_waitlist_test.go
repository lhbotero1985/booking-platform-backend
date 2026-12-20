package app

import (
	"net/http"
	"regexp"
	"strings"
	"testing"

	"github.com/lhbotero1985/booking-platform-backend/internal/modules/geography/application/geotest"
)

// TestContractWaitlist (LE-1/LE-4/LE-6, ADR-0044): the customer's and the staff's waitlist
// endpoints against api/openapi.yaml. Tuesday 2026-11-24 in Cali (UTC-5), 09:00–10:00; the test
// clock starts Monday 2026-11-23 12:00 UTC.
func TestContractWaitlist(t *testing.T) {
	c := loadContract(t)
	e := newGeoServer(t)
	owner := e.signIn(t, "dueno@example.com")
	barber := e.signIn(t, "juan@example.com")
	ana := e.signIn(t, "ana@example.com")
	bob := e.signIn(t, "bob@example.com")
	idOf := func(s string) string { return regexp.MustCompile(`"id":"([^"]+)"`).FindStringSubmatch(s)[1] }
	biz := idOf(c.callAuth(t, e.srv, http.MethodPost, "/api/v1/businesses", `{"types":["barberia"],"name":"Barbería Espera","contactPhone":"3001234567","cityId":"`+geotest.CaliID.String()+`","addressLine":"Calle 1"}`, owner, http.StatusCreated))
	base := "/api/v1/business/" + biz
	c.callAuth(t, e.srv, http.MethodPost, base+"/members", `{"email":"juan@example.com","role":"PROFESSIONAL"}`, owner, http.StatusCreated)
	juan := idOf(c.callAuth(t, e.srv, http.MethodPost, base+"/professionals", `{"email":"juan@example.com","displayName":"Juan"}`, owner, http.StatusCreated))
	svc := idOf(c.callAuth(t, e.srv, http.MethodPost, base+"/services", `{"name":"Corte","durationMinutes":30,"priceMinor":2500000}`, owner, http.StatusCreated))
	c.callAuth(t, e.srv, http.MethodPut, base+"/professionals/"+juan+"/schedule", `{"days":[{"weekday":"TUESDAY","workingHours":[{"start":"09:00","end":"10:00"}]}]}`, owner, http.StatusOK)
	c.callAuth(t, e.srv, http.MethodPut, base+"/professionals/"+juan+"/services", `{"serviceIds":["`+svc+`"]}`, owner, http.StatusOK)
	join := `{"businessId":"` + biz + `","serviceId":"` + svc + `","professionalId":"` + juan + `","date":"2026-11-24","window":"MORNING"}`
	const me = "/api/v1/me/waitlist"

	// Free times: book one instead.
	if got := c.callAuth(t, e.srv, http.MethodPost, me, join, bob, http.StatusConflict); !strings.Contains(got, `"code":"WAITLIST_SLOTS_AVAILABLE"`) ||
		!strings.Contains(got, `"conflicts":[{"professionalId":"`+juan+`","startAt":"2026-11-24T14:00:00Z"}`) {
		t.Errorf("free day = %s", got)
	}
	key := func(k string) map[string]string { return map[string]string{"Idempotency-Key": k} }
	var appts []string
	for i, at := range []string{"14:00", "14:30"} {
		appts = append(appts, idOf(c.callWith(t, e.srv, http.MethodPost, "/api/v1/appointments", `{"businessId":"`+biz+`","serviceId":"`+svc+`","professionalId":"`+juan+`","startAt":"2026-11-24T`+at+`:00Z"}`, ana, key("ana-espera-000"+string(rune('1'+i))), http.StatusCreated)))
	}

	// Validation.
	got := c.callAuth(t, e.srv, http.MethodPost, me, `{"businessId":"x","window":"NIGHT"}`, bob, http.StatusBadRequest)
	for _, want := range []string{`{"field":"businessId","message":"INVALID"}`} {
		if !strings.Contains(got, want) {
			t.Errorf("invalid: missing %s in %s", want, got)
		}
	}
	got = c.callAuth(t, e.srv, http.MethodPost, me, `{"businessId":"`+biz+`","window":"NIGHT"}`, bob, http.StatusBadRequest)
	for _, want := range []string{`{"field":"serviceId","message":"REQUIRED"}`, `{"field":"date","message":"REQUIRED"}`, `{"field":"window","message":"INVALID"}`} {
		if !strings.Contains(got, want) {
			t.Errorf("invalid: missing %s in %s", want, got)
		}
	}
	if got := c.callAuth(t, e.srv, http.MethodPost, me, strings.Replace(join, "2026-11-24", "2027-11-24", 1), bob, http.StatusBadRequest); !strings.Contains(got, `{"field":"date","message":"DATE_OUT_OF_RANGE"}`) {
		t.Errorf("beyond the horizon = %s", got)
	}
	c.callAuth(t, e.srv, http.MethodPost, me, join[:len(join)-1]+`,"extra":1}`, bob, http.StatusBadRequest)

	// Bob joins the full day.
	entry := c.callAuth(t, e.srv, http.MethodPost, me, join, bob, http.StatusCreated)
	for _, want := range []string{`"businessName":"Barbería Espera"`, `"serviceName":"Corte"`, `"professionalName":"Juan"`, `"date":"2026-11-24"`,
		`"window":"MORNING"`, `"windowStartAt":"2026-11-24T05:00:00Z"`, `"windowEndAt":"2026-11-24T17:00:00Z"`, `"status":"ACTIVE"`, `"source":"CUSTOMER"`, `"appointmentId":null`} {
		if !strings.Contains(entry, want) {
			t.Errorf("entry: missing %s in %s", want, entry)
		}
	}
	if strings.Contains(entry, `"customer"`) {
		t.Errorf("the customer's view shows the customer block: %s", entry)
	}
	bobEntry := idOf(entry)
	if got := c.callAuth(t, e.srv, http.MethodPost, me, join, bob, http.StatusConflict); !strings.Contains(got, `"code":"WAITLIST_DUPLICATE"`) {
		t.Errorf("duplicate = %s", got)
	}
	if got := c.callAuth(t, e.srv, http.MethodGet, me, "", bob, http.StatusOK); strings.Count(got, `"id":`) != 1 {
		t.Errorf("mine = %s", got)
	}
	if got := c.callAuth(t, e.srv, http.MethodGet, me, "", ana, http.StatusOK); strings.TrimSpace(got) != `{"entries":[]}` {
		t.Errorf("another's = %s", got)
	}

	// The staff: the day's list with the customer, add and remove; the figures for the OWNER.
	c.callAuth(t, e.srv, http.MethodGet, base+"/waitlist?date=2026-11-24", "", bob, http.StatusNotFound)
	c.callAuth(t, e.srv, http.MethodGet, base+"/waitlist?date=ayer", "", barber, http.StatusBadRequest)
	if got := c.callAuth(t, e.srv, http.MethodGet, base+"/waitlist?date=2026-11-24", "", barber, http.StatusOK); !strings.Contains(got, `"customer":{"customerId":null,"name":`) {
		t.Errorf("day list = %s", got)
	}
	staffAppt := c.callAuth(t, e.srv, http.MethodGet, base+"/appointments/"+appts[0], "", owner, http.StatusOK)
	m := regexp.MustCompile(`"customer":\{"id":"([^"]+)"`).FindStringSubmatch(staffAppt)
	if m == nil {
		t.Fatalf("no customer id in %s", staffAppt)
	}
	staffJoin := `{"customerId":"` + m[1] + `","serviceId":"` + svc + `","date":"2026-11-24","window":"ALL_DAY"}`
	if got := c.callAuth(t, e.srv, http.MethodPost, base+"/waitlist", `{"serviceId":"`+svc+`","date":"2026-11-24","window":"ALL_DAY"}`, barber, http.StatusBadRequest); !strings.Contains(got, `{"field":"customerId","message":"REQUIRED"}`) {
		t.Errorf("no customer = %s", got)
	}
	added := c.callAuth(t, e.srv, http.MethodPost, base+"/waitlist", staffJoin, barber, http.StatusCreated)
	if !strings.Contains(added, `"source":"STAFF"`) || !strings.Contains(added, `"professionalId":null`) || !strings.Contains(added, `"customer":{"customerId":"`+m[1]+`"`) {
		t.Errorf("staff add = %s", added)
	}
	c.callAuth(t, e.srv, http.MethodDelete, base+"/waitlist/"+idOf(added), "", bob, http.StatusNotFound)
	c.callAuth(t, e.srv, http.MethodDelete, base+"/waitlist/"+idOf(added), "", barber, http.StatusNoContent)
	if got := c.callAuth(t, e.srv, http.MethodDelete, base+"/waitlist/"+idOf(added), "", barber, http.StatusConflict); !strings.Contains(got, `"code":"WAITLIST_ENTRY_NOT_ACTIVE"`) {
		t.Errorf("removed twice = %s", got)
	}
	c.callAuth(t, e.srv, http.MethodGet, base+"/waitlist/metrics", "", barber, http.StatusForbidden)
	if got := c.callAuth(t, e.srv, http.MethodGet, base+"/waitlist/metrics", "", owner, http.StatusOK); strings.TrimSpace(got) !=
		`{"entries":2,"active":1,"notified":0,"booked":0,"bookedAfterNotice":0,"expired":0,"cancelled":1}` { //nolint:misspell // API field
		t.Errorf("metrics = %s", got)
	}
	var audited int
	for _, a := range e.waitlist.Audits() {
		if strings.HasPrefix(a.Action, "waitlist.") {
			audited++
		}
	}
	if audited != 2 {
		t.Errorf("audited %d", audited)
	}

	// The customer leaves; another's entry is a 404.
	c.callAuth(t, e.srv, http.MethodDelete, me+"/"+bobEntry, "", ana, http.StatusNotFound)
	c.callAuth(t, e.srv, http.MethodDelete, me+"/"+bobEntry, "", bob, http.StatusNoContent)
	c.callAuth(t, e.srv, http.MethodDelete, me+"/"+bobEntry, "", bob, http.StatusConflict)
	c.callAuth(t, e.srv, http.MethodDelete, me+"/no-es-uuid", "", bob, http.StatusNotFound)
}
