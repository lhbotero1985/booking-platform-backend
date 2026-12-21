package app

import (
	"context"
	"net/http"
	"regexp"
	"strings"
	"testing"

	"github.com/google/uuid"
)

// TestContractProspecting (PR-4/PR-5, ADR-0045): the Admin's prospecting endpoints against
// api/openapi.yaml, with the synthetic places of Cali: only the platform administrator; a sweep
// finds and details them; the list hides the closed one and sorts by score; the card has the
// phone links; status, AI mark and notes; one sweep at a time.
func TestContractProspecting(t *testing.T) {
	c := loadContract(t)
	e := newGeoServer(t)
	someone := e.signIn(t, "dueno@example.com")
	admin := e.signIn(t, "admin@example.com")
	if err := e.identity.SetPlatformAdmin(context.Background(), "admin@example.com", true); err != nil {
		t.Fatal(err)
	}
	const base = "/api/v1/admin/prospects"

	// Only the platform administrator.
	for _, r := range [][2]string{{http.MethodGet, base}, {http.MethodGet, base + "/summary"}, {http.MethodGet, base + "/sweeps"}, {http.MethodPost, base + "/sweeps"}} {
		c.callAuth(t, e.srv, r[0], r[1], "", someone, http.StatusForbidden)
	}
	c.callAuth(t, e.srv, http.MethodGet, base, "", "", http.StatusUnauthorized)

	// Nothing yet.
	if got := c.callAuth(t, e.srv, http.MethodGet, base+"/summary", "", admin, http.StatusOK); !strings.Contains(got, `"configured":true`) ||
		!strings.Contains(got, `"cities":[{"key":"cali","name":"Cali"}]`) || !strings.Contains(got, `"lastSweep":null`) || !strings.Contains(got, `"budgetMicros":10000000`) {
		t.Errorf("empty summary = %s", got)
	}

	// A sweep: 202, a second one conflicts while it runs; the worker runs it.
	sweep := c.callAuth(t, e.srv, http.MethodPost, base+"/sweeps", "", admin, http.StatusAccepted)
	if !strings.Contains(sweep, `"status":"RUNNING"`) || !strings.Contains(sweep, `"trigger":"MANUAL"`) {
		t.Errorf("sweep = %s", sweep)
	}
	if got := c.callAuth(t, e.srv, http.MethodPost, base+"/sweeps", "", admin, http.StatusConflict); !strings.Contains(got, `"code":"SWEEP_RUNNING"`) {
		t.Errorf("second sweep = %s", got)
	}
	sweepID := uuid.MustParse(regexp.MustCompile(`"id":"([^"]+)"`).FindStringSubmatch(sweep)[1])
	if err := e.prospecting.RunSweep(context.Background(), sweepID); err != nil {
		t.Fatal(err)
	}
	if got := c.callAuth(t, e.srv, http.MethodGet, base+"/sweeps", "", admin, http.StatusOK); !strings.Contains(got, `"status":"DONE"`) ||
		!strings.Contains(got, `"newPlaces":9`) || !strings.Contains(got, `"detailed":9`) || !strings.Contains(got, `"pending":0`) {
		t.Errorf("sweeps = %s", got)
	}

	// The list: 8 open places (the closed spa is hidden), best first.
	list := c.callAuth(t, e.srv, http.MethodGet, base, "", admin, http.StatusOK)
	if !strings.Contains(list, `"total":8`) || strings.Contains(list, "Spa Cerrado") {
		t.Errorf("list = %s", list)
	}
	if i, j := strings.Index(list, "Uñas Divinas"), strings.Index(list, "Barber Club Pance"); i < 0 || j < 0 || i > j {
		t.Errorf("a competitor's user ranks above a salon without website: %s", list)
	}
	if got := c.callAuth(t, e.srv, http.MethodGet, base+"?noWebsite=true&withPhone=true&city=cali&category=nails&minScore=50&sort=reviews", "", admin, http.StatusOK); !strings.Contains(got, `"total":1`) ||
		!strings.Contains(got, `"name":"Uñas Divinas"`) || !strings.Contains(got, `"whatsappUrl":"https://wa.me/573005550906"`) ||
		!strings.Contains(got, `"telUrl":"tel:+573005550906"`) || !strings.Contains(got, `"scoreReasons":["NO_WEBSITE"`) {
		t.Errorf("filtered list = %s", got)
	}
	if got := c.callAuth(t, e.srv, http.MethodGet, base+"?q=sin+telefono", "", admin, http.StatusOK); !strings.Contains(got, `"total":0`) {
		t.Errorf("search = %s", got)
	}
	got := c.callAuth(t, e.srv, http.MethodGet, base+"?city=bogota&sort=x&limit=101", "", admin, http.StatusBadRequest)
	for _, want := range []string{`{"field":"city","message":"INVALID_CITY"}`, `{"field":"sort","message":"INVALID_SORT"}`, `{"field":"limit","message":"INVALID_NUMBER"}`} {
		if !strings.Contains(got, want) {
			t.Errorf("invalid filters: missing %s in %s", want, got)
		}
	}
	c.callAuth(t, e.srv, http.MethodGet, base+"?minRating=abc", "", admin, http.StatusBadRequest)

	// The card of the place without phone: no links.
	barrio := regexp.MustCompile(`"id":"([^"]+)","name":"La Barbería del Barrio"`).FindStringSubmatch(list)
	if barrio == nil {
		t.Fatalf("no barrio in %s", list)
	}
	card := c.callAuth(t, e.srv, http.MethodGet, base+"/"+barrio[1], "", admin, http.StatusOK)
	for _, want := range []string{`"phone":null`, `"telUrl":null`, `"whatsappUrl":null`, `"notes":[]`, `"refreshed":false`, `"NO_PHONE"`} {
		if !strings.Contains(card, want) {
			t.Errorf("card: missing %s in %s", want, card)
		}
	}
	c.callAuth(t, e.srv, http.MethodGet, base+"/"+uuid.NewString(), "", admin, http.StatusNotFound)
	c.callAuth(t, e.srv, http.MethodGet, base+"/not-a-uuid", "", admin, http.StatusNotFound)
	c.callAuth(t, e.srv, http.MethodGet, base+"/"+barrio[1], "", someone, http.StatusForbidden)

	// Status, AI mark and notes.
	if got := c.callAuth(t, e.srv, http.MethodPatch, base+"/"+barrio[1], `{"status":"CONTACTED","aiUse":"NO"}`, admin, http.StatusOK); !strings.Contains(got, `"status":"CONTACTED"`) || !strings.Contains(got, `"aiUse":"NO"`) {
		t.Errorf("patch = %s", got)
	}
	if got := c.callAuth(t, e.srv, http.MethodPatch, base+"/"+barrio[1], `{"status":"LATER"}`, admin, http.StatusBadRequest); !strings.Contains(got, `{"field":"status","message":"INVALID_STATUS"}`) {
		t.Errorf("bad status = %s", got)
	}
	c.callAuth(t, e.srv, http.MethodPatch, base+"/"+barrio[1], `{"status":"NEW","extra":1}`, admin, http.StatusBadRequest)
	if got := c.callAuth(t, e.srv, http.MethodPost, base+"/"+barrio[1]+"/notes", `{"body":"Llamar el lunes"}`, admin, http.StatusCreated); !strings.Contains(got, `"body":"Llamar el lunes"`) {
		t.Errorf("note = %s", got)
	}
	if got := c.callAuth(t, e.srv, http.MethodPost, base+"/"+barrio[1]+"/notes", `{"body":"  "}`, admin, http.StatusBadRequest); !strings.Contains(got, `{"field":"body","message":"REQUIRED"}`) {
		t.Errorf("empty note = %s", got)
	}
	c.callAuth(t, e.srv, http.MethodPost, base+"/"+uuid.NewString()+"/notes", `{"body":"x"}`, admin, http.StatusNotFound)
	if got := c.callAuth(t, e.srv, http.MethodGet, base+"/"+barrio[1], "", admin, http.StatusOK); !strings.Contains(got, `"body":"Llamar el lunes"`) {
		t.Errorf("card with note = %s", got)
	}
	if got := c.callAuth(t, e.srv, http.MethodGet, base+"?status=CONTACTED", "", admin, http.StatusOK); !strings.Contains(got, `"total":1`) {
		t.Errorf("contacted = %s", got)
	}

	// The figures.
	sum := c.callAuth(t, e.srv, http.MethodGet, base+"/summary", "", admin, http.StatusOK)
	for _, want := range []string{`"total":8`, `"closed":1`, `"pending":0`, `"monthDetailCalls":9`, `"monthCostMicros":0`, `{"key":"CONTACTED","count":1}`, `{"key":"cali","count":8}`} {
		if !strings.Contains(sum, want) {
			t.Errorf("summary: missing %s in %s", want, sum)
		}
	}
	// Audited: the sweep, two card openings, the change and the note.
	actions := map[string]int{}
	for _, a := range e.prospects.Audits {
		actions[a.Action]++
	}
	if actions["admin.prospect_sweep_started"] != 1 || actions["admin.prospect_viewed"] != 2 || actions["admin.prospect_updated"] != 1 || actions["admin.prospect_note_added"] != 1 {
		t.Errorf("audits %v", actions)
	}
}
