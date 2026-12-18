package app

import (
	"net/http"
	"regexp"
	"strings"
	"testing"

	"github.com/google/uuid"

	"github.com/lhbotero1985/booking-platform-backend/internal/modules/geography/application/geotest"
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
