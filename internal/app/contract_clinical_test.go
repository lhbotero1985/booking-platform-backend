package app

import (
	"context"
	"crypto/ed25519"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"github.com/google/uuid"

	"github.com/lhbotero1985/booking-platform-backend/internal/modules/geography/application/geotest"
	"github.com/lhbotero1985/booking-platform-backend/internal/modules/identity/infrastructure/clinicaltoken"
)

// TestContractClinicalToken (C1.1, ADR-0034): a member of the business gets a token that the
// published JWKS verifies, scoped to that business; another business, a customer and the
// platform administrator get 404; every response against the document.
func TestContractClinicalToken(t *testing.T) {
	c := loadContract(t)
	e := newGeoServer(t)
	owner := e.signIn(t, "dueno@example.com")
	stranger := e.signIn(t, "otro@example.com")
	admin := e.signIn(t, "admin@example.com")
	if err := e.identity.SetPlatformAdmin(context.Background(), "admin@example.com", true); err != nil {
		t.Fatal(err)
	}
	created := c.callAuth(t, e.srv, http.MethodPost, "/api/v1/businesses",
		`{"name":"Consultorio Uno","contactPhone":"3001234567","cityId":"`+geotest.CaliID.String()+`","addressLine":"Calle 1","types":["spa"]}`,
		owner, http.StatusCreated)
	bizID := regexp.MustCompile(`"id":"([^"]+)"`).FindStringSubmatch(created)[1]
	path := "/api/v1/business/" + bizID + "/clinical-token"

	// C1.5: no token until the platform administrator turns Booka Clínica on.
	if got := c.callAuth(t, e.srv, http.MethodPost, path, "", owner, http.StatusForbidden); !strings.Contains(got, "CLINICAL_NOT_CONTRACTED") {
		t.Fatalf("not contracted = %s", got)
	}
	product := "/api/v1/admin/businesses/" + bizID + "/clinical-product"
	c.callAuth(t, e.srv, http.MethodGet, product, "", admin, http.StatusNotFound)
	endsAt := func(d time.Duration) string {
		return `{"endsAt":"` + e.clock.Now().Add(d).UTC().Format(time.RFC3339) + `"}`
	}
	if got := c.callAuth(t, e.srv, http.MethodPut, product, endsAt(30*24*time.Hour), admin, http.StatusOK); !strings.Contains(got, `"status":"ACTIVE"`) {
		t.Fatalf("activate = %s", got)
	}
	c.callAuth(t, e.srv, http.MethodGet, product, "", admin, http.StatusOK)
	c.callAuth(t, e.srv, http.MethodPut, product, endsAt(30*24*time.Hour), owner, http.StatusForbidden)
	c.callAuth(t, e.srv, http.MethodPut, product, endsAt(400*24*time.Hour), admin, http.StatusBadRequest)
	c.callAuth(t, e.srv, http.MethodPut, product, `{}`, admin, http.StatusBadRequest)
	c.callAuth(t, e.srv, http.MethodPut, "/api/v1/admin/businesses/"+uuid.NewString()+"/clinical-product", endsAt(time.Hour), admin, http.StatusNotFound)

	got := c.callAuth(t, e.srv, http.MethodPost, path, "", owner, http.StatusOK)
	var resp struct {
		Token     string `json:"token"`
		TokenType string `json:"tokenType"`
	}
	if err := json.Unmarshal([]byte(got), &resp); err != nil || resp.TokenType != "Bearer" || resp.Token == "" {
		t.Fatalf("response = %s, %v", got, err)
	}

	// Verify with the published key, exactly as the clinical backend does.
	jwks := c.callAuth(t, e.srv, http.MethodGet, "/.well-known/jwks.json", "", "", http.StatusOK)
	var set struct {
		Keys []struct {
			Kid string `json:"kid"`
			X   string `json:"x"`
		} `json:"keys"`
	}
	if err := json.Unmarshal([]byte(jwks), &set); err != nil || len(set.Keys) != 1 || strings.Contains(jwks, `"d"`) {
		t.Fatalf("jwks = %s, %v", jwks, err)
	}
	x, err := base64.RawURLEncoding.DecodeString(set.Keys[0].X)
	if err != nil {
		t.Fatal(err)
	}
	var claims clinicaltoken.Claims
	if _, err := jwt.ParseWithClaims(resp.Token, &claims, func(tok *jwt.Token) (any, error) {
		if tok.Header["kid"] != set.Keys[0].Kid {
			t.Errorf("kid = %v, want %s", tok.Header["kid"], set.Keys[0].Kid)
		}
		return ed25519.PublicKey(x), nil
	}, jwt.WithValidMethods([]string{"EdDSA"}), jwt.WithAudience("booka-clinical"), jwt.WithExpirationRequired(),
		jwt.WithTimeFunc(e.clock.Now)); err != nil { // the server runs on a fixed clock
		t.Fatalf("token does not verify: %v", err)
	}
	if claims.BusinessID != bizID || claims.Role != "OWNER" || claims.Subject == "" || claims.SessionID == "" || claims.ClinicalStatus != "ACTIVE" ||
		claims.ClinicalKind != "" || claims.BusinessName != "" || claims.SuggestedProfession != "" { // a spa: no clinical type (CL4)
		t.Errorf("claims = %+v", claims)
	}
	if d := claims.ExpiresAt.Sub(claims.IssuedAt.Time); d.Minutes() != 5 {
		t.Errorf("ttl = %v", d)
	}

	// Ended (end moved to now): still a token, READ_ONLY; the records stay.
	if got := c.callAuth(t, e.srv, http.MethodPut, product, endsAt(0), admin, http.StatusOK); !strings.Contains(got, `"status":"READ_ONLY"`) {
		t.Fatalf("end = %s", got)
	}
	got = c.callAuth(t, e.srv, http.MethodPost, path, "", owner, http.StatusOK)
	_ = json.Unmarshal([]byte(got), &resp)
	var ro clinicaltoken.Claims
	if _, _, err := jwt.NewParser().ParseUnverified(resp.Token, &ro); err != nil || ro.ClinicalStatus != "READ_ONLY" {
		t.Fatalf("read-only claims = %+v, %v", ro, err)
	}

	// CL3: a business of a clinical type has Booka Clinical with its demo, without the administrator;
	// it is stored (retained) at its first token only.
	owner2 := e.signIn(t, "estetica@example.com")
	created2 := c.callAuth(t, e.srv, http.MethodPost, "/api/v1/businesses",
		`{"name":"Centro Estético","contactPhone":"3001234567","cityId":"`+geotest.CaliID.String()+`","addressLine":"Calle 2","types":["estetica"]}`,
		owner2, http.StatusCreated)
	biz2 := regexp.MustCompile(`"id":"([^"]+)"`).FindStringSubmatch(created2)[1]
	product2 := "/api/v1/admin/businesses/" + biz2 + "/clinical-product"
	if got := c.callAuth(t, e.srv, http.MethodGet, product2, "", admin, http.StatusOK); !strings.Contains(got, `"status":"ACTIVE","included":true,"since":null,"endsAt":null`) {
		t.Errorf("included before its use = %s", got)
	}
	// PC-C3: the selector shows Booka Clinical, and listing is not its first use.
	if got := c.callAuth(t, e.srv, http.MethodGet, "/api/v1/me/memberships", "", owner2, http.StatusOK); !strings.Contains(got, `"clinical":{"status":"ACTIVE"}`) {
		t.Errorf("memberships of a clinical business = %s", got)
	}
	if got := c.callAuth(t, e.srv, http.MethodGet, product2, "", admin, http.StatusOK); !strings.Contains(got, `"since":null`) {
		t.Errorf("listing used the product = %s", got)
	}
	if got := c.callAuth(t, e.srv, http.MethodGet, "/api/v1/me/memberships", "", stranger, http.StatusOK); strings.Contains(got, `"clinical":{`) {
		t.Errorf("memberships without Booka Clinical = %s", got)
	}
	got = c.callAuth(t, e.srv, http.MethodPost, "/api/v1/business/"+biz2+"/clinical-token", "", owner2, http.StatusOK)
	_ = json.Unmarshal([]byte(got), &resp)
	var inc clinicaltoken.Claims
	if _, _, err := jwt.NewParser().ParseUnverified(resp.Token, &inc); err != nil || inc.ClinicalStatus != "ACTIVE" || inc.BusinessID != biz2 ||
		inc.ClinicalKind != "AESTHETIC" || inc.BusinessName != "Centro Estético" || inc.SuggestedProfession != "AESTHETICS" { // CL4
		t.Fatalf("included claims = %+v, %v", inc, err)
	}
	if got := c.callAuth(t, e.srv, http.MethodGet, product2, "", admin, http.StatusOK); !strings.Contains(got, `"included":true`) || strings.Contains(got, `"since":null`) {
		t.Errorf("after its first use = %s", got)
	}
	// PC-C16: the administrator ends its demo now; Booka Clinical included becomes READ_ONLY at once.
	endTrial := "/api/v1/admin/businesses/" + biz2 + "/subscription/end-trial"
	c.callAuth(t, e.srv, http.MethodPost, endTrial, "", owner2, http.StatusForbidden)
	if got := c.callAuth(t, e.srv, http.MethodPost, endTrial, "", admin, http.StatusOK); !strings.Contains(got, `"status":"TRIALING"`) {
		t.Errorf("end trial = %s", got)
	}
	c.callAuth(t, e.srv, http.MethodPost, endTrial, "", admin, http.StatusConflict)
	c.callAuth(t, e.srv, http.MethodPost, "/api/v1/admin/businesses/"+uuid.NewString()+"/subscription/end-trial", "", admin, http.StatusNotFound)
	if got := c.callAuth(t, e.srv, http.MethodGet, product2, "", admin, http.StatusOK); !strings.Contains(got, `"status":"READ_ONLY"`) {
		t.Errorf("included after the demo = %s", got)
	}
	got = c.callAuth(t, e.srv, http.MethodPost, "/api/v1/business/"+biz2+"/clinical-token", "", owner2, http.StatusOK)
	_ = json.Unmarshal([]byte(got), &resp)
	var ended clinicaltoken.Claims
	if _, _, err := jwt.NewParser().ParseUnverified(resp.Token, &ended); err != nil || ended.ClinicalStatus != "READ_ONLY" {
		t.Errorf("claims after the demo = %+v, %v", ended, err)
	}
	c.callAuth(t, e.srv, http.MethodPost, "/api/v1/admin/businesses/"+biz2+"/subscription/extend-trial", `{"days":3}`, admin, http.StatusOK)

	// Not a member: the business does not exist for the caller (also for PLATFORM_ADMIN).
	c.callAuth(t, e.srv, http.MethodPost, path, "", stranger, http.StatusNotFound)
	c.callAuth(t, e.srv, http.MethodPost, path, "", admin, http.StatusNotFound)
	c.callAuth(t, e.srv, http.MethodPost, "/api/v1/business/not-a-uuid/clinical-token", "", owner, http.StatusNotFound)
	c.callAuth(t, e.srv, http.MethodPost, path, "", "", http.StatusUnauthorized)

	// C3B.2: the platform administrator gets a platform token (no business); nobody else does.
	got = c.callAuth(t, e.srv, http.MethodPost, "/api/v1/platform/clinical-token", "", admin, http.StatusOK)
	_ = json.Unmarshal([]byte(got), &resp)
	var pa clinicaltoken.Claims
	if _, err := jwt.ParseWithClaims(resp.Token, &pa, func(*jwt.Token) (any, error) { return ed25519.PublicKey(x), nil },
		jwt.WithValidMethods([]string{"EdDSA"}), jwt.WithAudience("booka-clinical"), jwt.WithTimeFunc(e.clock.Now)); err != nil {
		t.Fatalf("platform token does not verify: %v", err)
	}
	if pa.Role != "PLATFORM_ADMIN" || pa.BusinessID != "" || pa.ClinicalStatus != "" || pa.Subject == "" {
		t.Errorf("platform claims = %+v", pa)
	}
	if parts := strings.Split(resp.Token, "."); len(parts) == 3 {
		payload, _ := base64.RawURLEncoding.DecodeString(parts[1])
		if strings.Contains(string(payload), `"bid"`) || strings.Contains(string(payload), `"cst"`) {
			t.Errorf("platform payload = %s", payload)
		}
	}
	c.callAuth(t, e.srv, http.MethodPost, "/api/v1/platform/clinical-token", "", owner, http.StatusForbidden)
	c.callAuth(t, e.srv, http.MethodPost, "/api/v1/platform/clinical-token", "", "", http.StatusUnauthorized)

	// Clinical C6.1: any account gets a patient token (no business); which records it opens is
	// Booka Clínica's decision (links redeemed with a provider's code).
	got = c.callAuth(t, e.srv, http.MethodPost, "/api/v1/me/clinical-token", "", owner, http.StatusOK)
	_ = json.Unmarshal([]byte(got), &resp)
	var pt clinicaltoken.Claims
	if _, err := jwt.ParseWithClaims(resp.Token, &pt, func(*jwt.Token) (any, error) { return ed25519.PublicKey(x), nil },
		jwt.WithValidMethods([]string{"EdDSA"}), jwt.WithAudience("booka-clinical"), jwt.WithTimeFunc(e.clock.Now)); err != nil {
		t.Fatalf("patient token does not verify: %v", err)
	}
	if pt.Role != "PATIENT" || pt.BusinessID != "" || pt.ClinicalStatus != "" || pt.Subject == "" {
		t.Errorf("patient claims = %+v", pt)
	}
	c.callAuth(t, e.srv, http.MethodPost, "/api/v1/me/clinical-token", "", "", http.StatusUnauthorized)

	if !strings.Contains(strings.Join(e.users.AuditActions(), " "), "clinical.token_issued:SUCCESS") ||
		!strings.Contains(strings.Join(e.users.AuditActions(), " "), "clinical.token_issued:DENIED") {
		t.Errorf("audit = %v", e.users.AuditActions())
	}
}
