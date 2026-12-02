package security_test

// G-17 security checks for the app versions module: PLATFORM_ADMIN-only changes (audited when
// denied), no mass assignment, and a gate that a client cannot talk its way around.

import (
	"context"
	"net/http"
	"strings"
	"testing"

	"github.com/lhbotero1985/booking-platform-backend/internal/modules/identity/application"
)

const suitePlayURL = "https://play.google.com/store/apps/details?id=com.booka.customer"

// appVersionsAdminRoutes are the PLATFORM_ADMIN endpoints of the app versions module (G-17).
var appVersionsAdminRoutes = []struct{ method, path, body string }{
	{http.MethodGet, "/api/v1/admin/app-versions", ""},
	{http.MethodPut, "/api/v1/admin/app-versions/customer/android", `{"latestVersion":"99.0.0","storeUrl":"` + suitePlayURL + `"}`},
}

// TestAppVersionsRequirePlatformAdmin: a verified non-admin gets 403 on every admin route,
// nothing changes (so no app gets blocked), and each attempt is audited as authz.denied.
func TestAppVersionsRequirePlatformAdmin(t *testing.T) {
	h := startAuth(t)
	h.account(t, suiteEmail)
	tok := h.bearerToken(t, suiteEmail)
	before := len(h.store.AuditActions())
	for _, rt := range appVersionsAdminRoutes {
		if r := h.call(t, rt.method, rt.path, rt.body, bearerH(tok)); r.status != http.StatusForbidden || !strings.Contains(r.body, `"FORBIDDEN"`) {
			t.Errorf("%s %s as non-admin: %d %s", rt.method, rt.path, r.status, r.body)
		}
	}
	if len(h.versions.Audit) != 0 {
		t.Errorf("app versions changed by a non-admin: %+v", h.versions.Audit)
	}
	denied := 0
	for _, a := range h.store.AuditActions()[before:] {
		if a == application.AuditAuthzDenied+":DENIED" {
			denied++
		}
	}
	if denied != len(appVersionsAdminRoutes) {
		t.Errorf("authz.denied entries = %d, want %d", denied, len(appVersionsAdminRoutes))
	}
	if r := h.call(t, http.MethodGet, "/api/v1/countries", "", map[string]string{
		"X-App-Name": "customer", "X-App-Platform": "android", "X-App-Version": "1.0.0",
	}); r.status != http.StatusOK {
		t.Errorf("an app is blocked after denied changes: %d %s", r.status, r.body)
	}
}

// TestAppVersionsRejectsMassAssignment: the minimum and the audit fields are not writable; the
// minimum only follows from latestVersion and required.
func TestAppVersionsRejectsMassAssignment(t *testing.T) {
	h := startAuth(t)
	h.account(t, suiteEmail)
	tok := h.bearerToken(t, suiteEmail)
	if err := h.svc.SetPlatformAdmin(context.Background(), suiteEmail, true); err != nil {
		t.Fatal(err)
	}
	for _, body := range []string{
		`{"latestVersion":"1.0.0","storeUrl":"` + suitePlayURL + `","minVersion":"9.0.0"}`,
		`{"latestVersion":"1.0.0","storeUrl":"` + suitePlayURL + `","updatedBy":"01a20aae-7e5d-73d7-b7d3-a11c5afb9655"}`,
		`{"latestVersion":"1.0.0","storeUrl":"https://play.google.com.evil.test/x"}`,
		`{"latestVersion":"1.0.0","storeUrl":"javascript:alert(1)"}`,
	} {
		if r := h.call(t, http.MethodPut, "/api/v1/admin/app-versions/customer/android", body, bearerH(tok)); r.status != http.StatusBadRequest {
			t.Errorf("%s: %d %s", body, r.status, r.body)
		}
	}
	if len(h.versions.Audit) != 0 {
		t.Errorf("rejected requests changed data: %+v", h.versions.Audit)
	}
}

// TestAppVersionGateCannotBeSkipped: an outdated app is blocked whatever it adds (credentials,
// odd casing of the header names, a trailing dot in the path); only omitting every header skips
// the gate, which is the web's case and blocks nothing new.
func TestAppVersionGateCannotBeSkipped(t *testing.T) {
	h := startAuth(t)
	h.account(t, suiteEmail)
	tok := h.bearerToken(t, suiteEmail)
	if err := h.svc.SetPlatformAdmin(context.Background(), suiteEmail, true); err != nil {
		t.Fatal(err)
	}
	if r := h.call(t, http.MethodPut, "/api/v1/admin/app-versions/customer/android",
		`{"latestVersion":"2.0.0","storeUrl":"`+suitePlayURL+`"}`, bearerH(tok)); r.status != http.StatusOK {
		t.Fatalf("set: %d %s", r.status, r.body)
	}
	old := map[string]string{"x-app-name": "customer", "X-APP-PLATFORM": "android", "X-App-Version": "1.9.9", "Authorization": "Bearer " + tok}
	for _, path := range []string{"/api/v1/me", "/api/v1/countries", "/api/v1/admin/app-versions"} {
		if r := h.call(t, http.MethodGet, path, "", old); r.status != http.StatusUpgradeRequired || !strings.Contains(r.body, `"UPGRADE_REQUIRED"`) {
			t.Errorf("GET %s as an outdated app: %d %s", path, r.status, r.body)
		}
	}
	// A version that is not a plain MAJOR.MINOR.PATCH is rejected, not read as new (leading and
	// trailing spaces are not part of a header value in HTTP).
	for _, v := range []string{"99", "2.0.0-beta", "2.0.0.1", "02.0.0", "2.0.0 x"} {
		hdr := map[string]string{"X-App-Name": "customer", "X-App-Platform": "android", "X-App-Version": v}
		if r := h.call(t, http.MethodGet, "/api/v1/countries", "", hdr); r.status != http.StatusBadRequest {
			t.Errorf("version %q: %d %s", v, r.status, r.body)
		}
	}
}
