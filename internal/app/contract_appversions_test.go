package app

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/pb33f/libopenapi-validator/schema_validation"
)

// validateSchema validates body against a named schema of the contract (for responses that are
// not listed per operation, like the 426 of the app versions gate).
func (c contract) validateSchema(t *testing.T, name string, body []byte) []string {
	t.Helper()
	model, err := c.doc.BuildV3Model()
	if err != nil {
		t.Fatal(err)
	}
	proxy := model.Model.Components.Schemas.GetOrZero(name)
	if proxy == nil {
		t.Fatalf("schema %s not in the contract", name)
	}
	ok, errs := schema_validation.NewSchemaValidator().ValidateSchemaBytes(proxy.Schema(), body)
	if ok {
		return nil
	}
	var msgs []string
	for _, e := range errs {
		msgs = append(msgs, e.Message+": "+e.Reason)
	}
	return msgs
}

type appResponse struct {
	status int
	header http.Header
	body   []byte
}

// asApp performs a GET as a mobile app (the three G-17 headers; empty values are not sent).
func asApp(t *testing.T, e geoEnv, path, name, platform, version string) appResponse {
	t.Helper()
	req, err := http.NewRequestWithContext(t.Context(), http.MethodGet, e.srv.URL+path, nil)
	if err != nil {
		t.Fatal(err)
	}
	for h, v := range map[string]string{"X-App-Name": name, "X-App-Platform": platform, "X-App-Version": version} {
		if v != "" {
			req.Header.Set(h, v)
		}
	}
	resp, err := e.srv.Client().Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	b, _ := io.ReadAll(resp.Body)
	return appResponse{status: resp.StatusCode, header: resp.Header, body: b}
}

const contractPlayURL = "https://play.google.com/store/apps/details?id=com.booka.customer"

func TestContractAppVersionsEndpoints(t *testing.T) {
	c := loadContract(t)
	e := newGeoServer(t)
	userTok := e.signIn(t, "ana@example.com")
	adminTok := e.signIn(t, "admin@example.com")
	if err := e.identity.SetPlatformAdmin(context.Background(), "admin@example.com", true); err != nil {
		t.Fatal(err)
	}

	// Public lookup without a policy: null versions.
	body := c.callAuth(t, e.srv, http.MethodGet, "/api/v1/app-versions?app=customer&platform=android", "", "", http.StatusOK)
	if !strings.Contains(body, `"minVersion":null`) || !strings.Contains(body, `"status":null`) {
		t.Errorf("lookup = %s", body)
	}
	body = c.callAuth(t, e.srv, http.MethodGet, "/api/v1/app-versions?app=web&platform=ios&version=1.2", "", "", http.StatusBadRequest)
	if !strings.Contains(body, "INVALID_APP") || !strings.Contains(body, "INVALID_APP_VERSION") {
		t.Errorf("invalid lookup = %s", body)
	}

	// Only the administrator.
	c.callAuth(t, e.srv, http.MethodGet, "/api/v1/admin/app-versions", "", "", http.StatusUnauthorized)
	c.callAuth(t, e.srv, http.MethodGet, "/api/v1/admin/app-versions", "", userTok, http.StatusForbidden)
	release := `{"latestVersion":"1.4.0","storeUrl":"` + contractPlayURL + `"}`
	c.callAuth(t, e.srv, http.MethodPut, "/api/v1/admin/app-versions/customer/android", release, userTok, http.StatusForbidden)

	// Register a mandatory release.
	body = c.callAuth(t, e.srv, http.MethodPut, "/api/v1/admin/app-versions/customer/android", release, adminTok, http.StatusOK)
	if !strings.Contains(body, `"minVersion":"1.4.0"`) || !strings.Contains(body, `"latestVersion":"1.4.0"`) {
		t.Errorf("set = %s", body)
	}
	body = c.callAuth(t, e.srv, http.MethodGet, "/api/v1/admin/app-versions", "", adminTok, http.StatusOK)
	if !strings.Contains(body, `"app":"customer","platform":"android"`) {
		t.Errorf("admin list = %s", body)
	}
	body = c.callAuth(t, e.srv, http.MethodPut, "/api/v1/admin/app-versions/customer/android", `{"latestVersion":"1.4","storeUrl":"https://apps.apple.com/x"}`, adminTok, http.StatusBadRequest)
	if !strings.Contains(body, `"field":"latestVersion"`) || !strings.Contains(body, `"field":"storeUrl"`) {
		t.Errorf("invalid set = %s", body)
	}
	c.callAuth(t, e.srv, http.MethodPut, "/api/v1/admin/app-versions/admin/android", release, adminTok, http.StatusNotFound)
	body = c.callAuth(t, e.srv, http.MethodPut, "/api/v1/admin/app-versions/customer/android", `{"latestVersion":"1.3.0","storeUrl":"`+contractPlayURL+`"}`, adminTok, http.StatusConflict)
	if !strings.Contains(body, "VERSION_DOWNGRADE") {
		t.Errorf("downgrade = %s", body)
	}
	if body := c.callAuth(t, e.srv, http.MethodGet, "/api/v1/app-versions?app=customer&platform=android&version=1.3.9", "", "", http.StatusOK); !strings.Contains(body, `"status":"UPDATE_REQUIRED"`) {
		t.Errorf("lookup = %s", body)
	}

	// The gate: an outdated app gets 426 on any operation.
	r := asApp(t, e, "/api/v1/countries", "customer", "android", "1.3.9")
	if r.status != http.StatusUpgradeRequired || r.header.Get("Content-Type") != "application/problem+json" {
		t.Fatalf("outdated app: %d %s %s", r.status, r.header.Get("Content-Type"), r.body)
	}
	if errs := c.validateSchema(t, "UpgradeRequiredProblem", r.body); len(errs) > 0 {
		t.Errorf("426 body %s does not conform: %v", r.body, errs)
	}
	if errs := c.validateSchema(t, "UpgradeRequiredProblem", []byte(`{"type":"about:blank","title":"x","status":426,"code":"UPGRADE_REQUIRED"}`)); len(errs) == 0 {
		t.Error("a 426 without storeUrl passes the schema: the check is meaningless")
	}
	var p struct{ Code, StoreURL, MinVersion string }
	if err := json.Unmarshal(r.body, &p); err != nil || p.Code != "UPGRADE_REQUIRED" || p.StoreURL != contractPlayURL || p.MinVersion != "1.4.0" {
		t.Errorf("426 = %s", r.body)
	}
	// Up to date, without headers, another platform, or an exempt path: not blocked.
	for _, tc := range []struct{ path, name, platform, version string }{
		{"/api/v1/countries", "customer", "android", "1.4.0"},
		{"/api/v1/countries", "", "", ""},
		{"/api/v1/countries", "customer", "ios", "1.0.0"},
		{"/healthz", "customer", "android", "1.0.0"},
		{"/api/v1/app-versions?app=customer&platform=android&version=1.0.0", "customer", "android", "1.0.0"},
	} {
		if r := asApp(t, e, tc.path, tc.name, tc.platform, tc.version); r.status != http.StatusOK {
			t.Errorf("%+v: %d %s", tc, r.status, r.body)
		}
	}
	// Headers present but invalid: 400 naming them.
	r = asApp(t, e, "/api/v1/countries", "customer", "", "v1")
	if r.status != http.StatusBadRequest || !strings.Contains(string(r.body), `"field":"X-App-Version"`) || !strings.Contains(string(r.body), `"field":"X-App-Platform"`) {
		t.Errorf("invalid headers: %d %s", r.status, r.body)
	}
	if errs := c.validateProblem(t, r.body); len(errs) > 0 {
		t.Errorf("400 body is not a Problem: %v", errs)
	}
	if n := len(e.versions.Audit); n != 1 {
		t.Errorf("audit entries = %d, want 1", n)
	}
}
