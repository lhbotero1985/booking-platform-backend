package app

import (
	"context"
	"net/http"
	"regexp"
	"strings"
	"testing"

	"github.com/lhbotero1985/booking-platform-backend/internal/modules/geography/application/geotest"
)

// TestContractBusinessTypes (2026-11-28): the public list, the administrator's, the types of a
// business on creation and edit, and the search filter; every response against the document.
func TestContractBusinessTypes(t *testing.T) {
	c := loadContract(t)
	e := newGeoServer(t)
	owner := e.signIn(t, "dueno@example.com")
	admin := e.signIn(t, "admin@example.com")
	if err := e.identity.SetPlatformAdmin(context.Background(), "admin@example.com", true); err != nil {
		t.Fatal(err)
	}
	if got := c.callAuth(t, e.srv, http.MethodGet, "/api/v1/business-types", "", "", http.StatusOK); strings.Count(got, `"key":`) != 10 ||
		!strings.HasPrefix(got, `{"items":[{"key":"barberia","name":"Barbería","clinical":null,"clinicalProfession":null}`) || !strings.Contains(got, `"name":"Uñas (manos y pies)"`) ||
		!strings.Contains(got, `{"key":"estetica","name":"Estética facial y corporal","clinical":"AESTHETIC","clinicalProfession":"AESTHETICS"}`) {
		t.Errorf("public list = %s", got)
	}

	cali := geotest.CaliID.String()
	body := func(name, types string) string {
		return `{"name":"` + name + `","contactPhone":"3001234567","cityId":"` + cali + `","addressLine":"Calle 1"` + types + `}`
	}
	if got := c.callAuth(t, e.srv, http.MethodPost, "/api/v1/businesses", body("Sin Tipo", ""), owner, http.StatusBadRequest); !strings.Contains(got, `"field":"types","message":"REQUIRED"`) {
		t.Errorf("without types = %s", got)
	}
	if got := c.callAuth(t, e.srv, http.MethodPost, "/api/v1/businesses", body("Cuatro", `,"types":["barberia","spa","unas","masajes"]`), owner, http.StatusBadRequest); !strings.Contains(got, `"TOO_MANY_TYPES"`) {
		t.Errorf("four types = %s", got)
	}
	created := c.callAuth(t, e.srv, http.MethodPost, "/api/v1/businesses", body("Salón Belleza Total", `,"types":["peluqueria","unas"]`), owner, http.StatusCreated)
	if !strings.Contains(created, `"types":[{"key":"peluqueria","name":"Peluquería y salón de belleza"},{"key":"unas","name":"Uñas (manos y pies)"}]`) {
		t.Errorf("created = %s", created)
	}
	id := regexp.MustCompile(`"id":"([^"]+)"`).FindStringSubmatch(created)[1]
	slug := regexp.MustCompile(`"slug":"([^"]+)"`).FindStringSubmatch(created)[1]
	if got := c.callAuth(t, e.srv, http.MethodPatch, "/api/v1/business/"+id, `{"types":["spa","unas","peluqueria"]}`, owner, http.StatusOK); !strings.Contains(got, `"types":[{"key":"spa","name":"Spa"}`) {
		t.Errorf("patch = %s", got)
	}
	c.callAuth(t, e.srv, http.MethodPatch, "/api/v1/business/"+id, `{"types":["spa","spa"]}`, owner, http.StatusBadRequest)
	if got := c.callAuth(t, e.srv, http.MethodGet, "/api/v1/businesses/"+slug, "", "", http.StatusOK); !strings.Contains(got, `"types":[{"key":"spa","name":"Spa"},{"key":"unas"`) {
		t.Errorf("public business = %s", got)
	}

	// The administrator's list.
	c.callAuth(t, e.srv, http.MethodGet, "/api/v1/admin/business-types", "", owner, http.StatusForbidden)
	c.callAuth(t, e.srv, http.MethodPost, "/api/v1/admin/business-types", `{"key":"podologia","name":"Podología"}`, owner, http.StatusForbidden)
	c.callAuth(t, e.srv, http.MethodPost, "/api/v1/admin/business-types", `{"key":"Mala Clave","name":"x"}`, admin, http.StatusBadRequest)
	c.callAuth(t, e.srv, http.MethodPost, "/api/v1/admin/business-types", `{"key":"spa","name":"Otro"}`, admin, http.StatusConflict)
	if got := c.callAuth(t, e.srv, http.MethodPost, "/api/v1/admin/business-types", `{"key":"podologia","name":"Podología","sortOrder":35}`, admin, http.StatusCreated); !strings.Contains(got, `"active":true`) {
		t.Errorf("create type = %s", got)
	}
	if got := c.callAuth(t, e.srv, http.MethodPatch, "/api/v1/admin/business-types/masajes", `{"active":false}`, admin, http.StatusOK); !strings.Contains(got, `"active":false`) {
		t.Errorf("deactivate = %s", got)
	}
	c.callAuth(t, e.srv, http.MethodPatch, "/api/v1/admin/business-types/no-existe", `{"active":false}`, admin, http.StatusNotFound)
	c.callAuth(t, e.srv, http.MethodPatch, "/api/v1/admin/business-types/spa", `{"name":"Barbería"}`, admin, http.StatusConflict)
	if got := c.callAuth(t, e.srv, http.MethodGet, "/api/v1/admin/business-types", "", admin, http.StatusOK); strings.Count(got, `"key":`) != 11 || !strings.Contains(got, `"key":"masajes","name":"Masajes","sortOrder":80,"active":false,"clinical":null,"clinicalProfession":null`) {
		t.Errorf("admin list = %s", got)
	}
	if got := c.callAuth(t, e.srv, http.MethodGet, "/api/v1/business-types", "", "", http.StatusOK); strings.Count(got, `"key":`) != 10 || strings.Contains(got, "masajes") || !strings.Contains(got, "podologia") {
		t.Errorf("public list after the changes = %s", got)
	}

	// Booka Clinical by type (CL3): a type brings it with a suggested profession of its regime.
	for name, b := range map[string]string{
		"profession without a kind":   `{"key":"optometria","name":"Optometría","clinicalProfession":"OPTOMETRY"}`,
		"aesthetic with a health one": `{"key":"optometria","name":"Optometría","clinical":"AESTHETIC","clinicalProfession":"OPTOMETRY"}`,
		"health with aesthetics":      `{"key":"optometria","name":"Optometría","clinical":"HEALTH","clinicalProfession":"AESTHETICS"}`,
		"unknown profession":          `{"key":"optometria","name":"Optometría","clinical":"HEALTH","clinicalProfession":"WIZARD"}`,
	} {
		if got := c.callAuth(t, e.srv, http.MethodPost, "/api/v1/admin/business-types", b, admin, http.StatusBadRequest); name != "unknown profession" && !strings.Contains(got, "INVALID_CLINICAL") {
			t.Errorf("%s = %s", name, got)
		}
	}
	if got := c.callAuth(t, e.srv, http.MethodPost, "/api/v1/admin/business-types", `{"key":"optometria","name":"Optometría","clinical":"HEALTH","clinicalProfession":"OPTOMETRY"}`,
		admin, http.StatusCreated); !strings.Contains(got, `"clinical":"HEALTH","clinicalProfession":"OPTOMETRY"`) {
		t.Errorf("clinical type = %s", got)
	}
	if got := c.callAuth(t, e.srv, http.MethodPatch, "/api/v1/admin/business-types/optometria", `{"clinical":""}`, admin, http.StatusBadRequest); !strings.Contains(got, "INVALID_CLINICAL") {
		t.Errorf("kind cleared, profession kept = %s", got)
	}
	if got := c.callAuth(t, e.srv, http.MethodPatch, "/api/v1/admin/business-types/optometria", `{"clinical":"","clinicalProfession":""}`, admin, http.StatusOK); !strings.Contains(got, `"clinical":null,"clinicalProfession":null`) {
		t.Errorf("cleared = %s", got)
	}

	// The search filter: give the business something to book first (T5.7).
	base := "/api/v1/business/" + id
	idOf := func(s string) string { return regexp.MustCompile(`"id":"([^"]+)"`).FindStringSubmatch(s)[1] }
	pro := idOf(c.callAuth(t, e.srv, http.MethodPost, base+"/professionals", `{"email":"dueno@example.com","displayName":"Dueña"}`, owner, http.StatusCreated))
	svc := idOf(c.callAuth(t, e.srv, http.MethodPost, base+"/services", `{"name":"Manicure","durationMinutes":45,"priceMinor":3000000}`, owner, http.StatusCreated))
	c.callAuth(t, e.srv, http.MethodPut, base+"/professionals/"+pro+"/services", `{"serviceIds":["`+svc+`"]}`, owner, http.StatusOK)
	search := "/api/v1/businesses?cityId=" + cali + "&type="
	listed := func(typ string) bool {
		return strings.Contains(c.callAuth(t, e.srv, http.MethodGet, search+typ, "", "", http.StatusOK), slug)
	}
	if !listed("spa") || !listed("unas") || listed("barberia") || listed("panaderia") || !listed("") {
		t.Errorf("filter: spa %v, unas %v, barberia %v, unknown %v, none %v", listed("spa"), listed("unas"), listed("barberia"), listed("panaderia"), listed(""))
	}
	if got := c.callAuth(t, e.srv, http.MethodGet, "/api/v1/businesses?cityId="+cali+"&type=No%20Valido", "", "", http.StatusBadRequest); !strings.Contains(got, `"field":"type","message":"INVALID_TYPE"`) {
		t.Errorf("malformed type = %s", got)
	}
}
