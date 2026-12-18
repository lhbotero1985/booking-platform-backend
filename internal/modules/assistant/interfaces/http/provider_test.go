package httpapi_test

import (
	"context"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/lhbotero1985/booking-platform-backend/internal/modules/assistant/application"
	"github.com/lhbotero1985/booking-platform-backend/internal/modules/assistant/application/assistanttest"
	"github.com/lhbotero1985/booking-platform-backend/internal/modules/assistant/domain"
	httpapi "github.com/lhbotero1985/booking-platform-backend/internal/modules/assistant/interfaces/http"
	identity "github.com/lhbotero1985/booking-platform-backend/internal/modules/identity/contract"
	"github.com/lhbotero1985/booking-platform-backend/internal/platform/httpx"
)

// With ASSISTANT_PROVIDER=meta the owner's link is refused with 409 ASSISTANT_LINK_UNAVAILABLE
// (BOT7, ADR-0041): Booka's team links the Meta numbers.
func TestLinkUnavailableWithMeta(t *testing.T) {
	biz, owner := uuid.Must(uuid.NewV7()), uuid.Must(uuid.NewV7())
	svc := application.NewService(application.Deps{
		Store: assistanttest.NewStore(), Gateway: assistanttest.NewGateway(),
		Config:     application.Config{Enabled: true, MaxInstances: 5, Provider: domain.ProviderMeta},
		Businesses: assistanttest.Businesses{biz: {Name: "Barbería", Slug: "barberia", Open: true}},
		Authz:      members{owner: identity.RoleOwner},
	})
	auth := func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			next.ServeHTTP(w, r.WithContext(identity.WithPrincipal(r.Context(), identity.Principal{UserID: owner})))
		})
	}
	rt := httpx.NewRouter()
	httpapi.New(svc, slog.New(slog.DiscardHandler), auth).Routes(rt)
	srv := httptest.NewServer(rt)
	defer srv.Close()
	req, err := http.NewRequestWithContext(context.Background(), http.MethodPost, srv.URL+"/api/v1/business/"+biz.String()+"/assistant/channel/link",
		strings.NewReader(`{"acceptTerms":true,"termsVersion":"`+domain.TermsVersion+`"}`))
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Content-Type", "application/json")
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	body, _ := io.ReadAll(res.Body)
	if res.StatusCode != http.StatusConflict || !strings.Contains(string(body), httpapi.CodeLinkUnavailable) {
		t.Fatalf("%d %s", res.StatusCode, body)
	}
}

type metaAccount map[string]string

func (m metaAccount) MetaNumber(_ context.Context, id string) (application.MetaNumber, error) {
	p, ok := m[id]
	if !ok {
		return application.MetaNumber{}, application.ErrNotFound
	}
	return application.MetaNumber{Phone: p}, nil
}

// BOT7 M5: PUT /api/v1/admin/businesses/{id}/assistant/meta-number, platform administrators only.
func TestAdminLinksMetaNumber(t *testing.T) {
	biz, other, owner, admin := uuid.Must(uuid.NewV7()), uuid.Must(uuid.NewV7()), uuid.Must(uuid.NewV7()), uuid.Must(uuid.NewV7())
	store := assistanttest.NewStore()
	svc := application.NewService(application.Deps{
		Store: store, Gateway: assistanttest.NewGateway(), Meta: assistanttest.NewGateway(),
		MetaNumbers: metaAccount{"100000000000001": "+15551705984"},
		Config:      application.Config{Enabled: true, MaxInstances: 5},
		Businesses:  assistanttest.Businesses{biz: {Name: "Barbería", Slug: "barberia", Open: true}, other: {Name: "Spa", Slug: "spa", Open: true}},
		Authz:       members{owner: identity.RoleOwner},
	})
	auth := func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			p := identity.Principal{UserID: owner}
			if r.Header.Get("X-Admin") == "1" {
				p = identity.Principal{UserID: admin, IsPlatformAdmin: true}
			}
			next.ServeHTTP(w, r.WithContext(identity.WithPrincipal(r.Context(), p)))
		})
	}
	rt := httpx.NewRouter()
	httpapi.New(svc, slog.New(slog.DiscardHandler), auth).Routes(rt)
	srv := httptest.NewServer(rt)
	defer srv.Close()
	put := func(b uuid.UUID, isAdmin bool, body string) (int, string) {
		req, err := http.NewRequestWithContext(context.Background(), http.MethodPut, srv.URL+"/api/v1/admin/businesses/"+b.String()+"/assistant/meta-number", strings.NewReader(body))
		if err != nil {
			t.Fatal(err)
		}
		req.Header.Set("Content-Type", "application/json")
		if isAdmin {
			req.Header.Set("X-Admin", "1")
		}
		res, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer res.Body.Close()
		raw, _ := io.ReadAll(res.Body)
		return res.StatusCode, string(raw)
	}
	body := `{"phoneNumberId":"100000000000001","wabaId":"200000000000002"}`
	if code, _ := put(biz, false, body); code != http.StatusForbidden {
		t.Fatalf("owner: %d", code)
	}
	if code, out := put(biz, true, `{"phoneNumberId":"999"}`); code != http.StatusBadRequest || !strings.Contains(out, application.CodeUnknownMetaNumber) {
		t.Fatalf("unknown: %d %s", code, out)
	}
	code, out := put(biz, true, body)
	if code != http.StatusOK || !strings.Contains(out, `"status":"CONNECTED"`) || !strings.Contains(out, `"phone":"+15551705984"`) {
		t.Fatalf("link: %d %s", code, out)
	}
	if code, out := put(other, true, body); code != http.StatusConflict || !strings.Contains(out, httpapi.CodeNumberInUse) {
		t.Fatalf("in use: %d %s", code, out)
	}

	// The inbox of a Meta number writes only within 24 hours of the customer's last message.
	now := time.Now().UTC()
	conv := domain.Conversation{
		ID: uuid.Must(uuid.NewV7()), BusinessID: biz, CustomerPhone: "+15550001111", Status: domain.ConversationHuman,
		OpenedAt: now.Add(-26 * time.Hour), LastMessageAt: now.Add(-25 * time.Hour), HandedOffAt: now.Add(-25 * time.Hour),
	}
	inbound := func(at time.Time) {
		t.Helper()
		if err := store.WithinTx(context.Background(), func(tx application.Tx) error {
			_, err := tx.InsertInbound(context.Background(), domain.Message{
				ID: uuid.Must(uuid.NewV7()), BusinessID: biz, ConversationID: conv.ID, Direction: domain.In,
				Kind: domain.KindText, Body: "Hola", WAMessageID: "wamid." + strconv.FormatInt(at.UnixNano(), 10), CreatedAt: at,
			})
			return err
		}); err != nil {
			t.Fatal(err)
		}
	}
	if err := store.WithinTx(context.Background(), func(tx application.Tx) error {
		_, err := tx.CreateConversation(context.Background(), conv)
		return err
	}); err != nil {
		t.Fatal(err)
	}
	inbound(now.Add(-25 * time.Hour))
	reply := func() (int, string) {
		req, err := http.NewRequestWithContext(context.Background(), http.MethodPost,
			srv.URL+"/api/v1/business/"+biz.String()+"/assistant/conversations/"+conv.ID.String()+"/messages", strings.NewReader(`{"text":"¿Sigues ahí?"}`))
		if err != nil {
			t.Fatal(err)
		}
		req.Header.Set("Content-Type", "application/json")
		res, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer res.Body.Close()
		raw, _ := io.ReadAll(res.Body)
		return res.StatusCode, string(raw)
	}
	if code, out := reply(); code != http.StatusConflict || !strings.Contains(out, httpapi.CodeWindowClosed) {
		t.Fatalf("after 25 h: %d %s", code, out)
	}
	inbound(now.Add(-time.Hour))
	if code, out := reply(); code < 200 || code > 299 {
		t.Fatalf("within 24 h: %d %s", code, out)
	}
}
