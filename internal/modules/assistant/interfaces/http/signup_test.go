package httpapi_test

import (
	"bytes"
	"context"
	"encoding/json"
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
	"github.com/lhbotero1985/booking-platform-backend/internal/platform/secretbox"
)

// BOT7 M4: POST /api/v1/business/{id}/assistant/channel/meta, the owner's Embedded Signup.
func TestOwnerConnectsMetaNumber(t *testing.T) {
	biz, owner, prof := uuid.Must(uuid.NewV7()), uuid.Must(uuid.NewV7()), uuid.Must(uuid.NewV7())
	box, err := secretbox.New(bytes.Repeat([]byte{9}, secretbox.KeySize))
	if err != nil {
		t.Fatal(err)
	}
	signup := assistanttest.NewSignup()
	signup.Codes["good-code"] = "business-token"
	signup.Numbers["300000000000001/300000000000002"] = application.SignupNumber{Phone: "+573004445566", Registered: true}
	store := assistanttest.NewStore()
	svc := application.NewService(application.Deps{
		Store: store, Gateway: assistanttest.NewGateway(), Meta: assistanttest.NewGateway(), Signup: signup, Sealer: box,
		Config: application.Config{Enabled: true, MaxInstances: 5, Provider: domain.ProviderMeta,
			MetaSignup: application.MetaSignupConfig{AppID: "1198691366441065", ConfigID: "900000000000001"}},
		Businesses: assistanttest.Businesses{biz: {Name: "Barbería", Slug: "barberia", Open: true}},
		Authz:      members{owner: identity.RoleOwner, prof: identity.RoleProfessional},
	})
	auth := func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			uid, _ := uuid.Parse(r.Header.Get("X-User"))
			next.ServeHTTP(w, r.WithContext(identity.WithPrincipal(r.Context(), identity.Principal{UserID: uid})))
		})
	}
	rt := httpx.NewRouter()
	httpapi.New(svc, slog.New(slog.DiscardHandler), auth).Routes(rt)
	srv := httptest.NewServer(rt)
	defer srv.Close()
	call := func(method string, user uuid.UUID, path, body string) (int, string, http.Header) {
		t.Helper()
		req, err := http.NewRequestWithContext(context.Background(), method, srv.URL+"/api/v1/business/"+biz.String()+"/assistant/channel"+path, strings.NewReader(body))
		if err != nil {
			t.Fatal(err)
		}
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("X-User", user.String())
		res, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer res.Body.Close()
		raw, _ := io.ReadAll(res.Body)
		return res.StatusCode, string(raw), res.Header
	}

	// The panel learns it can open Embedded Signup.
	code, out, _ := call(http.MethodGet, owner, "", "")
	var ch struct {
		Provider   *string
		MetaSignup *struct{ AppID, ConfigID string }
	}
	if code != http.StatusOK || json.Unmarshal([]byte(out), &ch) != nil || ch.Provider != nil || ch.MetaSignup == nil ||
		ch.MetaSignup.AppID != "1198691366441065" || ch.MetaSignup.ConfigID != "900000000000001" {
		t.Fatalf("channel: %d %s", code, out)
	}

	body := `{"code":"good-code","wabaId":"300000000000001","phoneNumberId":"300000000000002","acceptTerms":true,"termsVersion":"` + domain.MetaTermsVersion + `"}`
	if code, _, _ := call(http.MethodPost, prof, "/meta", body); code != http.StatusForbidden {
		t.Fatalf("professional: %d", code)
	}
	// No mass assignment: the status, the provider or the token are not the caller's.
	for _, extra := range []string{`"status":"CONNECTED"`, `"provider":"meta"`, `"token":"EAA"`} {
		bad := strings.Replace(body, "{", "{"+extra+",", 1)
		if code, out, _ := call(http.MethodPost, owner, "/meta", bad); code != http.StatusBadRequest {
			t.Errorf("%s: %d %s", extra, code, out)
		}
	}
	if code, out, _ := call(http.MethodPost, owner, "/meta", strings.Replace(body, "good-code", "used-code", 1)); code != http.StatusBadRequest ||
		!strings.Contains(out, application.CodeInvalidCode) {
		t.Fatalf("used code: %d %s", code, out)
	}
	code, out, hdr := call(http.MethodPost, owner, "/meta", body)
	if code != http.StatusOK || !strings.Contains(out, `"status":"CONNECTED"`) || !strings.Contains(out, `"provider":"meta"`) ||
		!strings.Contains(out, `"phone":"+573004445566"`) || hdr.Get("Cache-Control") != "no-store" {
		t.Fatalf("connect: %d %s", code, out)
	}
	// The business token never leaves the server.
	if strings.Contains(out, "business-token") {
		t.Fatal("token in the response")
	}
	if c, ok := store.Credentials[biz]; !ok || bytes.Contains(c.Token, []byte("business-token")) {
		t.Fatal("token not stored sealed")
	}
}
