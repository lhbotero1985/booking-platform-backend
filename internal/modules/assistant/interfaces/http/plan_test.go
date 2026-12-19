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
	subscriptions "github.com/lhbotero1985/booking-platform-backend/internal/modules/subscriptions/contract"
	"github.com/lhbotero1985/booking-platform-backend/internal/platform/httpx"
)

type noAssistant struct{}

func (noAssistant) FeaturesOf(context.Context, uuid.UUID) (subscriptions.Features, error) {
	return subscriptions.Features{}, nil
}

// Phase PG (ADR-0042): on Booka Gratis linking answers 409 PLAN_FEATURE_UNAVAILABLE and the
// channel tells the plan.
func TestPlanWithoutAssistant(t *testing.T) {
	biz, owner := uuid.Must(uuid.NewV7()), uuid.Must(uuid.NewV7())
	svc := application.NewService(application.Deps{
		Store: assistanttest.NewStore(), Gateway: assistanttest.NewGateway(),
		Config:     application.Config{Enabled: true, MaxInstances: 5},
		Businesses: assistanttest.Businesses{biz: {Name: "Barbería", Slug: "barberia", Open: true}},
		Authz:      members{owner: identity.RoleOwner},
	})
	svc.SetPlanFeatures(noAssistant{})
	auth := func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			next.ServeHTTP(w, r.WithContext(identity.WithPrincipal(r.Context(), identity.Principal{UserID: owner})))
		})
	}
	rt := httpx.NewRouter()
	httpapi.New(svc, slog.New(slog.DiscardHandler), auth).Routes(rt)
	srv := httptest.NewServer(rt)
	defer srv.Close()
	do := func(method, path, body string) (int, string) {
		t.Helper()
		req, err := http.NewRequestWithContext(context.Background(), method, srv.URL+"/api/v1/business/"+biz.String()+path, strings.NewReader(body))
		if err != nil {
			t.Fatal(err)
		}
		if body != "" {
			req.Header.Set("Content-Type", "application/json")
		}
		res, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer res.Body.Close()
		b, _ := io.ReadAll(res.Body)
		return res.StatusCode, string(b)
	}
	if code, body := do(http.MethodPost, "/assistant/channel/link", `{"acceptTerms":true,"termsVersion":"`+domain.TermsVersion+`"}`); code != http.StatusConflict ||
		!strings.Contains(body, httpapi.CodePlanFeatureUnavailable) {
		t.Fatalf("link: %d %s", code, body)
	}
	if code, body := do(http.MethodGet, "/assistant/channel", ""); code != http.StatusOK ||
		!strings.Contains(body, `"plan":{"included":false,"monthlyMessages":0,"usedMessages":0}`) {
		t.Fatalf("channel: %d %s", code, body)
	}
}
