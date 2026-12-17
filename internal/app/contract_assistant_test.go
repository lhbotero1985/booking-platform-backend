package app

import (
	"net/http"
	"regexp"
	"strings"
	"testing"

	"github.com/google/uuid"

	"github.com/lhbotero1985/booking-platform-backend/internal/modules/assistant/domain"
	"github.com/lhbotero1985/booking-platform-backend/internal/modules/geography/application/geotest"
)

// TestContractAssistantChannel (BOT1): the owner links the business's WhatsApp number, sees it
// connected, switches the assistant off and unlinks it; the team reads it; others get 404.
func TestContractAssistantChannel(t *testing.T) {
	c := loadContract(t)
	e := newGeoServer(t)
	owner := e.signIn(t, "dueno@example.com")
	stranger := e.signIn(t, "ana@example.com")
	idOf := func(s string) string { return regexp.MustCompile(`"id":"([^"]+)"`).FindStringSubmatch(s)[1] }
	biz := idOf(c.callAuth(t, e.srv, http.MethodPost, "/api/v1/businesses", `{"types":["barberia"],"name":"Barbería Bot","contactPhone":"3001234567","cityId":"`+geotest.CaliID.String()+`","addressLine":"Calle 1"}`, owner, http.StatusCreated))
	path := "/api/v1/business/" + biz + "/assistant/channel"

	if got := c.callAuth(t, e.srv, http.MethodGet, path, "", owner, http.StatusOK); !strings.Contains(got, `"status":"UNLINKED"`) || !strings.Contains(got, `"currentTermsVersion":"v1"`) {
		t.Fatalf("before linking: %s", got)
	}
	c.callAuth(t, e.srv, http.MethodGet, path, "", stranger, http.StatusNotFound)
	c.callAuth(t, e.srv, http.MethodPost, path+"/link", `{"acceptTerms":false,"termsVersion":"v1"}`, owner, http.StatusBadRequest)
	c.callAuth(t, e.srv, http.MethodPost, path+"/link", `{"acceptTerms":true,"termsVersion":"v1"}`, stranger, http.StatusNotFound)
	c.callAuth(t, e.srv, http.MethodPatch, path, `{"enabled":false}`, owner, http.StatusConflict) // nothing linked
	got := c.callAuth(t, e.srv, http.MethodPost, path+"/link", `{"acceptTerms":true,"termsVersion":"v1","phoneNumber":"+573009998877"}`, owner, http.StatusOK)
	if !strings.Contains(got, `"status":"LINKING"`) || !strings.Contains(got, `"qrCode":"data:image/png`) || !strings.Contains(got, `"pairingCode":"ABCD1234"`) {
		t.Fatalf("link: %s", got)
	}
	e.assistGW.Open("biz-"+biz, "+573009998877")
	if got = c.callAuth(t, e.srv, http.MethodGet, path, "", owner, http.StatusOK); !strings.Contains(got, `"status":"CONNECTED"`) || !strings.Contains(got, `"phone":"+573009998877"`) {
		t.Fatalf("after scanning: %s", got)
	}
	c.callAuth(t, e.srv, http.MethodPost, path+"/link", `{"acceptTerms":true,"termsVersion":"v1"}`, owner, http.StatusConflict)
	c.callAuth(t, e.srv, http.MethodPatch, path, `{}`, owner, http.StatusBadRequest)
	if got = c.callAuth(t, e.srv, http.MethodPatch, path, `{"enabled":false}`, owner, http.StatusOK); !strings.Contains(got, `"enabled":false`) {
		t.Fatalf("switch off: %s", got)
	}
	c.callAuth(t, e.srv, http.MethodDelete, path, "", stranger, http.StatusNotFound)
	c.callAuth(t, e.srv, http.MethodDelete, path, "", owner, http.StatusNoContent)
	c.callAuth(t, e.srv, http.MethodDelete, path, "", owner, http.StatusConflict)
	if _, ok := e.assistGW.Instances[domain.InstanceName(uuid.MustParse(biz))]; ok {
		t.Fatal("the instance survived the unlink")
	}
	c.callAuth(t, e.srv, http.MethodGet, "/api/v1/business/not-a-uuid/assistant/channel", "", owner, http.StatusNotFound)
}
