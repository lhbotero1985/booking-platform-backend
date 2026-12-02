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

	"github.com/golang-jwt/jwt/v5"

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
	if claims.BusinessID != bizID || claims.Role != "OWNER" || claims.Subject == "" || claims.SessionID == "" {
		t.Errorf("claims = %+v", claims)
	}
	if d := claims.ExpiresAt.Sub(claims.IssuedAt.Time); d.Minutes() != 5 {
		t.Errorf("ttl = %v", d)
	}

	// Not a member: the business does not exist for the caller (also for PLATFORM_ADMIN).
	c.callAuth(t, e.srv, http.MethodPost, path, "", stranger, http.StatusNotFound)
	c.callAuth(t, e.srv, http.MethodPost, path, "", admin, http.StatusNotFound)
	c.callAuth(t, e.srv, http.MethodPost, "/api/v1/business/not-a-uuid/clinical-token", "", owner, http.StatusNotFound)
	c.callAuth(t, e.srv, http.MethodPost, path, "", "", http.StatusUnauthorized)

	if !strings.Contains(strings.Join(e.users.AuditActions(), " "), "clinical.token_issued:SUCCESS") ||
		!strings.Contains(strings.Join(e.users.AuditActions(), " "), "clinical.token_issued:DENIED") {
		t.Errorf("audit = %v", e.users.AuditActions())
	}
}
