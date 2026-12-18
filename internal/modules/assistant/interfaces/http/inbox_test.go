package httpapi_test

import (
	"context"
	"encoding/json"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/lhbotero1985/booking-platform-backend/internal/modules/assistant/application"
	"github.com/lhbotero1985/booking-platform-backend/internal/modules/assistant/application/assistanttest"
	"github.com/lhbotero1985/booking-platform-backend/internal/modules/assistant/domain"
	httpapi "github.com/lhbotero1985/booking-platform-backend/internal/modules/assistant/interfaces/http"
	identity "github.com/lhbotero1985/booking-platform-backend/internal/modules/identity/contract"
	"github.com/lhbotero1985/booking-platform-backend/internal/platform/authz"
	"github.com/lhbotero1985/booking-platform-backend/internal/platform/clock"
	"github.com/lhbotero1985/booking-platform-backend/internal/platform/httpx"
)

type members map[uuid.UUID]identity.Role // user → role in the business

func (members) RequirePlatformAdmin(_ context.Context, p identity.Principal) error {
	return identity.CheckPlatformAdmin(p)
}

func (m members) RequireBusinessRole(_ context.Context, p identity.Principal, _ uuid.UUID, allowed ...identity.Role) (identity.Role, error) {
	role, ok := m[p.UserID]
	if !ok {
		return "", authz.ErrNotFound
	}
	for _, a := range allowed {
		if a == role {
			return role, nil
		}
	}
	return "", authz.ErrForbidden
}

type inboxEnv struct {
	srv          *httptest.Server
	biz          uuid.UUID
	owner, recep uuid.UUID
	svc          *application.Service
	store        *assistanttest.Store
	clock        *clock.Fixed
}

func newInboxEnv(t *testing.T) *inboxEnv {
	t.Helper()
	e := &inboxEnv{biz: uuid.Must(uuid.NewV7()), owner: uuid.Must(uuid.NewV7()), recep: uuid.Must(uuid.NewV7()), store: assistanttest.NewStore()}
	gw := assistanttest.NewGateway()
	e.clock = clock.NewFixed(time.Date(2026, 12, 17, 15, 0, 0, 0, time.UTC))
	e.svc = application.NewService(application.Deps{
		Store: e.store, Gateway: gw, Clock: e.clock,
		Config:     application.Config{Enabled: true, MaxInstances: 5},
		Businesses: assistanttest.Businesses{e.biz: {Name: "Barbería", Slug: "barberia", Open: true}},
		Authz:      members{e.owner: identity.RoleOwner, e.recep: identity.RoleReception},
		Team:       assistanttest.Team{e.biz: {e.owner: "Ana Dueña", e.recep: "Rita"}},
	})
	ctx := context.Background()
	if _, err := e.svc.Link(ctx, identity.Principal{UserID: e.owner}, e.biz, application.LinkInput{AcceptTerms: true, TermsVersion: domain.TermsVersion}); err != nil {
		t.Fatal(err)
	}
	gw.Open(domain.InstanceName(e.biz), "+573009998877")
	if err := e.svc.ReceiveConnection(ctx, application.ConnectionEvent{Instance: domain.InstanceName(e.biz), State: domain.GatewayOpen}); err != nil {
		t.Fatal(err)
	}
	for _, text := range []string{"hola", "HUMANO"} {
		e.clock.Advance(time.Minute)
		in := domain.Inbound{Instance: domain.InstanceName(e.biz), WAMessageID: "wa-" + text, From: "+573001112233", Kind: domain.KindText, Text: text}
		if err := e.svc.ReceiveMessage(ctx, in); err != nil {
			t.Fatal(err)
		}
		e.run(t)
	}
	// The user comes in the request (the identity middleware's job).
	auth := func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			id, err := uuid.Parse(r.Header.Get("X-Test-User"))
			if err != nil {
				http.Error(w, "unauthenticated", http.StatusUnauthorized)
				return
			}
			next.ServeHTTP(w, r.WithContext(identity.WithPrincipal(r.Context(), identity.Principal{UserID: id})))
		})
	}
	rt := httpx.NewRouter()
	httpapi.New(e.svc, slog.New(slog.DiscardHandler), auth).Routes(rt)
	e.srv = httptest.NewServer(rt)
	t.Cleanup(e.srv.Close)
	return e
}

func (e *inboxEnv) run(t *testing.T) {
	t.Helper()
	ctx := context.Background()
	for jobs := e.store.TakeJobs(); len(jobs) > 0; jobs = e.store.TakeJobs() {
		for _, j := range jobs {
			var err error
			switch j.Kind {
			case "process":
				err = e.svc.ProcessConversation(ctx, j.BusinessID, j.ConversationID)
			case "send":
				err = e.svc.SendPending(ctx, j.BusinessID, j.ConversationID)
			}
			if err != nil {
				t.Fatal(err)
			}
		}
	}
}

func (e *inboxEnv) do(t *testing.T, user uuid.UUID, method, path, body string, out any) (int, string) {
	t.Helper()
	req, err := http.NewRequestWithContext(context.Background(), method, e.srv.URL+"/api/v1/business/"+e.biz.String()+"/assistant/conversations"+path, strings.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("X-Test-User", user.String())
	if body != "" {
		req.Header.Set("Content-Type", "application/json")
	}
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	var raw json.RawMessage
	_ = json.NewDecoder(res.Body).Decode(&raw)
	if out != nil && res.StatusCode < 300 {
		if err := json.Unmarshal(raw, out); err != nil {
			t.Fatal(err)
		}
	}
	return res.StatusCode, string(raw)
}

type convJSON struct {
	ID            uuid.UUID `json:"id"`
	CustomerPhone string    `json:"customerPhone"`
	Status        string    `json:"status"`
	Waiting       bool      `json:"waiting"`
	TakenBy       *struct {
		UserID uuid.UUID `json:"userId"`
		Name   string    `json:"name"`
	} `json:"takenBy"`
	LastMessage *struct {
		Author, Kind, Text string
	} `json:"lastMessage"`
	OptedOut bool `json:"optedOut"`
	Messages []struct {
		Author     string  `json:"author"`
		AuthorName *string `json:"authorName"`
		Text       string  `json:"text"`
		Buttons    []string
	} `json:"messages"`
}

func TestInboxEndpoints(t *testing.T) {
	e := newInboxEnv(t)
	var page struct {
		Items      []convJSON `json:"items"`
		NextCursor *string    `json:"nextCursor"`
		Waiting    int        `json:"waiting"`
	}
	if code, body := e.do(t, e.recep, "GET", "?status=waiting", "", &page); code != http.StatusOK || page.Waiting != 1 || len(page.Items) != 1 {
		t.Fatalf("list: %d %s", code, body)
	}
	c := page.Items[0]
	if !c.Waiting || c.Status != "HUMAN" || c.CustomerPhone != "+573001112233" || c.LastMessage == nil || c.LastMessage.Author != "ASSISTANT" || page.NextCursor != nil {
		t.Fatalf("item: %+v", c)
	}
	if code, _ := e.do(t, e.recep, "GET", "?cursor=@@", "", nil); code != http.StatusBadRequest {
		t.Fatalf("bad cursor: %d", code)
	}
	if code, _ := e.do(t, e.recep, "GET", "?status=nope", "", nil); code != http.StatusBadRequest {
		t.Fatalf("bad status: %d", code)
	}
	if code, _ := e.do(t, uuid.New(), "GET", "", "", nil); code != http.StatusNotFound {
		t.Fatalf("stranger: %d", code)
	}
	if code, _ := e.do(t, e.recep, "GET", "/"+uuid.NewString(), "", nil); code != http.StatusNotFound {
		t.Fatalf("unknown conversation: %d", code)
	}

	var got convJSON
	if code, body := e.do(t, e.recep, "POST", "/"+c.ID.String()+"/take", "", &got); code != http.StatusOK || got.TakenBy == nil || got.TakenBy.Name != "Rita" {
		t.Fatalf("take: %d %s", code, body)
	}
	if code, body := e.do(t, e.owner, "POST", "/"+c.ID.String()+"/messages", `{"text":"hola"}`, nil); code != http.StatusConflict || !strings.Contains(body, httpapi.CodeConversationTaken) {
		t.Fatalf("reply to another's: %d %s", code, body)
	}
	if code, body := e.do(t, e.owner, "POST", "/"+c.ID.String()+"/take", `{"force":true}`, &got); code != http.StatusOK || got.TakenBy.UserID != e.owner {
		t.Fatalf("force take: %d %s", code, body)
	}
	if code, _ := e.do(t, e.owner, "POST", "/"+c.ID.String()+"/messages", `{"text":"  "}`, nil); code != http.StatusBadRequest {
		t.Fatalf("empty reply: %d", code)
	}
	e.clock.Advance(time.Minute)
	var m struct {
		Author     string `json:"author"`
		AuthorName string `json:"authorName"`
		Status     string `json:"status"`
	}
	if code, body := e.do(t, e.owner, "POST", "/"+c.ID.String()+"/messages", `{"text":"Hola, soy Ana"}`, &m); code != http.StatusCreated ||
		m.Author != "STAFF" || m.AuthorName != "Ana Dueña" || m.Status != "PENDING" {
		t.Fatalf("reply: %d %s", code, body)
	}
	e.run(t)
	if code, body := e.do(t, e.recep, "GET", "/"+c.ID.String(), "", &got); code != http.StatusOK || got.OptedOut || len(got.Messages) < 4 {
		t.Fatalf("detail: %d %s", code, body)
	}
	if last := got.Messages[len(got.Messages)-1]; last.Author != "STAFF" || last.AuthorName == nil || *last.AuthorName != "Ana Dueña" || last.Text != "Hola, soy Ana" {
		t.Fatalf("last message: %+v", last)
	}
	if first := got.Messages[0]; first.Author != "CUSTOMER" || first.Text != "hola" || first.Buttons == nil {
		t.Fatalf("first message: %+v", first)
	}
	if code, body := e.do(t, e.recep, "POST", "/"+c.ID.String()+"/release", "", &got); code != http.StatusOK || got.Status != "BOT" || got.TakenBy != nil {
		t.Fatalf("release: %d %s", code, body)
	}
	if code, body := e.do(t, e.recep, "POST", "/"+c.ID.String()+"/release", "", nil); code != http.StatusConflict || !strings.Contains(body, httpapi.CodeConversationNotTaken) {
		t.Fatalf("release twice: %d %s", code, body)
	}
}

func TestInboxCursor(t *testing.T) {
	e := newInboxEnv(t)
	ctx := context.Background()
	e.clock.Advance(time.Minute)
	if err := e.svc.ReceiveMessage(ctx, domain.Inbound{Instance: domain.InstanceName(e.biz), WAMessageID: "wa-2", From: "+573001110002", Kind: domain.KindText, Text: "hola"}); err != nil {
		t.Fatal(err)
	}
	e.run(t)
	var page struct {
		Items      []convJSON `json:"items"`
		NextCursor *string    `json:"nextCursor"`
	}
	var phones []string
	path := "?limit=1&status=all"
	for range 3 {
		if code, body := e.do(t, e.owner, "GET", path, "", &page); code != http.StatusOK {
			t.Fatalf("%d %s", code, body)
		}
		for _, it := range page.Items {
			phones = append(phones, it.CustomerPhone)
		}
		if page.NextCursor == nil {
			break
		}
		path = "?limit=1&status=all&cursor=" + *page.NextCursor
	}
	if len(phones) != 2 || phones[0] == phones[1] {
		t.Fatalf("pages: %v", phones)
	}
}
