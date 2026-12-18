package cloudapi_test

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"

	"github.com/lhbotero1985/booking-platform-backend/internal/modules/assistant/application"
	"github.com/lhbotero1985/booking-platform-backend/internal/modules/assistant/application/assistanttest"
	"github.com/lhbotero1985/booking-platform-backend/internal/modules/assistant/domain"
	"github.com/lhbotero1985/booking-platform-backend/internal/modules/assistant/infrastructure/cloudapi"
	identity "github.com/lhbotero1985/booking-platform-backend/internal/modules/identity/contract"
	"github.com/lhbotero1985/booking-platform-backend/internal/platform/clock"
	"github.com/lhbotero1985/booking-platform-backend/internal/platform/meta"
)

const (
	token    = "EAAtestTOKENvalue1234567890"
	numberID = "100000000000001"
	customer = "+573001112233"
)

// fakeMeta answers like the Cloud API: it records the messages and serves one voice note.
type fakeMeta struct {
	mu       sync.Mutex
	srv      *httptest.Server
	sent     []meta.Message
	paths    []string
	refuse   map[string]string // message type → error body (HTTP 400)
	audio    string
	fileSize int
}

func newFake(t *testing.T) *fakeMeta {
	t.Helper()
	f := &fakeMeta{refuse: map[string]string{}, audio: "OGG-AUDIO", fileSize: 9}
	f.srv = httptest.NewServer(http.HandlerFunc(f.serve))
	t.Cleanup(f.srv.Close)
	return f
}

func (f *fakeMeta) serve(w http.ResponseWriter, r *http.Request) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if r.Header.Get("Authorization") != "Bearer "+token {
		w.WriteHeader(http.StatusUnauthorized)
		_, _ = io.WriteString(w, `{"error":{"code":190}}`)
		return
	}
	switch {
	case r.Method == http.MethodPost && strings.HasSuffix(r.URL.Path, "/messages"):
		var m meta.Message
		raw, _ := io.ReadAll(r.Body)
		_ = json.Unmarshal(raw, &m)
		f.paths = append(f.paths, r.URL.Path)
		if body, ok := f.refuse[m.Type]; ok {
			w.WriteHeader(http.StatusBadRequest)
			_, _ = io.WriteString(w, body)
			return
		}
		f.sent = append(f.sent, m)
		_, _ = io.WriteString(w, `{"messages":[{"id":"wamid.`+uuid.NewString()+`"}]}`)
	case r.URL.Path == "/v23.0/media-1" && r.URL.Query().Get("phone_number_id") == numberID:
		_, _ = io.WriteString(w, `{"url":"`+f.srv.URL+`/download/media-1","mime_type":"audio/ogg; codecs=opus","file_size":`+itoa(f.fileSize)+`}`)
	case r.URL.Path == "/download/media-1":
		_, _ = io.WriteString(w, f.audio)
	default:
		w.WriteHeader(http.StatusBadRequest)
		_, _ = io.WriteString(w, `{"error":{"code":100}}`)
	}
}

func itoa(n int) string { b, _ := json.Marshal(n); return string(b) }

func (f *fakeMeta) messages() []meta.Message {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]meta.Message(nil), f.sent...)
}

func (f *fakeMeta) messenger() *cloudapi.Messenger {
	return cloudapi.New(meta.New(meta.Config{BaseURL: f.srv.URL, GraphVersion: "v23.0", AccessToken: token}))
}

func TestSendTextAndButtons(t *testing.T) {
	f := newFake(t)
	m := f.messenger()
	ctx := context.Background()
	if id, err := m.SendText(ctx, numberID, customer, "hola"); err != nil || !strings.HasPrefix(id, "wamid.") {
		t.Fatalf("%q %v", id, err)
	}
	long := strings.Repeat("x", 80)
	buttons := []domain.Button{{Label: "Sí, agendar", ID: "ok"}, {Label: "Otra hora que me sirva más", ID: "other"}}
	if _, err := m.SendButtons(ctx, numberID, customer, long, "¿Agendo el corte?", "Booka", buttons); err != nil {
		t.Fatal(err)
	}
	sent := f.messages()
	if len(sent) != 2 || f.paths[0] != "/v23.0/"+numberID+"/messages" {
		t.Fatalf("%d sent, paths %v", len(sent), f.paths)
	}
	if txt := sent[0]; txt.Type != "text" || txt.To != "573001112233" || txt.Text.Body != "hola" {
		t.Errorf("text %+v", txt)
	}
	in := sent[1].Interactive
	if sent[1].Type != "interactive" || in == nil || in.Type != "button" || in.Body.Text != "¿Agendo el corte?" || in.Footer.Text != "Booka" {
		t.Fatalf("interactive %+v", sent[1])
	}
	if utf8.RuneCountInString(in.Header.Text) != 60 || !strings.HasSuffix(in.Header.Text, "…") {
		t.Errorf("header %q", in.Header.Text)
	}
	if len(in.Action.Buttons) != 2 || in.Action.Buttons[0].Reply.ID != "ok" || in.Action.Buttons[0].Type != "reply" ||
		utf8.RuneCountInString(in.Action.Buttons[1].Reply.Title) != 20 {
		t.Errorf("buttons %+v", in.Action.Buttons)
	}
	// More than 3 buttons (a menu) is refused without calling Meta: the text goes instead.
	four := append(slices.Clone(buttons), domain.Button{Label: "c", ID: "c"}, domain.Button{Label: "d", ID: "d"})
	_, err := m.SendButtons(ctx, numberID, customer, "", "menu", "", four)
	if m.Code(err) != application.CodeGatewayRejected || !m.Permanent(err) || len(f.messages()) != 2 {
		t.Errorf("four buttons: %v", err)
	}
	// A request Meta refuses is CodeGatewayRejected; a recipient without WhatsApp is permanent.
	f.refuse["interactive"] = `{"error":{"code":131009}}`
	if _, err := m.SendButtons(ctx, numberID, customer, "", "x", "", buttons); m.Code(err) != application.CodeGatewayRejected {
		t.Errorf("refused buttons: %s", m.Code(err))
	}
	f.refuse["text"] = `{"error":{"code":131026}}`
	if _, err := m.SendText(ctx, numberID, customer, "x"); m.Code(err) != meta.CodeRecipientUnavailable || !m.Permanent(err) {
		t.Errorf("no WhatsApp: %v", err)
	}
	f.refuse["text"] = `{"error":{"code":131047}}`
	if _, err := m.SendText(ctx, numberID, customer, "x"); m.Code(err) != meta.CodeWindowClosed || !m.Permanent(err) {
		t.Errorf("window: %v", err)
	}
	if m.Code(nil) != "" || m.Code(context.DeadlineExceeded) != "TIMEOUT" || m.Code(errors.New("x")) != "ERROR" {
		t.Error("codes")
	}
}

func TestDownloadAudio(t *testing.T) {
	f := newFake(t)
	m := f.messenger()
	ctx := context.Background()
	a, err := m.DownloadAudio(ctx, numberID, json.RawMessage(`{"id":"media-1"}`))
	if err != nil || string(a.Data) != "OGG-AUDIO" || a.MIME != "audio/ogg; codecs=opus" {
		t.Fatalf("%+v %v", a, err)
	}
	// Meta checks the media belongs to the number: another number's id is refused.
	if _, err := m.DownloadAudio(ctx, "999", json.RawMessage(`{"id":"media-1"}`)); err == nil || !m.Permanent(err) {
		t.Errorf("other number: %v", err)
	}
	for _, ref := range []string{`{}`, `{"id":""}`, `"x"`, `{"id":"../me"}`, `{"id":"a?b"}`} {
		if _, err := m.DownloadAudio(ctx, numberID, json.RawMessage(ref)); m.Code(err) != cloudapi.CodeNoMedia {
			t.Errorf("%s: %v", ref, err)
		}
	}
	f.fileSize = 17 << 20
	if _, err := m.DownloadAudio(ctx, numberID, json.RawMessage(`{"id":"media-1"}`)); m.Code(err) != meta.CodeTooLarge {
		t.Errorf("too large: %v", err)
	}
}

type owner struct{ id uuid.UUID }

func (owner) RequirePlatformAdmin(_ context.Context, p identity.Principal) error {
	return identity.CheckPlatformAdmin(p)
}

func (o owner) RequireBusinessRole(_ context.Context, p identity.Principal, _ uuid.UUID, _ ...identity.Role) (identity.Role, error) {
	if p.UserID != o.id {
		return "", errors.New("forbidden")
	}
	return identity.RoleOwner, nil
}

// The assistant answers a Meta channel through the Cloud API: the menu's buttons go as an
// interactive message from the channel's number; Evolution sends nothing.
func TestAssistantRepliesThroughMeta(t *testing.T) {
	f := newFake(t)
	store, evo := assistanttest.NewStore(), assistanttest.NewGateway()
	biz, user := uuid.Must(uuid.NewV7()), uuid.Must(uuid.NewV7())
	svc := application.NewService(application.Deps{
		Store: store, Gateway: evo, Meta: f.messenger(), Clock: clock.NewFixed(time.Date(2026, 12, 17, 15, 0, 0, 0, time.UTC)),
		Config:     application.Config{Enabled: true, MaxInstances: 5, PublicAppURL: "https://app.example.test"},
		Businesses: assistanttest.Businesses{biz: {Name: "Barbería", Slug: "barberia", Open: true}},
		Authz:      owner{user},
	})
	ctx := context.Background()
	// The channel is linked by Evolution's fake and then written as a Meta one (Meta's numbers
	// are linked in M5; its webhook arrives in M3).
	if _, err := svc.Link(ctx, identity.Principal{UserID: user}, biz, application.LinkInput{AcceptTerms: true, TermsVersion: domain.TermsVersion}); err != nil {
		t.Fatal(err)
	}
	evo.Open(domain.InstanceName(biz), "+573009998877")
	if err := svc.ReceiveConnection(ctx, application.ConnectionEvent{Instance: domain.InstanceName(biz), State: domain.GatewayOpen}); err != nil {
		t.Fatal(err)
	}
	if err := svc.ReceiveMessage(ctx, domain.Inbound{Instance: domain.InstanceName(biz), WAMessageID: "wa-1", From: customer, Kind: domain.KindText, Text: "hola"}); err != nil {
		t.Fatal(err)
	}
	c := store.Channels[biz]
	c.Provider, c.Instance, c.PhoneNumberID = domain.ProviderMeta, "", numberID
	store.Channels[biz] = c
	for jobs := store.TakeJobs(); len(jobs) > 0; jobs = store.TakeJobs() {
		for _, j := range jobs {
			var err error
			if j.Kind == "process" {
				err = svc.ProcessConversation(ctx, j.BusinessID, j.ConversationID)
			} else {
				err = svc.SendPending(ctx, j.BusinessID, j.ConversationID)
			}
			if err != nil {
				t.Fatal(err)
			}
		}
	}
	if n := len(evo.Messages()); n != 0 {
		t.Fatalf("Evolution sent %d messages", n)
	}
	sent := f.messages()
	if len(sent) != 2 || sent[0].Type != "text" || sent[1].Type != "interactive" || len(sent[1].Interactive.Action.Buttons) != 3 {
		t.Fatalf("sent %+v", sent)
	}
	for _, p := range f.paths {
		if p != "/v23.0/"+numberID+"/messages" {
			t.Fatalf("sent from %s", p)
		}
	}
	for _, m := range store.Outbound(biz) {
		if m.Status != domain.StatusSent || !strings.HasPrefix(m.WAMessageID, "wamid.") {
			t.Fatalf("outbound %s %s %s", m.Status, m.ErrorCode, m.WAMessageID)
		}
	}
}

func TestMetaNumber(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/v23.0/" + numberID:
			_, _ = io.WriteString(w, `{"id":"`+numberID+`","display_phone_number":"+1 555-170-5984"}`)
		case "/v23.0/403":
			w.WriteHeader(http.StatusForbidden)
			_, _ = io.WriteString(w, `{"error":{"code":200}}`)
		case "/v23.0/500":
			w.WriteHeader(http.StatusInternalServerError)
		default:
			w.WriteHeader(http.StatusBadRequest)
			_, _ = io.WriteString(w, `{"error":{"code":100,"error_subcode":33}}`)
		}
	}))
	t.Cleanup(srv.Close)
	m := cloudapi.New(meta.New(meta.Config{BaseURL: srv.URL, GraphVersion: "v23.0", AccessToken: token}))
	ctx := context.Background()
	if n, err := m.MetaNumber(ctx, numberID); err != nil || n.Phone != "+15551705984" {
		t.Fatalf("%+v %v", n, err)
	}
	for _, id := range []string{"999", "403"} {
		if _, err := m.MetaNumber(ctx, id); !errors.Is(err, application.ErrNotFound) {
			t.Errorf("%s: %v", id, err)
		}
	}
	if _, err := m.MetaNumber(ctx, "500"); err == nil || errors.Is(err, application.ErrNotFound) {
		t.Errorf("meta down: %v", err)
	}
}
