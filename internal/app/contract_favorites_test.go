package app

import (
	"net/http"
	"regexp"
	"strings"
	"testing"

	"github.com/lhbotero1985/booking-platform-backend/internal/modules/geography/application/geotest"
)

// TestContractFavorites (ADR-0031): the account's favorite businesses and their count for the
// OWNER, against api/openapi.yaml.
func TestContractFavorites(t *testing.T) {
	c := loadContract(t)
	e := newGeoServer(t)
	ana := e.signIn(t, "ana@example.com")
	bob := e.signIn(t, "bob@example.com")
	owner := e.signIn(t, "dueno@example.com")
	idOf := func(s string) string { return regexp.MustCompile(`"id":"([^"]+)"`).FindStringSubmatch(s)[1] }
	const me = "/api/v1/me/favorites"

	biz := idOf(c.callAuth(t, e.srv, http.MethodPost, "/api/v1/businesses", `{"types":["spa"],"name":"Spa Favorito","contactPhone":"3001234567","cityId":"`+geotest.CaliID.String()+`","addressLine":"Calle 6"}`, owner, http.StatusCreated))
	if got := c.callAuth(t, e.srv, http.MethodGet, me, "", ana, http.StatusOK); strings.TrimSpace(got) != `{"items":[]}` {
		t.Errorf("no favorites: %s", got)
	}
	// Marking is idempotent; the list has the business as the directory shows it.
	c.callAuth(t, e.srv, http.MethodPut, me+"/"+biz, "", ana, http.StatusNoContent)
	c.callAuth(t, e.srv, http.MethodPut, me+"/"+biz, "", ana, http.StatusNoContent)
	got := c.callAuth(t, e.srv, http.MethodGet, me, "", ana, http.StatusOK)
	if strings.Count(got, `"favoritedAt"`) != 1 || !strings.Contains(got, `"name":"Spa Favorito"`) || !strings.Contains(got, `"available":true`) || !strings.Contains(got, `"rating":{`) {
		t.Errorf("list: %s", got)
	}
	if got := c.callAuth(t, e.srv, http.MethodGet, me, "", bob, http.StatusOK); strings.TrimSpace(got) != `{"items":[]}` {
		t.Errorf("bob sees: %s", got)
	}

	// The OWNER sees how many, never who.
	managed := c.callAuth(t, e.srv, http.MethodGet, "/api/v1/business/"+biz, "", owner, http.StatusOK)
	if !strings.Contains(managed, `"favoritesCount":1`) || strings.Contains(managed, "ana@example.com") {
		t.Errorf("managed: %s", managed)
	}

	// Unknown business, malformed id, no session.
	c.callAuth(t, e.srv, http.MethodPut, me+"/01a20aae-0000-7000-8000-000000000000", "", ana, http.StatusNotFound)
	c.callAuth(t, e.srv, http.MethodPut, me+"/no-es-uuid", "", ana, http.StatusNotFound)
	c.callAuth(t, e.srv, http.MethodPut, me+"/"+biz, "", "", http.StatusUnauthorized)
	c.callAuth(t, e.srv, http.MethodGet, me, "", "", http.StatusUnauthorized)

	// Unmarking is idempotent.
	c.callAuth(t, e.srv, http.MethodDelete, me+"/"+biz, "", ana, http.StatusNoContent)
	c.callAuth(t, e.srv, http.MethodDelete, me+"/"+biz, "", ana, http.StatusNoContent)
	if got := c.callAuth(t, e.srv, http.MethodGet, me, "", ana, http.StatusOK); strings.TrimSpace(got) != `{"items":[]}` {
		t.Errorf("after removing: %s", got)
	}
	if got := c.callAuth(t, e.srv, http.MethodGet, "/api/v1/business/"+biz, "", owner, http.StatusOK); !strings.Contains(got, `"favoritesCount":0`) {
		t.Errorf("count after removing: %s", got)
	}
}
