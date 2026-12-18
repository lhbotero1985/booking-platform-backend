package httpapi_test

import (
	"context"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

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
