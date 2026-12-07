package app

import (
	"net/http"
	"regexp"
	"strings"
	"testing"

	"github.com/golang-jwt/jwt/v5"

	"github.com/lhbotero1985/booking-platform-backend/internal/modules/geography/application/geotest"
	"github.com/lhbotero1985/booking-platform-backend/internal/modules/identity/infrastructure/clinicaltoken"
)

// TestContractFrontDesk (CL5, ADR-0035): the owner adds reception and an assistant; they work on
// the whole agenda (book for anyone, reassign, customers, appointments to reassign) but configure
// nothing (statistics, reviews, members, professionals, schedules), are not professionals (not
// listed, outside the plan) and get a clinical token with their role.
func TestContractFrontDesk(t *testing.T) {
	c := loadContract(t)
	e := newGeoServer(t)
	owner := e.signIn(t, "dueno@example.com")
	desk := e.signIn(t, "recepcion@example.com")
	aide := e.signIn(t, "auxiliar@example.com")
	juanTok := e.signIn(t, "juan@example.com")
	idOf := func(s string) string { return regexp.MustCompile(`"id":"([^"]+)"`).FindStringSubmatch(s)[1] }
	biz := idOf(c.callAuth(t, e.srv, http.MethodPost, "/api/v1/businesses", `{"types":["estetica"],"name":"Centro Mostrador","contactPhone":"3001234567","cityId":"`+geotest.CaliID.String()+`","addressLine":"Calle 1"}`, owner, http.StatusCreated))
	base := "/api/v1/business/" + biz
	c.callAuth(t, e.srv, http.MethodPost, base+"/members", `{"email":"juan@example.com","role":"PROFESSIONAL"}`, owner, http.StatusCreated)
	c.callAuth(t, e.srv, http.MethodPost, base+"/members", `{"email":"recepcion@example.com","role":"RECEPTION"}`, owner, http.StatusCreated)
	c.callAuth(t, e.srv, http.MethodPost, base+"/members", `{"email":"auxiliar@example.com","role":"ASSISTANT"}`, owner, http.StatusCreated)
	c.callAuth(t, e.srv, http.MethodPost, base+"/members", `{"email":"otro@example.com","role":"MANAGER"}`, owner, http.StatusBadRequest)
	juan := idOf(c.callAuth(t, e.srv, http.MethodPost, base+"/professionals", `{"email":"juan@example.com","displayName":"Juan"}`, owner, http.StatusCreated))
	svc := idOf(c.callAuth(t, e.srv, http.MethodPost, base+"/services", `{"name":"Limpieza facial","durationMinutes":30,"priceMinor":8000000}`, owner, http.StatusCreated))
	c.callAuth(t, e.srv, http.MethodPut, base+"/professionals/"+juan+"/schedule", `{"days":[{"weekday":"TUESDAY","workingHours":[{"start":"09:00","end":"12:00"}]}]}`, owner, http.StatusOK)
	c.callAuth(t, e.srv, http.MethodPut, base+"/professionals/"+juan+"/services", `{"serviceIds":["`+svc+`"]}`, owner, http.StatusOK)
	key := func(k string) map[string]string { return map[string]string{"Idempotency-Key": k} }

	for _, tok := range []string{desk, aide} {
		// The whole agenda: book for a professional, see it, move it, the customers.
		appt := idOf(c.callWith(t, e.srv, http.MethodPost, base+"/appointments", `{"professionalId":"`+juan+`","serviceId":"`+svc+`","startAt":"2026-11-24T14:00:00Z","customer":{"fullName":"Laura","phone":"3115550303"}}`,
			tok, key("mostrador-"+tok[len(tok)-8:]), http.StatusCreated))
		if got := c.callAuth(t, e.srv, http.MethodGet, base+"/agenda?view=day&date=2026-11-24", "", tok, http.StatusOK); !strings.Contains(got, `"professionalName":"Juan"`) {
			t.Errorf("front desk agenda = %s", got)
		}
		c.callAuth(t, e.srv, http.MethodGet, base+"/appointments/"+appt, "", tok, http.StatusOK)
		c.callAuth(t, e.srv, http.MethodGet, base+"/customers", "", tok, http.StatusOK)
		c.callAuth(t, e.srv, http.MethodGet, base+"/appointments/to-reassign", "", tok, http.StatusOK)
		c.callAuth(t, e.srv, http.MethodPost, base+"/appointments/"+appt+"/cancel", `{"reason":"El cliente llamó"}`, tok, http.StatusOK)
		// Nothing to configure.
		c.callAuth(t, e.srv, http.MethodGet, base+"/stats", "", tok, http.StatusForbidden)
		c.callAuth(t, e.srv, http.MethodGet, base+"/reviews", "", tok, http.StatusForbidden)
		c.callAuth(t, e.srv, http.MethodGet, base+"/members", "", tok, http.StatusForbidden)
		c.callAuth(t, e.srv, http.MethodPost, base+"/professionals", `{"email":"juan@example.com","displayName":"Otro"}`, tok, http.StatusForbidden)
		c.callAuth(t, e.srv, http.MethodPut, base+"/professionals/"+juan+"/schedule", `{"days":[]}`, tok, http.StatusForbidden)
		c.callAuth(t, e.srv, http.MethodPost, base+"/services", `{"name":"Otro","durationMinutes":30,"priceMinor":1}`, tok, http.StatusForbidden)
	}
	// Not professionals: the list has Juan only.
	if got := c.callAuth(t, e.srv, http.MethodGet, base+"/professionals", "", owner, http.StatusOK); strings.Count(got, `"displayName"`) != 1 {
		t.Errorf("professionals = %s", got)
	}
	// Their memberships list their role (the spec lists the four) and Booka Clinical (PC-C3).
	for tok, role := range map[string]string{desk: "RECEPTION", aide: "ASSISTANT"} {
		if got := c.callAuth(t, e.srv, http.MethodGet, "/api/v1/me/memberships", "", tok, http.StatusOK); !strings.Contains(got, `"role":"`+role+`"`) ||
			!strings.Contains(got, `"clinical":{"status":"ACTIVE"}`) {
			t.Errorf("memberships of %s = %s", role, got)
		}
	}
	// Booka Clinical: a token with their role.
	for tok, role := range map[string]string{desk: "RECEPTION", aide: "ASSISTANT"} {
		got := c.callAuth(t, e.srv, http.MethodPost, base+"/clinical-token", "", tok, http.StatusOK)
		raw := regexp.MustCompile(`"token":"([^"]+)"`).FindStringSubmatch(got)[1]
		var claims clinicaltoken.Claims
		if _, _, err := jwt.NewParser().ParseUnverified(raw, &claims); err != nil || claims.Role != role || claims.UserName == "" ||
			claims.ClinicalKind != "AESTHETIC" {
			t.Errorf("clinical token of %s = %+v, %v", role, claims, err)
		}
	}

	// CL6: a pass to attend an appointment in Booka Clinical, for whoever may see it.
	appt := idOf(c.callWith(t, e.srv, http.MethodPost, base+"/appointments", `{"professionalId":"`+juan+`","serviceId":"`+svc+`","startAt":"2026-11-24T15:00:00Z","customer":{"fullName":"Marta Sintética","phone":"3115550404","email":"marta@example.com"}}`,
		owner, key("pase-0001"), http.StatusCreated))
	passPath := base + "/appointments/" + appt + "/clinical-pass"
	for _, tok := range []string{desk, aide, juanTok, owner} {
		got := c.callAuth(t, e.srv, http.MethodPost, passPath, "", tok, http.StatusOK)
		raw := regexp.MustCompile(`"pass":"([^"]+)"`).FindStringSubmatch(got)[1]
		var pc clinicaltoken.PassClaims
		if _, _, err := jwt.NewParser().ParseUnverified(raw, &pc); err != nil || pc.AppointmentID != appt || pc.BusinessID != biz ||
			pc.CustomerName != "Marta Sintética" || pc.CustomerPhone != "+573115550404" || pc.CustomerEmail != "marta@example.com" ||
			pc.CustomerID == "" || len(pc.Audience) != 1 || pc.Audience[0] != "booka-clinical-pass" {
			t.Errorf("pass claims = %+v, %v", pc, err)
		}
	}
	stranger := e.signIn(t, "extrano@example.com")
	c.callAuth(t, e.srv, http.MethodPost, passPath, "", stranger, http.StatusNotFound)

	// PC-C17: Marta's own account (the verified email the business registered) gets her customer
	// record in her patient token; another account, none.
	var martaCustomer string
	{
		got := c.callAuth(t, e.srv, http.MethodPost, passPath, "", owner, http.StatusOK)
		var pc clinicaltoken.PassClaims
		_, _, _ = jwt.NewParser().ParseUnverified(regexp.MustCompile(`"pass":"([^"]+)"`).FindStringSubmatch(got)[1], &pc)
		martaCustomer = pc.CustomerID
	}
	patientClaims := func(tok string) clinicaltoken.Claims {
		got := c.callAuth(t, e.srv, http.MethodPost, "/api/v1/me/clinical-token", "", tok, http.StatusOK)
		var cl clinicaltoken.Claims
		if _, _, err := jwt.NewParser().ParseUnverified(regexp.MustCompile(`"token":"([^"]+)"`).FindStringSubmatch(got)[1], &cl); err != nil {
			t.Fatal(err)
		}
		return cl
	}
	marta := e.signIn(t, "MARTA@example.com")
	if cl := patientClaims(marta); cl.Role != "PATIENT" || len(cl.PatientCustomers) != 1 || cl.PatientCustomers[0].BusinessID != biz ||
		cl.PatientCustomers[0].CustomerID != martaCustomer || martaCustomer == "" {
		t.Errorf("Marta's patient token = %+v (customer %s)", cl, martaCustomer)
	}
	if cl := patientClaims(stranger); len(cl.PatientCustomers) != 0 {
		t.Errorf("another account's patient token = %+v", cl.PatientCustomers)
	}
	c.callAuth(t, e.srv, http.MethodPost, base+"/appointments/01a20aae-0000-7000-8000-000000000000/clinical-pass", "", desk, http.StatusNotFound)
}
