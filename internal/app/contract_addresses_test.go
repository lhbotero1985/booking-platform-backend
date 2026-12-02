package app

import (
	"net/http"
	"regexp"
	"strings"
	"testing"

	"github.com/lhbotero1985/booking-platform-backend/internal/modules/geography/application/geotest"
)

// TestContractAddresses (ADR-0030): the account's addresses and the search near one of them,
// against api/openapi.yaml.
func TestContractAddresses(t *testing.T) {
	c := loadContract(t)
	e := newGeoServer(t)
	ana := e.signIn(t, "ana@example.com")
	bob := e.signIn(t, "bob@example.com")
	idOf := func(s string) string { return regexp.MustCompile(`"id":"([^"]+)"`).FindStringSubmatch(s)[1] }
	const me = "/api/v1/me/addresses"

	if got := c.callAuth(t, e.srv, http.MethodGet, me, "", ana, http.StatusOK); strings.TrimSpace(got) != `{"items":[]}` {
		t.Errorf("no addresses: %s", got)
	}
	home := c.callAuth(t, e.srv, http.MethodPost, me, `{"kind":"HOME","addressLine":"Calle 5 # 38-25, Cali","details":"Apto 301","latitude":3.4516,"longitude":-76.532,"placeId":"ChIJ-casa"}`, ana, http.StatusCreated)
	if !strings.Contains(home, `"isDefault":true`) || !strings.Contains(home, `"label":null`) || !strings.Contains(home, `"placeId":"ChIJ-casa"`) {
		t.Errorf("home: %s", home)
	}
	homeID := idOf(home)
	other := c.callAuth(t, e.srv, http.MethodPost, me, `{"kind":"OTHER","label":"Casa de mi mamá","addressLine":"Carrera 100","latitude":3.40,"longitude":-76.54}`, ana, http.StatusCreated)
	otherID := idOf(other)
	if !strings.Contains(other, `"isDefault":false`) || !strings.Contains(other, `"placeId":null`) || !strings.Contains(other, `"details":""`) {
		t.Errorf("other: %s", other)
	}
	if got := c.callAuth(t, e.srv, http.MethodPost, me, `{"kind":"HOME","addressLine":"Otra","latitude":3,"longitude":-76}`, ana, http.StatusConflict); !strings.Contains(got, `"ADDRESS_KIND_TAKEN"`) {
		t.Errorf("second HOME: %s", got)
	}
	if got := c.callAuth(t, e.srv, http.MethodPost, me, `{"kind":"OTHER","addressLine":"x","latitude":95,"longitude":-76}`, ana, http.StatusBadRequest); !strings.Contains(got, `"INVALID_LABEL"`) || !strings.Contains(got, `"INVALID_COORDINATES"`) {
		t.Errorf("invalid: %s", got)
	}
	c.callAuth(t, e.srv, http.MethodPost, me, `{"kind":"HOME","addressLine":"x","latitude":3,"longitude":-76,"extra":1}`, ana, http.StatusBadRequest)
	c.callAuth(t, e.srv, http.MethodGet, me, "", "", http.StatusUnauthorized)

	// PATCH changes only what is sent; the default moves; another account gets 404.
	if got := c.callAuth(t, e.srv, http.MethodPatch, me+"/"+otherID, `{"details":"Casa 4","placeId":"ChIJ-mama"}`, ana, http.StatusOK); !strings.Contains(got, `"details":"Casa 4"`) || !strings.Contains(got, `"label":"Casa de mi mamá"`) {
		t.Errorf("patch: %s", got)
	}
	if got := c.callAuth(t, e.srv, http.MethodPost, me+"/"+otherID+"/default", "", ana, http.StatusOK); !strings.Contains(got, `"isDefault":true`) {
		t.Errorf("default: %s", got)
	}
	if got := c.callAuth(t, e.srv, http.MethodGet, me, "", ana, http.StatusOK); strings.Count(got, `"isDefault":true`) != 1 || !strings.HasPrefix(got, `{"items":[{"id":"`+otherID) {
		t.Errorf("list after default: %s", got)
	}
	if got := c.callAuth(t, e.srv, http.MethodGet, me, "", bob, http.StatusOK); strings.TrimSpace(got) != `{"items":[]}` {
		t.Errorf("bob sees: %s", got)
	}
	notOwned := c.callAuth(t, e.srv, http.MethodPatch, me+"/"+homeID, `{"details":"mía"}`, bob, http.StatusNotFound)
	missing := c.callAuth(t, e.srv, http.MethodPatch, me+"/01a20aae-0000-7000-8000-000000000000", `{"details":"x"}`, bob, http.StatusNotFound)
	strip := regexp.MustCompile(`"(instance|requestId)":"[^"]*"`)
	if strip.ReplaceAllString(notOwned, "") != strip.ReplaceAllString(missing, "") {
		t.Errorf("another account's address differs from a missing one:\n%s\n%s", notOwned, missing)
	}
	c.callAuth(t, e.srv, http.MethodDelete, me+"/"+homeID, "", bob, http.StatusNotFound)
	c.callAuth(t, e.srv, http.MethodPost, me+"/"+homeID+"/default", "", bob, http.StatusNotFound)
	c.callAuth(t, e.srv, http.MethodDelete, me+"/no-es-uuid", "", ana, http.StatusNotFound)
	// Deleting the default promotes the oldest left (the HOME).
	c.callAuth(t, e.srv, http.MethodDelete, me+"/"+otherID, "", ana, http.StatusNoContent)
	if got := c.callAuth(t, e.srv, http.MethodGet, me, "", ana, http.StatusOK); !strings.Contains(got, `"id":"`+homeID) || !strings.Contains(got, `"isDefault":true`) {
		t.Errorf("after deleting the default: %s", got)
	}

	// Near search: a bookable business ≈ 100 m from the HOME, with its distance.
	owner := e.signIn(t, "dueno@example.com")
	biz := idOf(c.callAuth(t, e.srv, http.MethodPost, "/api/v1/businesses", `{"types":["barberia"],"name":"Barbería Cercana","contactPhone":"3001234567","cityId":"`+geotest.CaliID.String()+`","addressLine":"Calle 6","coordinates":{"latitude":3.4525,"longitude":-76.532}}`, owner, http.StatusCreated))
	base := "/api/v1/business/" + biz
	pro := idOf(c.callAuth(t, e.srv, http.MethodPost, base+"/professionals", `{"email":"dueno@example.com","displayName":"El Dueño"}`, owner, http.StatusCreated))
	svc := idOf(c.callAuth(t, e.srv, http.MethodPost, base+"/services", `{"name":"Corte","durationMinutes":30,"priceMinor":2500000}`, owner, http.StatusCreated))
	c.callAuth(t, e.srv, http.MethodPut, base+"/professionals/"+pro+"/services", `{"serviceIds":["`+svc+`"]}`, owner, http.StatusOK)

	near := c.callAuth(t, e.srv, http.MethodGet, "/api/v1/businesses?lat=3.4516&lng=-76.532", "", "", http.StatusOK)
	m := regexp.MustCompile(`"distanceMeters":(\d+)`).FindStringSubmatch(near)
	if m == nil || len(m[1]) != 3 || !strings.Contains(near, `"name":"Barbería Cercana"`) {
		t.Errorf("near: %s", near)
	}
	if got := c.callAuth(t, e.srv, http.MethodGet, "/api/v1/businesses?cityId="+geotest.CaliID.String(), "", "", http.StatusOK); !strings.Contains(got, `"distanceMeters":null`) {
		t.Errorf("by city: %s", got)
	}
	if got := c.callAuth(t, e.srv, http.MethodGet, "/api/v1/businesses?lat=4.7546&lng=-74.0447&radiusKm=50", "", "", http.StatusOK); !strings.Contains(got, `"items":[]`) {
		t.Errorf("from Bogotá: %s", got)
	}
	for q, code := range map[string]string{
		"lat=3.45":                       "INVALID_COORDINATES",
		"lat=abc&lng=-76":                "INVALID_COORDINATES",
		"lat=3.45&lng=-76.5&radiusKm=51": "INVALID_RADIUS",
		"radiusKm=5&cityId=" + geotest.CaliID.String(): "INVALID_RADIUS",
		"": "REQUIRED",
	} {
		if got := c.callAuth(t, e.srv, http.MethodGet, "/api/v1/businesses?"+q, "", "", http.StatusBadRequest); !strings.Contains(got, `"`+code+`"`) {
			t.Errorf("%q: %s", q, got)
		}
	}
}
