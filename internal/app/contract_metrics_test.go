package app

import (
	"context"
	"net/http"
	"strings"
	"testing"

	"github.com/lhbotero1985/booking-platform-backend/internal/modules/geography/application/geotest"
	subapp "github.com/lhbotero1985/booking-platform-backend/internal/modules/subscriptions/application"
	"github.com/lhbotero1985/booking-platform-backend/internal/modules/subscriptions/application/subtest"
	subdomain "github.com/lhbotero1985/booking-platform-backend/internal/modules/subscriptions/domain"
)

// The administrator's metrics (ADR-0027): every endpoint answers its schema, only to
// PLATFORM_ADMIN, with the range validated (the SQL of the aggregates is tested on PostgreSQL).
func TestContractMetrics(t *testing.T) {
	c := loadContract(t)
	e := newGeoServer(t)
	ownerTok := e.signIn(t, "dueno@example.com")
	adminTok := e.signIn(t, "admin@example.com")
	if err := e.identity.SetPlatformAdmin(context.Background(), "admin@example.com", true); err != nil {
		t.Fatal(err)
	}
	want := func(body string, parts ...string) {
		t.Helper()
		for _, p := range parts {
			if !strings.Contains(body, p) {
				t.Errorf("missing %s in %s", p, body)
			}
		}
	}
	cali := geotest.CaliID.String()
	c.callAuth(t, e.srv, http.MethodPost, "/api/v1/businesses",
		`{"types":["barberia","unas"],"name":"Barbería Métrica","contactPhone":"3001234567","cityId":"`+cali+`","addressLine":"Calle 1"}`, ownerTok, http.StatusCreated)
	approved := subdomain.PaymentApproved
	e.subs.Metrics = subtest.Metrics{
		Ledger: []subapp.LedgerRow{
			{Period: "2026-11-02", Currency: "COP", Kind: subdomain.KindSubscribe, Status: approved, Payments: 1, Amount: 5_990_000},
			{Period: "2026-11-03", Currency: "COP", Kind: subdomain.KindRenewal, Status: subdomain.PaymentDeclined, Payments: 1, Amount: 5_990_000},
		},
		ByPlan:  []subapp.PlanRevenueRow{{Currency: "COP", PlanKey: "pro", Period: subdomain.PeriodMonthly, Payments: 1, Amount: 5_990_000}},
		Changes: []subapp.StatusChangeRow{{Period: "2026-11-02", From: "", To: "TRIALING", Changes: 2}, {Period: "2026-11-03", From: "ACTIVE", To: "EXPIRED", Changes: 1}},
		Firsts:  []subapp.CountRow{{Period: "2026-11-02", Count: 1}},
		Cohorts: []subapp.CohortRow{{Period: "2026-11-02", Trials: 2, Converted: 1}},
		Paying:  4,
	}
	q := "?from=2026-11-01&to=2026-11-03"

	want(c.callAuth(t, e.srv, http.MethodGet, "/api/v1/admin/metrics/subscriptions", "", adminTok, http.StatusOK),
		`"total":1`, `"TRIALING":1`, `"PAST_DUE":0`, `"trialsEndingSoon":1`, `"currency":"COP"`, `"mrrMinor":0`, `"plan":"solo"`)
	want(c.callAuth(t, e.srv, http.MethodGet, "/api/v1/admin/metrics/revenue"+q, "", adminTok, http.StatusOK),
		`"timeZone":"America/Bogota"`, `"groupBy":"day"`, `"revenueMinor":5990000`, `"failedPayments":1`, `"renewalFailurePercent":100`,
		`"period":"2026-11-01"`, `"name":"Booka Pro"`, `"billingPeriod":"MONTHLY"`)
	want(c.callAuth(t, e.srv, http.MethodGet, "/api/v1/admin/metrics/growth"+q+"&groupBy=month&tz=UTC", "", adminTok, http.StatusOK),
		`"timeZone":"UTC"`, `"period":"2026-11"`, `"newTrials":2`, `"churned":1`, `"payingAtStart":4`, `"churnPercent":25`, `"trialConversionPercent":50`)
	want(c.callAuth(t, e.srv, http.MethodGet, "/api/v1/admin/metrics/businesses", "", adminTok, http.StatusOK),
		`"total":1`, `"ACTIVE":1`, `"SUSPENDED":0`, `"key":"barberia"`, `"cityId":"`+cali+`"`, `"countryCode":"CO"`)
	want(c.callAuth(t, e.srv, http.MethodGet, "/api/v1/admin/metrics/activity"+q, "", adminTok, http.StatusOK),
		`"appointments":0`, `"averageBusinessRating":null`, `"topBusinesses":[]`, `"owners":`, `"withoutBusiness":`)
	want(c.callAuth(t, e.srv, http.MethodGet, "/api/v1/admin/metrics/notifications"+q, "", adminTok, http.StatusOK),
		`"channel":"WHATSAPP"`, `"channel":"EMAIL"`, `"channel":"PUSH"`, `"period":"2026-11-03"`)

	for _, path := range []string{"revenue", "growth", "activity", "notifications"} {
		url := "/api/v1/admin/metrics/" + path
		want(c.callAuth(t, e.srv, http.MethodGet, url+"?from=2026-11-03&to=2026-11-01", "", adminTok, http.StatusBadRequest), `"INVALID_RANGE"`)
		want(c.callAuth(t, e.srv, http.MethodGet, url+"?from=2026-01-01&to=2027-06-01", "", adminTok, http.StatusBadRequest), `"INVALID_RANGE"`)
		want(c.callAuth(t, e.srv, http.MethodGet, url+"?from=ayer&to=2026-11-01&groupBy=week&tz=Mars/Base", "", adminTok, http.StatusBadRequest),
			`"field":"from"`, `"field":"groupBy","message":"INVALID_GROUP_BY"`, `"field":"tz","message":"INVALID_TIME_ZONE"`)
		c.callAuth(t, e.srv, http.MethodGet, url+q, "", ownerTok, http.StatusForbidden)
		c.callAuth(t, e.srv, http.MethodGet, url+q, "", "", http.StatusUnauthorized)
	}
	for _, path := range []string{"subscriptions", "businesses"} {
		c.callAuth(t, e.srv, http.MethodGet, "/api/v1/admin/metrics/"+path, "", ownerTok, http.StatusForbidden)
		c.callAuth(t, e.srv, http.MethodGet, "/api/v1/admin/metrics/"+path, "", "", http.StatusUnauthorized)
	}
}
