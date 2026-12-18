package cloudapi_test

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"github.com/lhbotero1985/booking-platform-backend/internal/modules/assistant/application"
	"github.com/lhbotero1985/booking-platform-backend/internal/modules/assistant/infrastructure/cloudapi"
	"github.com/lhbotero1985/booking-platform-backend/internal/platform/meta"
)

const (
	bizToken = "EAAbusinessTOKEN0987654321"
	appID    = "1198691366441065"
	secret   = "app-secret-value"
	wabaID   = "300000000000001"
	ownID    = "300000000000002"
)

// fakeGraph is the part of Graph Embedded Signup uses, for the business's account.
type fakeGraph struct {
	mu       sync.Mutex
	srv      *httptest.Server
	calls    []string // "METHOD path"
	platform string   // platform_type of ownID
	status   string
	revoked  bool
	sent     []string // numbers messages were sent from, with the business token
}

func newGraph(t *testing.T) *fakeGraph {
	t.Helper()
	g := &fakeGraph{platform: "CLOUD_API", status: "CONNECTED"}
	g.srv = httptest.NewServer(http.HandlerFunc(g.serve))
	t.Cleanup(g.srv.Close)
	return g
}

func (g *fakeGraph) serve(w http.ResponseWriter, r *http.Request) {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.calls = append(g.calls, r.Method+" "+r.URL.Path)
	fail := func(status int, body string) {
		w.WriteHeader(status)
		_, _ = io.WriteString(w, body)
	}
	if r.URL.Path == "/v23.0/oauth/access_token" {
		q := r.URL.Query()
		switch {
		case r.Header.Get("Authorization") != "":
			fail(http.StatusBadRequest, `{"error":{"code":1}}`) // the exchange carries no token
		case q.Get("client_id") != appID || q.Get("client_secret") != secret:
			fail(http.StatusBadRequest, `{"error":{"code":101}}`)
		case q.Get("code") != "good-code":
			fail(http.StatusBadRequest, `{"error":{"code":100}}`)
		default:
			_, _ = io.WriteString(w, `{"access_token":"`+bizToken+`","token_type":"bearer"}`)
		}
		return
	}
	if g.revoked || r.Header.Get("Authorization") != "Bearer "+bizToken {
		fail(http.StatusUnauthorized, `{"error":{"code":190}}`)
		return
	}
	switch {
	case r.Method == http.MethodGet && r.URL.Path == "/v23.0/"+wabaID+"/phone_numbers":
		_, _ = io.WriteString(w, `{"data":[{"id":"`+ownID+`"}]}`)
	case r.Method == http.MethodGet && r.URL.Path == "/v23.0/"+wabaID+"0/phone_numbers":
		fail(http.StatusBadRequest, `{"error":{"code":100}}`) // an account the token cannot see
	case r.Method == http.MethodGet && r.URL.Path == "/v23.0/"+ownID:
		_, _ = io.WriteString(w, `{"id":"`+ownID+`","display_phone_number":"+57 300 444 5566","status":"`+g.status+
			`","quality_rating":"GREEN","platform_type":"`+g.platform+`","is_on_biz_app":true}`)
	case (r.Method == http.MethodPost || r.Method == http.MethodDelete) && r.URL.Path == "/v23.0/"+wabaID+"/subscribed_apps":
		_, _ = io.WriteString(w, `{"success":true}`)
	case r.Method == http.MethodPost && r.URL.Path == "/v23.0/"+ownID+"/register":
		raw, _ := io.ReadAll(r.Body)
		if !strings.Contains(string(raw), `"pin":"123456"`) {
			fail(http.StatusBadRequest, `{"error":{"code":100}}`)
			return
		}
		_, _ = io.WriteString(w, `{"success":true}`)
	case r.Method == http.MethodPost && strings.HasSuffix(r.URL.Path, "/messages"):
		g.sent = append(g.sent, strings.Split(r.URL.Path, "/")[2])
		_, _ = io.WriteString(w, `{"messages":[{"id":"wamid.1"}]}`)
	default:
		fail(http.StatusBadRequest, `{"error":{"code":100}}`)
	}
}

func (g *fakeGraph) client() *meta.Client {
	// Booka's own token is not the business's: every business call must replace it.
	return meta.New(meta.Config{BaseURL: g.srv.URL, GraphVersion: "v23.0", AccessToken: token})
}

func TestSignupConnectsWithTheBusinessToken(t *testing.T) {
	g := newGraph(t)
	s := cloudapi.NewSignup(g.client(), appID, secret)
	ctx := context.Background()

	if _, err := s.Exchange(ctx, "used-code"); !s.Rejected(err) || s.Code(err) != "META_100" {
		t.Fatalf("bad code: %v", err)
	}
	tok, err := s.Exchange(ctx, "good-code")
	if err != nil || tok != bizToken {
		t.Fatalf("exchange %q %v", tok, err)
	}
	n, err := s.Number(ctx, tok, wabaID, ownID)
	if err != nil || n.Phone != "+573004445566" || !n.Registered {
		t.Fatalf("number %+v %v", n, err)
	}
	// Not in the account, or an account the token cannot see: unknown.
	if _, err := s.Number(ctx, tok, wabaID, "300000000000009"); !errors.Is(err, application.ErrNotFound) {
		t.Fatalf("other number: %v", err)
	}
	if _, err := s.Number(ctx, tok, wabaID+"0", ownID); !errors.Is(err, application.ErrNotFound) {
		t.Fatalf("other account: %v", err)
	}
	g.platform = "NOT_APPLICABLE"
	if n, err := s.Number(ctx, tok, wabaID, ownID); err != nil || n.Registered {
		t.Fatalf("new number %+v %v", n, err)
	}
	if err := s.Subscribe(ctx, tok, wabaID); err != nil {
		t.Fatal(err)
	}
	if err := s.Register(ctx, tok, ownID, "123456"); err != nil {
		t.Fatal(err)
	}
	h, err := s.Health(ctx, tok, ownID)
	if err != nil || !h.Serving || h.Quality != "GREEN" {
		t.Fatalf("health %+v %v", h, err)
	}
	g.status = "FLAGGED"
	if h, _ := s.Health(ctx, tok, ownID); h.Serving || h.Status != "FLAGGED" {
		t.Fatalf("flagged %+v", h)
	}
	if err := s.Unsubscribe(ctx, tok, wabaID); err != nil {
		t.Fatal(err)
	}
	g.revoked = true
	if _, err := s.Health(ctx, tok, ownID); !s.Revoked(err) || s.Rejected(err) {
		t.Fatalf("revoked: %v", err)
	}
	want := []string{"POST /v23.0/" + wabaID + "/subscribed_apps", "POST /v23.0/" + ownID + "/register", "DELETE /v23.0/" + wabaID + "/subscribed_apps"}
	for _, w := range want {
		found := false
		for _, c := range g.calls {
			found = found || c == w
		}
		if !found {
			t.Errorf("missing call %s in %v", w, g.calls)
		}
	}
	// A wrong app secret is not the owner's code: a gateway failure, not INVALID_CODE.
	if _, err := cloudapi.NewSignup(g.client(), appID, "wrong").Exchange(ctx, "good-code"); err == nil || strings.Contains(err.Error(), "wrong") {
		t.Fatalf("wrong secret: %v", err)
	}
}

type tokens map[string]string

func (t tokens) Token(_ context.Context, id string) (string, error) {
	if id == "broken" {
		return "", errors.New("db down")
	}
	return t[id], nil
}

// The numbers a business connected send with its own token; Booka's, with Booka's.
func TestMessengerUsesTheBusinessToken(t *testing.T) {
	g := newGraph(t)
	m := cloudapi.New(g.client()).WithTokens(tokens{ownID: bizToken})
	ctx := context.Background()
	if _, err := m.SendText(ctx, ownID, customer, "hola"); err != nil {
		t.Fatal(err)
	}
	// Booka's number uses Booka's token, which this fake account rejects.
	if _, err := m.SendText(ctx, numberID, customer, "hola"); err == nil {
		t.Fatal("Booka's number sent with the business token")
	}
	var me *meta.Error
	if _, err := m.SendText(ctx, "broken", customer, "hola"); !errors.As(err, &me) || me.Code != cloudapi.CodeTokenUnavailable {
		t.Fatalf("broken: %v", err)
	}
	if len(g.sent) != 1 || g.sent[0] != ownID {
		t.Fatalf("sent %v", g.sent)
	}
}
