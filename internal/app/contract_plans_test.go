package app

import (
	"context"
	"net/http"
	"regexp"
	"strings"
	"testing"

	"github.com/lhbotero1985/booking-platform-backend/internal/modules/geography/application/geotest"
)

// Plans (ADR-0023): the public list, one demo per account, the plan of a business set by the
// administrator, the professionals limit and the administration of plans.
func TestContractPlans(t *testing.T) {
	c := loadContract(t)
	e := newGeoServer(t)
	ownerTok := e.signIn(t, "dueno@example.com")
	userTok := e.signIn(t, "ana@example.com")
	e.signIn(t, "barbero1@example.com")
	e.signIn(t, "barbero2@example.com")
	adminTok := e.signIn(t, "admin@example.com")
	if err := e.identity.SetPlatformAdmin(context.Background(), "admin@example.com", true); err != nil {
		t.Fatal(err)
	}
	idIn := func(s string) string { return regexp.MustCompile(`"id":"([^"]+)"`).FindStringSubmatch(s)[1] }
	want := func(body string, parts ...string) {
		t.Helper()
		for _, p := range parts {
			if !strings.Contains(body, p) {
				t.Errorf("missing %s in %s", p, body)
			}
		}
	}

	// Public list, in order, with prices in minor units.
	plans := c.callAuth(t, e.srv, http.MethodGet, "/api/v1/plans", "", "", http.StatusOK)
	want(plans, `{"key":"solo","name":"Booka Solo","maxProfessionals":1,"monthlyPrice":2990000,"annualPrice":28704000,"currency":"COP",`+
		`"monthlyAppointments":null,"whatsappMessages":500,"assistantMessages":250,"poweredByBooka":false}`,
		`"key":"premium","name":"Booka Premium","maxProfessionals":null`,
		// Phase PG: Booka Gratis, first, at 0.
		`{"key":"gratis","name":"Booka Gratis","maxProfessionals":1,"monthlyPrice":0,"annualPrice":0,"currency":"COP",`+
			`"monthlyAppointments":50,"whatsappMessages":0,"assistantMessages":0,"poweredByBooka":true}`)
	if strings.Index(plans, `"gratis"`) > strings.Index(plans, `"solo"`) || strings.Index(plans, `"solo"`) > strings.Index(plans, `"premium"`) {
		t.Errorf("plans out of order: %s", plans)
	}

	// One demo per account: the second business starts on Booka Gratis (PG-B3), visible, 1 professional.
	cali := geotest.CaliID.String()
	own := `{"types":["barberia"],"name":"Barbería Uno","contactPhone":"3001234567","cityId":"` + cali + `","addressLine":"Calle 1"}`
	first := idIn(c.callAuth(t, e.srv, http.MethodPost, "/api/v1/businesses", own, ownerTok, http.StatusCreated))
	second := idIn(c.callAuth(t, e.srv, http.MethodPost, "/api/v1/businesses", strings.Replace(own, "Uno", "Dos", 1), ownerTok, http.StatusCreated))
	want(c.callAuth(t, e.srv, http.MethodGet, "/api/v1/business/"+first, "", ownerTok, http.StatusOK),
		`"status":"TRIALING"`, `"entitled":true`, `"plan":null`, `"maxProfessionals":5`)
	want(c.callAuth(t, e.srv, http.MethodGet, "/api/v1/business/"+second, "", ownerTok, http.StatusOK),
		`"status":"ACTIVE"`, `"trialEndsAt":null`, `"entitled":true`, `"plan":{"key":"gratis","name":"Booka Gratis"}`, `"maxProfessionals":1`)

	// The administrator sets Booka Solo: 1 professional.
	plansURL := "/api/v1/admin/businesses/" + first + "/subscription/plan"
	want(c.callAuth(t, e.srv, http.MethodPut, plansURL, `{"plan":"solo"}`, adminTok, http.StatusOK), `"plan":"solo"`, `"status":"TRIALING"`)
	want(c.callAuth(t, e.srv, http.MethodGet, "/api/v1/business/"+first, "", ownerTok, http.StatusOK),
		`"plan":{"key":"solo","name":"Booka Solo"}`, `"maxProfessionals":1`)
	profs := "/api/v1/business/" + first + "/professionals"
	p1 := idIn(c.callAuth(t, e.srv, http.MethodPost, profs, `{"email":"barbero1@example.com","displayName":"Barbero Uno"}`, ownerTok, http.StatusCreated))
	want(c.callAuth(t, e.srv, http.MethodPost, profs, `{"email":"barbero2@example.com","displayName":"Barbero Dos"}`, ownerTok, http.StatusConflict),
		`"PLAN_LIMIT_REACHED"`, "at most 1")

	// Pro: the second fits; back to Solo is refused while 2 are active.
	c.callAuth(t, e.srv, http.MethodPut, plansURL, `{"plan":"pro"}`, adminTok, http.StatusOK)
	c.callAuth(t, e.srv, http.MethodPost, profs, `{"email":"barbero2@example.com","displayName":"Barbero Dos"}`, ownerTok, http.StatusCreated)
	want(c.callAuth(t, e.srv, http.MethodPut, plansURL, `{"plan":"solo"}`, adminTok, http.StatusConflict), `"PLAN_TOO_SMALL"`)
	c.callAuth(t, e.srv, http.MethodPatch, profs+"/"+p1, `{"status":"INACTIVE"}`, ownerTok, http.StatusOK)
	c.callAuth(t, e.srv, http.MethodPut, plansURL, `{"plan":"solo"}`, adminTok, http.StatusOK)
	want(c.callAuth(t, e.srv, http.MethodPatch, profs+"/"+p1, `{"status":"ACTIVE"}`, ownerTok, http.StatusConflict), `"PLAN_LIMIT_REACHED"`)

	// Errors of the plan change.
	c.callAuth(t, e.srv, http.MethodPut, plansURL, `{"plan":""}`, adminTok, http.StatusBadRequest)
	c.callAuth(t, e.srv, http.MethodPut, plansURL, `{"plan":"gold"}`, adminTok, http.StatusNotFound)
	c.callAuth(t, e.srv, http.MethodPut, "/api/v1/admin/businesses/00000000-0000-0000-0000-000000000001/subscription/plan", `{"plan":"pro"}`, adminTok, http.StatusNotFound)
	c.callAuth(t, e.srv, http.MethodPut, plansURL, `{"plan":"pro"}`, ownerTok, http.StatusForbidden)
	c.callAuth(t, e.srv, http.MethodPut, plansURL, `{"plan":"pro"}`, "", http.StatusUnauthorized)
	want(c.callAuth(t, e.srv, http.MethodPut, plansURL, `{"plan":"gratis"}`, adminTok, http.StatusConflict), `"PLAN_NOT_PURCHASABLE"`)

	// Administration of plans.
	want(c.callAuth(t, e.srv, http.MethodGet, "/api/v1/admin/plans", "", adminTok, http.StatusOK), `"sortOrder":10`, `"active":true`)
	c.callAuth(t, e.srv, http.MethodGet, "/api/v1/admin/plans", "", userTok, http.StatusForbidden)
	c.callAuth(t, e.srv, http.MethodGet, "/api/v1/admin/plans", "", "", http.StatusUnauthorized)
	want(c.callAuth(t, e.srv, http.MethodPatch, "/api/v1/admin/plans/pro", `{"maxProfessionals":null,"monthlyPrice":6490000}`, adminTok, http.StatusOK),
		`"maxProfessionals":null`, `"monthlyPrice":6490000`)
	want(c.callAuth(t, e.srv, http.MethodPatch, "/api/v1/admin/plans/pro", `{"maxProfessionals":8}`, adminTok, http.StatusOK), `"maxProfessionals":8`)
	want(c.callAuth(t, e.srv, http.MethodPatch, "/api/v1/admin/plans/pro", `{"maxProfessionals":0,"annualPrice":-1}`, adminTok, http.StatusBadRequest),
		`"INVALID_MAX_PROFESSIONALS"`, `"INVALID_PRICE"`)
	want(c.callAuth(t, e.srv, http.MethodPatch, "/api/v1/admin/plans/pro", `{"annualPrice":0}`, adminTok, http.StatusBadRequest), `"INVALID_PRICE"`)
	c.callAuth(t, e.srv, http.MethodPatch, "/api/v1/admin/plans/pro", `{"maxProfessionals":"x"}`, adminTok, http.StatusBadRequest)
	// Phase PG: what the plan includes; the free plan keeps its prices at 0.
	want(c.callAuth(t, e.srv, http.MethodPatch, "/api/v1/admin/plans/pro",
		`{"monthlyAppointments":500,"whatsappMessages":900,"assistantMessages":1500,"poweredByBooka":true}`, adminTok, http.StatusOK),
		`"monthlyAppointments":500`, `"whatsappMessages":900`, `"assistantMessages":1500`, `"poweredByBooka":true`)
	want(c.callAuth(t, e.srv, http.MethodPatch, "/api/v1/admin/plans/pro", `{"monthlyAppointments":null}`, adminTok, http.StatusOK), `"monthlyAppointments":null`)
	want(c.callAuth(t, e.srv, http.MethodPatch, "/api/v1/admin/plans/pro", `{"monthlyAppointments":0,"whatsappMessages":-1,"assistantMessages":-1}`, adminTok, http.StatusBadRequest),
		`"INVALID_MONTHLY_APPOINTMENTS"`, `"INVALID_WHATSAPP_MESSAGES"`, `"INVALID_ASSISTANT_MESSAGES"`)
	c.callAuth(t, e.srv, http.MethodPatch, "/api/v1/admin/plans/pro", `{"monthlyAppointments":"x"}`, adminTok, http.StatusBadRequest)
	want(c.callAuth(t, e.srv, http.MethodPatch, "/api/v1/admin/plans/gratis", `{"monthlyPrice":1000000}`, adminTok, http.StatusBadRequest), `"INVALID_PRICE"`)
	want(c.callAuth(t, e.srv, http.MethodPatch, "/api/v1/admin/plans/gratis", `{"monthlyPrice":0,"monthlyAppointments":60}`, adminTok, http.StatusOK),
		`"monthlyPrice":0`, `"monthlyAppointments":60`)
	want(c.callAuth(t, e.srv, http.MethodPatch, "/api/v1/admin/plans/pro", `{"name":"Booka Solo"}`, adminTok, http.StatusConflict), `"ALREADY_EXISTS"`)
	c.callAuth(t, e.srv, http.MethodPatch, "/api/v1/admin/plans/gold", `{"active":false}`, adminTok, http.StatusNotFound)
	c.callAuth(t, e.srv, http.MethodPatch, "/api/v1/admin/plans/pro", `{"active":false}`, userTok, http.StatusForbidden)
	// An inactive plan leaves the public list and cannot be chosen.
	c.callAuth(t, e.srv, http.MethodPatch, "/api/v1/admin/plans/pro", `{"active":false}`, adminTok, http.StatusOK)
	if b := c.callAuth(t, e.srv, http.MethodGet, "/api/v1/plans", "", "", http.StatusOK); strings.Contains(b, `"pro"`) {
		t.Errorf("inactive plan listed: %s", b)
	}
	want(c.callAuth(t, e.srv, http.MethodPut, "/api/v1/admin/businesses/"+second+"/subscription/plan", `{"plan":"pro"}`, adminTok, http.StatusConflict), `"PLAN_INACTIVE"`)
}
