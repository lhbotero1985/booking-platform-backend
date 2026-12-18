package security_test

// BOT7 M6 (ADR-0041): only Booka's team links a number of its Meta account to a business. The
// owner of the business cannot do it on their own business (it would skip the terms and take a
// number that is not theirs); every attempt is audited as authz.denied and changes nothing.

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	"github.com/lhbotero1985/booking-platform-backend/internal/modules/geography/application/geotest"
	"github.com/lhbotero1985/booking-platform-backend/internal/modules/identity/application"
)

func TestAssistantMetaLinkRequiresPlatformAdmin(t *testing.T) {
	h := startAuth(t)
	h.account(t, suiteEmail)
	tok := h.bearerToken(t, suiteEmail)
	r := h.call(t, http.MethodPost, "/api/v1/businesses", `{"types":["barberia"],"name":"Barbería Ana","contactPhone":"3001234567","cityId":"`+geotest.CaliID.String()+`","addressLine":"Calle 1"}`, bearerH(tok))
	var biz struct{ ID string }
	if r.status != http.StatusCreated || json.Unmarshal([]byte(r.body), &biz) != nil {
		t.Fatalf("create: %d %s", r.status, r.body)
	}
	url := "/api/v1/admin/businesses/" + biz.ID + "/assistant/meta-number"
	body := `{"phoneNumberId":"100000000000001","wabaId":"200000000000002"}`

	denied := countAction(h.store.AuditActions(), application.AuditAuthzDenied+":DENIED")
	if r := h.call(t, http.MethodPut, url, body, bearerH(tok)); r.status != http.StatusForbidden || !strings.Contains(r.body, `"FORBIDDEN"`) {
		t.Fatalf("owner on own business: %d %s", r.status, r.body)
	}
	if got := countAction(h.store.AuditActions(), application.AuditAuthzDenied+":DENIED"); got != denied+1 {
		t.Errorf("authz.denied entries = %d, want %d", got, denied+1)
	}
	if len(h.assist.Channels) != 0 {
		t.Fatalf("a channel was created by a non-admin: %+v", h.assist.Channels)
	}

	if err := h.svc.SetPlatformAdmin(context.Background(), suiteEmail, true); err != nil {
		t.Fatal(err)
	}
	// No mass assignment: the status and the terms are not the caller's to set.
	for _, bad := range []string{`{"phoneNumberId":"100000000000001","status":"CONNECTED"}`, `{"phoneNumberId":"100000000000001","provider":"evolution"}`} {
		if r := h.call(t, http.MethodPut, url, bad, bearerH(tok)); r.status != http.StatusBadRequest {
			t.Errorf("unknown field %s: %d %s", bad, r.status, r.body)
		}
	}
	// This API has no Meta account configured: nothing to link, nothing stored.
	if r := h.call(t, http.MethodPut, url, body, bearerH(tok)); r.status != http.StatusConflict || !strings.Contains(r.body, "ASSISTANT_LINK_UNAVAILABLE") {
		t.Fatalf("admin without Meta: %d %s", r.status, r.body)
	}
	if len(h.assist.Channels) != 0 {
		t.Fatalf("channel stored without Meta: %+v", h.assist.Channels)
	}
}
