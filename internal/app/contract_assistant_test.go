package app

import (
	"context"
	"net/http"
	"regexp"
	"strings"
	"testing"

	"github.com/google/uuid"

	assistantapp "github.com/lhbotero1985/booking-platform-backend/internal/modules/assistant/application"
	"github.com/lhbotero1985/booking-platform-backend/internal/modules/assistant/domain"
	"github.com/lhbotero1985/booking-platform-backend/internal/modules/geography/application/geotest"
	identitycontract "github.com/lhbotero1985/booking-platform-backend/internal/modules/identity/contract"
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

	// BOT7 M5: only a platform administrator links a Meta number; without Meta configured there is
	// nothing to link.
	admin := e.signIn(t, "admin@example.com")
	if err := e.identity.SetPlatformAdmin(context.Background(), "admin@example.com", true); err != nil {
		t.Fatal(err)
	}
	metaPath := "/api/v1/admin/businesses/" + biz + "/assistant/meta-number"
	c.callAuth(t, e.srv, http.MethodPut, metaPath, `{"phoneNumberId":"100000000000001"}`, owner, http.StatusForbidden)
	c.callAuth(t, e.srv, http.MethodPut, metaPath, `{"phoneNumberId":"+573009998877"}`, admin, http.StatusBadRequest)
	if got := c.callAuth(t, e.srv, http.MethodPut, metaPath, `{"phoneNumberId":"100000000000001"}`, admin, http.StatusConflict); !strings.Contains(got, "ASSISTANT_LINK_UNAVAILABLE") {
		t.Fatalf("meta not configured: %s", got)
	}

	// BOT7 M4: the owner connects their own number with Embedded Signup; this API has none
	// configured, so the channel does not offer it and the connection is refused.
	if got := c.callAuth(t, e.srv, http.MethodGet, path, "", owner, http.StatusOK); !strings.Contains(got, `"metaSignup":null`) || !strings.Contains(got, `"provider":null`) {
		t.Fatalf("no signup: %s", got)
	}
	connect := `{"code":"abc","wabaId":"300000000000001","phoneNumberId":"300000000000002","acceptTerms":true,"termsVersion":"meta-v1"}`
	c.callAuth(t, e.srv, http.MethodPost, path+"/meta", connect, stranger, http.StatusNotFound)
	c.callAuth(t, e.srv, http.MethodPost, path+"/meta", `{"code":"","wabaId":"x","phoneNumberId":"2","acceptTerms":true,"termsVersion":"meta-v1"}`, owner, http.StatusBadRequest)
	if got := c.callAuth(t, e.srv, http.MethodPost, path+"/meta", connect, owner, http.StatusConflict); !strings.Contains(got, "ASSISTANT_LINK_UNAVAILABLE") {
		t.Fatalf("signup not configured: %s", got)
	}
}

// TestContractAssistantInbox (BOT4): a customer asks for a person; reception sees it waiting,
// takes it, writes to the customer and gives it back; another member needs force to take it;
// someone outside the business gets 404.
func TestContractAssistantInbox(t *testing.T) {
	c := loadContract(t)
	e := newGeoServer(t)
	ctx := context.Background()
	owner := e.signIn(t, "dueno@example.com")
	desk := e.signIn(t, "recepcion@example.com")
	stranger := e.signIn(t, "ana@example.com")
	idOf := func(s string) string { return regexp.MustCompile(`"id":"([^"]+)"`).FindStringSubmatch(s)[1] }
	biz := idOf(c.callAuth(t, e.srv, http.MethodPost, "/api/v1/businesses", `{"types":["barberia"],"name":"Barbería Bandeja","contactPhone":"3001234567","cityId":"`+geotest.CaliID.String()+`","addressLine":"Calle 1"}`, owner, http.StatusCreated))
	c.callAuth(t, e.srv, http.MethodPost, "/api/v1/business/"+biz+"/members", `{"email":"recepcion@example.com","role":"RECEPTION"}`, owner, http.StatusCreated)
	c.callAuth(t, e.srv, http.MethodPost, "/api/v1/business/"+biz+"/assistant/channel/link", `{"acceptTerms":true,"termsVersion":"v1"}`, owner, http.StatusOK)
	e.assistGW.Open("biz-"+biz, "+573009998877")
	c.callAuth(t, e.srv, http.MethodGet, "/api/v1/business/"+biz+"/assistant/channel", "", owner, http.StatusOK)
	bizID := uuid.MustParse(biz)
	if err := e.assist.ReceiveMessage(ctx, domain.Inbound{Instance: domain.InstanceName(bizID), WAMessageID: "wa-1", From: "+573001112233", Kind: domain.KindText, Text: "HUMANO"}); err != nil {
		t.Fatal(err)
	}
	page, err := e.assist.Inbox(ctx, identitycontract.Principal{UserID: e.users.User("dueno@example.com").ID()}, bizID, assistantapp.InboxQuery{})
	if err != nil || len(page.Items) != 1 {
		t.Fatalf("inbox: %+v %v", page, err)
	}
	conv := page.Items[0].Conversation.ID.String()
	if err := e.assist.ProcessConversation(ctx, bizID, page.Items[0].Conversation.ID); err != nil {
		t.Fatal(err)
	}
	if err := e.assist.SendPending(ctx, bizID, page.Items[0].Conversation.ID); err != nil {
		t.Fatal(err)
	}

	base := "/api/v1/business/" + biz + "/assistant/conversations"
	if got := c.callAuth(t, e.srv, http.MethodGet, base+"?status=WAITING", "", desk, http.StatusOK); !strings.Contains(got, `"waiting":1`) ||
		!strings.Contains(got, `"status":"HUMAN"`) || !strings.Contains(got, `"author":"ASSISTANT"`) {
		t.Fatalf("waiting: %s", got)
	}
	c.callAuth(t, e.srv, http.MethodGet, base+"?status=NOPE", "", desk, http.StatusBadRequest)
	c.callAuth(t, e.srv, http.MethodGet, base, "", stranger, http.StatusNotFound)
	c.callAuth(t, e.srv, http.MethodGet, base+"/"+uuid.NewString(), "", desk, http.StatusNotFound)
	if got := c.callAuth(t, e.srv, http.MethodPost, base+"/"+conv+"/take", "", desk, http.StatusOK); !strings.Contains(got, `"name":"QA"`) {
		t.Fatalf("take: %s", got)
	}
	c.callAuth(t, e.srv, http.MethodPost, base+"/"+conv+"/take", `{}`, owner, http.StatusConflict)
	c.callAuth(t, e.srv, http.MethodPost, base+"/"+conv+"/messages", `{"text":""}`, desk, http.StatusBadRequest)
	if got := c.callAuth(t, e.srv, http.MethodPost, base+"/"+conv+"/messages", `{"text":"Hola, te atiende recepción"}`, desk, http.StatusCreated); !strings.Contains(got, `"author":"STAFF"`) {
		t.Fatalf("reply: %s", got)
	}
	// A voice note waiting for its transcript (BOT2a).
	if err := e.assist.ReceiveMessage(ctx, domain.Inbound{Instance: domain.InstanceName(bizID), WAMessageID: "wa-v", From: "+573001112233",
		Kind: domain.KindAudio, AudioSeconds: 7, Media: []byte(`{"key":{"id":"wa-v"},"message":{"audioMessage":{"mediaKey":"a2V5"}}}`)}); err != nil {
		t.Fatal(err)
	}
	if got := c.callAuth(t, e.srv, http.MethodGet, base+"/"+conv, "", owner, http.StatusOK); !strings.Contains(got, `"optedOut":false`) ||
		!strings.Contains(got, `"authorName":"QA"`) || !strings.Contains(got, `"transcript":"PENDING","audioSeconds":7`) ||
		!strings.Contains(got, `"transcript":null,"audioSeconds":null`) || strings.Contains(got, "mediaKey") {
		t.Fatalf("detail: %s", got)
	}
	c.callAuth(t, e.srv, http.MethodPost, base+"/"+conv+"/take", `{"force":true}`, owner, http.StatusOK)
	if got := c.callAuth(t, e.srv, http.MethodPost, base+"/"+conv+"/release", "", desk, http.StatusOK); !strings.Contains(got, `"status":"BOT"`) || !strings.Contains(got, `"takenBy":null`) {
		t.Fatalf("release: %s", got)
	}
	c.callAuth(t, e.srv, http.MethodPost, base+"/"+conv+"/release", "", desk, http.StatusConflict)
}
