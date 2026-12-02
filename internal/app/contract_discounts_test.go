package app

import (
	"net/http"
	"regexp"
	"strings"
	"testing"

	"github.com/lhbotero1985/booking-platform-backend/internal/modules/geography/application/geotest"
)

// TestContractDiscounts (ADR-0032): the OWNER's promotions, the public catalog, availability and
// business card with today's discount, and an appointment that keeps the discounted price, against
// api/openapi.yaml. The test clock is Monday 2026-11-23 12:00 UTC (07:00 in Cali).
func TestContractDiscounts(t *testing.T) {
	c := loadContract(t)
	e := newGeoServer(t)
	owner := e.signIn(t, "dueno@example.com")
	barber := e.signIn(t, "juan@example.com")
	ana := e.signIn(t, "ana@example.com")
	idOf := func(s string) string { return regexp.MustCompile(`"id":"([^"]+)"`).FindStringSubmatch(s)[1] }
	created := c.callAuth(t, e.srv, http.MethodPost, "/api/v1/businesses", `{"types":["barberia"],"name":"Barbería Promo","contactPhone":"3001234567","cityId":"`+geotest.CaliID.String()+`","addressLine":"Calle 1"}`, owner, http.StatusCreated)
	biz, slug := idOf(created), regexp.MustCompile(`"slug":"([^"]+)"`).FindStringSubmatch(created)[1]
	base := "/api/v1/business/" + biz
	c.callAuth(t, e.srv, http.MethodPost, base+"/members", `{"email":"juan@example.com","role":"PROFESSIONAL"}`, owner, http.StatusCreated)
	juan := idOf(c.callAuth(t, e.srv, http.MethodPost, base+"/professionals", `{"email":"juan@example.com","displayName":"Juan"}`, owner, http.StatusCreated))
	corte := idOf(c.callAuth(t, e.srv, http.MethodPost, base+"/services", `{"name":"Corte","durationMinutes":30,"priceMinor":2500000}`, owner, http.StatusCreated))
	c.callAuth(t, e.srv, http.MethodPut, base+"/professionals/"+juan+"/schedule", `{"days":[{"weekday":"TUESDAY","workingHours":[{"start":"09:00","end":"12:00"}]}]}`, owner, http.StatusOK)
	c.callAuth(t, e.srv, http.MethodPut, base+"/professionals/"+juan+"/services", `{"serviceIds":["`+corte+`"]}`, owner, http.StatusOK)
	card := func() string {
		return c.callAuth(t, e.srv, http.MethodGet, "/api/v1/businesses/"+slug, "", "", http.StatusOK)
	}
	if !strings.Contains(card(), `"hasDiscount":false`) {
		t.Errorf("card before: %s", card())
	}

	// The OWNER creates it; a professional cannot; validation and overlaps.
	const disc = "/discounts"
	promo := `{"name":"Lunes y martes","percent":20,"startsOn":"2026-11-23","endsOn":"2026-12-31","weekdays":["MONDAY","TUESDAY"],"serviceIds":["` + corte + `"]}`
	c.callAuth(t, e.srv, http.MethodPost, base+disc, promo, barber, http.StatusForbidden)
	d := c.callAuth(t, e.srv, http.MethodPost, base+disc, promo, owner, http.StatusCreated)
	if !strings.Contains(d, `"state":"ACTIVE"`) || !strings.Contains(d, `"weekdays":["MONDAY","TUESDAY"]`) || !strings.Contains(d, `"endedAt":null`) {
		t.Errorf("created: %s", d)
	}
	id := idOf(d)
	if got := c.callAuth(t, e.srv, http.MethodPost, base+disc, `{"name":"Otra","percent":10,"startsOn":"2026-12-01","endsOn":"2026-12-05","serviceIds":["`+corte+`"]}`, owner, http.StatusConflict); !strings.Contains(got, `"DISCOUNT_OVERLAP"`) {
		t.Errorf("overlap: %s", got)
	}
	if got := c.callAuth(t, e.srv, http.MethodPost, base+disc, `{"name":"Mala","percent":95,"startsOn":"2026-12-01","endsOn":"2026-12-05","serviceIds":["`+corte+`"]}`, owner, http.StatusBadRequest); !strings.Contains(got, `"INVALID_PERCENT"`) {
		t.Errorf("95%%: %s", got)
	}
	c.callAuth(t, e.srv, http.MethodPost, base+disc, `{"name":"Mala","percent":10,"extra":1}`, owner, http.StatusBadRequest)
	// P-23: the proposal's example lists both invalid fields.
	if got := c.callAuth(t, e.srv, http.MethodPost, base+disc, `{"name":"P","percent":95,"startsOn":"2026-12-01","endsOn":"2026-12-05","serviceIds":["`+corte+`"]}`, owner, http.StatusBadRequest); !strings.Contains(got, `{"field":"name","message":"INVALID_NAME"}`) || !strings.Contains(got, `{"field":"percent","message":"INVALID_PERCENT"}`) {
		t.Errorf("name and percent = %s", got)
	}
	if got := c.callAuth(t, e.srv, http.MethodGet, base+disc, "", owner, http.StatusOK); strings.Count(got, `"id":"`) != 1 {
		t.Errorf("list: %s", got)
	}

	// Today (Monday) the catalog and the card show it; Tuesday's availability has the price.
	cat := c.callAuth(t, e.srv, http.MethodGet, "/api/v1/businesses/"+slug+"/catalog", "", "", http.StatusOK)
	if !strings.Contains(cat, `"priceMinor":2500000`) || !strings.Contains(cat, `"discountedPriceMinor":2000000`) || !strings.Contains(cat, `"endsOn":"2026-12-31"`) {
		t.Errorf("catalog: %s", cat)
	}
	if !strings.Contains(card(), `"hasDiscount":true`) {
		t.Errorf("card: %s", card())
	}
	av := c.callAuth(t, e.srv, http.MethodGet, "/api/v1/businesses/"+slug+"/availability?serviceId="+corte+"&professionalId="+juan+"&date=2026-11-24", "", "", http.StatusOK)
	if !strings.Contains(av, `"price":{"listPriceMinor":2500000,"discountPercent":20,"priceMinor":2000000,"discount":{"name":"Lunes y martes"`) {
		t.Errorf("availability: %s", av)
	}

	// Ana books Tuesday 09:00: the appointment keeps the three values.
	booked := c.callWith(t, e.srv, http.MethodPost, "/api/v1/appointments", `{"businessId":"`+biz+`","serviceId":"`+corte+`","professionalId":"`+juan+`","startAt":"2026-11-24T14:00:00Z"}`, ana, map[string]string{"Idempotency-Key": "ana-promo-0001"}, http.StatusCreated)
	if !strings.Contains(booked, `"priceMinor":2000000,"listPriceMinor":2500000,"discountPercent":20`) {
		t.Errorf("booked: %s", booked)
	}
	appt := idOf(booked)

	// Changing and ending it: booked appointments keep their price.
	if got := c.callAuth(t, e.srv, http.MethodPatch, base+disc+"/"+id, `{"percent":50}`, owner, http.StatusOK); !strings.Contains(got, `"percent":50`) {
		t.Errorf("patch: %s", got)
	}
	ended := c.callAuth(t, e.srv, http.MethodPost, base+disc+"/"+id+"/end", "", owner, http.StatusOK)
	if !strings.Contains(ended, `"state":"ENDED"`) {
		t.Errorf("ended: %s", ended)
	}
	if got := c.callAuth(t, e.srv, http.MethodPost, base+disc+"/"+id+"/end", "", owner, http.StatusConflict); !strings.Contains(got, `"DISCOUNT_ENDED"`) {
		t.Errorf("end again: %s", got)
	}
	c.callAuth(t, e.srv, http.MethodPatch, base+disc+"/"+id, `{"percent":5}`, owner, http.StatusConflict)
	if got := c.callAuth(t, e.srv, http.MethodGet, "/api/v1/me/appointments/"+appt, "", ana, http.StatusOK); !strings.Contains(got, `"priceMinor":2000000,"listPriceMinor":2500000,"discountPercent":20`) {
		t.Errorf("my appointment after the end: %s", got)
	}
	if got := c.callAuth(t, e.srv, http.MethodGet, "/api/v1/businesses/"+slug+"/catalog", "", "", http.StatusOK); !strings.Contains(got, `"discount":null`) {
		t.Errorf("catalog after the end: %s", got)
	}
	if !strings.Contains(card(), `"hasDiscount":false`) {
		t.Errorf("card after the end: %s", card())
	}
	c.callAuth(t, e.srv, http.MethodPost, base+disc+"/01a20aae-0000-7000-8000-000000000000/end", "", owner, http.StatusNotFound)
}
