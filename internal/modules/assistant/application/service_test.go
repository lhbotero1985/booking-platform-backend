package application_test

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/lhbotero1985/booking-platform-backend/internal/modules/assistant/application"
	"github.com/lhbotero1985/booking-platform-backend/internal/modules/assistant/application/assistanttest"
	"github.com/lhbotero1985/booking-platform-backend/internal/modules/assistant/domain"
	identity "github.com/lhbotero1985/booking-platform-backend/internal/modules/identity/contract"
	"github.com/lhbotero1985/booking-platform-backend/internal/platform/authz"
	"github.com/lhbotero1985/booking-platform-backend/internal/platform/clock"
)

type roles map[uuid.UUID]map[uuid.UUID]identity.Role // user → business → role

func (roles) RequirePlatformAdmin(_ context.Context, p identity.Principal) error {
	return identity.CheckPlatformAdmin(p)
}

func (r roles) RequireBusinessRole(_ context.Context, p identity.Principal, businessID uuid.UUID, allowed ...identity.Role) (identity.Role, error) {
	role, ok := r[p.UserID][businessID]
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

type env struct {
	svc         *application.Service
	store       *assistanttest.Store
	gw          *assistanttest.Gateway
	clock       *clock.Fixed
	biz, other  uuid.UUID
	owner, prof identity.Principal
	recep       identity.Principal
	notifier    *assistanttest.Notifier
}

const customer = "+573001112233"

func newEnv(t *testing.T, mut func(*application.Config)) *env {
	t.Helper()
	return newEnvWithMeta(t, mut, nil)
}

// newEnvWithMeta builds the env with meta as the messenger of Meta's channels (nil: none).
func newEnvWithMeta(t *testing.T, mut func(*application.Config), meta application.Messenger) *env {
	t.Helper()
	e := &env{
		store: assistanttest.NewStore(), gw: assistanttest.NewGateway(),
		clock: clock.NewFixed(time.Date(2026, 12, 17, 15, 0, 0, 0, time.UTC)),
		biz:   uuid.Must(uuid.NewV7()), other: uuid.Must(uuid.NewV7()),
		owner: identity.Principal{UserID: uuid.Must(uuid.NewV7())}, prof: identity.Principal{UserID: uuid.Must(uuid.NewV7())},
		recep: identity.Principal{UserID: uuid.Must(uuid.NewV7())}, notifier: &assistanttest.Notifier{},
	}
	cfg := application.Config{Enabled: true, MaxInstances: 5, PublicAppURL: "https://app.example.test"}
	if mut != nil {
		mut(&cfg)
	}
	e.svc = application.NewService(application.Deps{
		Store: e.store, Gateway: e.gw, Meta: meta, Clock: e.clock, Config: cfg, Notifier: e.notifier,
		Team: assistanttest.Team{e.biz: {e.owner.UserID: "Ana Dueña", e.prof.UserID: "Pedro Barbero", e.recep.UserID: "Rita  Recepción"}},
		Businesses: assistanttest.Businesses{
			e.biz:   {Name: "Barbería Don Pepe", Slug: "don-pepe", Open: true},
			e.other: {Name: "Spa Otro", Slug: "spa-otro", Open: true},
		},
		Authz: roles{
			e.owner.UserID: {e.biz: identity.RoleOwner, e.other: identity.RoleOwner},
			e.prof.UserID:  {e.biz: identity.RoleProfessional},
			e.recep.UserID: {e.biz: identity.RoleReception},
		},
	})
	return e
}

var terms = application.LinkInput{AcceptTerms: true, TermsVersion: domain.TermsVersion}

// connect links the business's number and reports it open.
func (e *env) connect(t *testing.T, biz uuid.UUID) {
	t.Helper()
	ctx := context.Background()
	if _, err := e.svc.Link(ctx, e.owner, biz, terms); err != nil {
		t.Fatal(err)
	}
	e.gw.Open(domain.InstanceName(biz), "+573009998877")
	if err := e.svc.ReceiveConnection(ctx, application.ConnectionEvent{Instance: domain.InstanceName(biz), State: domain.GatewayOpen}); err != nil {
		t.Fatal(err)
	}
}

// receive delivers an inbound message and runs the jobs it queues (turns and sends).
func (e *env) receive(t *testing.T, biz uuid.UUID, id, from string, kind domain.MessageKind, text string) {
	t.Helper()
	ctx := context.Background()
	if err := e.svc.ReceiveMessage(ctx, domain.Inbound{Instance: domain.InstanceName(biz), WAMessageID: id, From: from, Kind: kind, Text: text}); err != nil {
		t.Fatal(err)
	}
	e.runJobs(t)
}

func (e *env) runJobs(t *testing.T) {
	t.Helper()
	ctx := context.Background()
	for jobs := e.store.TakeJobs(); len(jobs) > 0; jobs = e.store.TakeJobs() {
		for _, j := range jobs {
			var err error
			switch j.Kind {
			case "process":
				err = e.svc.ProcessConversation(ctx, j.BusinessID, j.ConversationID)
			case "notify":
				err = e.svc.NotifyHandoff(ctx, j.BusinessID, j.ConversationID)
			default:
				err = e.svc.SendPending(ctx, j.BusinessID, j.ConversationID)
			}
			if err != nil {
				t.Fatal(err)
			}
		}
	}
}

func TestLinkRequiresOwnerAndTerms(t *testing.T) {
	e := newEnv(t, nil)
	ctx := context.Background()
	if _, err := e.svc.Link(ctx, e.prof, e.biz, terms); !errors.Is(err, authz.ErrForbidden) {
		t.Fatalf("professional: %v", err)
	}
	if _, err := e.svc.Link(ctx, identity.Principal{UserID: uuid.New()}, e.biz, terms); !errors.Is(err, authz.ErrNotFound) {
		t.Fatalf("stranger: %v", err)
	}
	var verr *application.ValidationError
	if _, err := e.svc.Link(ctx, e.owner, e.biz, application.LinkInput{TermsVersion: domain.TermsVersion}); !errors.As(err, &verr) || verr.Fields[0].Code != application.CodeTermsRequired {
		t.Fatalf("no terms: %v", err)
	}
	if _, err := e.svc.Link(ctx, e.owner, e.biz, application.LinkInput{AcceptTerms: true, TermsVersion: "v0"}); !errors.As(err, &verr) || verr.Fields[0].Code != application.CodeTermsVersion {
		t.Fatalf("old terms: %v", err)
	}
	in := terms
	in.PhoneNumber = "3001112233"
	if _, err := e.svc.Link(ctx, e.owner, e.biz, in); !errors.As(err, &verr) || verr.Fields[0].Code != application.CodeInvalidPhone {
		t.Fatalf("bad phone: %v", err)
	}
	if len(e.store.Channels) != 0 || len(e.gw.Instances) != 0 {
		t.Fatal("a refused link left something behind")
	}
}

func TestLinkFlow(t *testing.T) {
	e := newEnv(t, nil)
	ctx := context.Background()
	in := terms
	in.PhoneNumber = "+573009998877"
	res, err := e.svc.Link(ctx, e.owner, e.biz, in)
	if err != nil {
		t.Fatal(err)
	}
	name := domain.InstanceName(e.biz)
	if res.QR == "" || res.PairingCode == "" || res.Channel.Status != string(domain.ChannelLinking) {
		t.Fatalf("link result %+v", res)
	}
	if _, ok := e.gw.Instances[name]; !ok || e.gw.Webhooks[name] != 1 {
		t.Fatal("instance not created or webhook not set")
	}
	c := e.store.Channels[e.biz]
	if c.TermsAcceptedBy != e.owner.UserID || c.TermsVersion != domain.TermsVersion || len(e.store.Audits) != 1 {
		t.Fatalf("terms not recorded: %+v", c)
	}
	// The team sees it linking until the phone is linked; GET asks the gateway meanwhile.
	v, err := e.svc.Channel(ctx, e.prof, e.biz)
	if err != nil || v.Status != string(domain.ChannelLinking) {
		t.Fatalf("view %+v %v", v, err)
	}
	e.gw.Open(name, "+573009998877")
	v, err = e.svc.Channel(ctx, e.prof, e.biz)
	if err != nil || v.Status != string(domain.ChannelConnected) || v.Phone != "+573009998877" || v.LinkedAt.IsZero() {
		t.Fatalf("view after linking %+v %v", v, err)
	}
	if _, err := e.svc.Link(ctx, e.owner, e.biz, terms); !errors.Is(err, application.ErrAlreadyLinked) {
		t.Fatalf("second link: %v", err)
	}
	// Switch off and on; then unlink.
	if v, err = e.svc.SetEnabled(ctx, e.owner, e.biz, false); err != nil || v.Enabled {
		t.Fatalf("switch off %+v %v", v, err)
	}
	if _, err := e.svc.SetEnabled(ctx, e.prof, e.biz, true); !errors.Is(err, authz.ErrForbidden) {
		t.Fatalf("professional switch: %v", err)
	}
	if err := e.svc.Unlink(ctx, e.owner, e.biz); err != nil {
		t.Fatal(err)
	}
	if _, ok := e.gw.Instances[name]; ok || e.store.Channels[e.biz].Status != domain.ChannelRemoved {
		t.Fatal("unlink kept the instance")
	}
	if v, _ = e.svc.Channel(ctx, e.owner, e.biz); v.Status != application.StatusUnlinked {
		t.Fatalf("after unlink %+v", v)
	}
	if err := e.svc.Unlink(ctx, e.owner, e.biz); !errors.Is(err, application.ErrNotLinked) {
		t.Fatalf("second unlink: %v", err)
	}
	// Linking again after removing works and turns the assistant on.
	if _, err := e.svc.Link(ctx, e.owner, e.biz, terms); err != nil || !e.store.Channels[e.biz].Enabled {
		t.Fatalf("relink: %v", err)
	}
}

func TestLinkCapacityAndSwitch(t *testing.T) {
	e := newEnv(t, func(c *application.Config) { c.MaxInstances = 1 })
	ctx := context.Background()
	if _, err := e.svc.Link(ctx, e.owner, e.biz, terms); err != nil {
		t.Fatal(err)
	}
	if _, err := e.svc.Link(ctx, e.owner, e.other, terms); !errors.Is(err, application.ErrCapacity) {
		t.Fatalf("over capacity: %v", err)
	}
	// Restarting a link that is under way does not count twice.
	if _, err := e.svc.Link(ctx, e.owner, e.biz, terms); err != nil {
		t.Fatalf("relink under way: %v", err)
	}
	off := newEnv(t, func(c *application.Config) { c.Enabled = false })
	if _, err := off.svc.Link(ctx, off.owner, off.biz, terms); !errors.Is(err, application.ErrDisabled) {
		t.Fatalf("platform off: %v", err)
	}
	if v, _ := off.svc.Channel(ctx, off.owner, off.biz); v.Available || v.Status != application.StatusUnlinked {
		t.Fatalf("view when off %+v", v)
	}
}

func TestLinkGatewayFailure(t *testing.T) {
	e := newEnv(t, nil)
	e.gw.Fail["connect"] = &assistanttest.GatewayError{Code: "UNREACHABLE"}
	if _, err := e.svc.Link(context.Background(), e.owner, e.biz, terms); !errors.Is(err, application.ErrGateway) {
		t.Fatalf("gateway down: %v", err)
	}
	if e.store.Channels[e.biz].Status != domain.ChannelLinking {
		t.Fatal("the channel must stay LINKING so the owner can retry")
	}
}

func TestFirstMessageGetsNoticeThenMenu(t *testing.T) {
	e := newEnv(t, nil)
	e.connect(t, e.biz)
	e.receive(t, e.biz, "wa-1", customer, domain.KindText, "hola")
	sent := e.gw.Messages()
	if len(sent) != 2 {
		t.Fatalf("sent %d messages", len(sent))
	}
	if !strings.Contains(sent[0].Text, domain.PrivacyEmail) || sent[0].To != customer || sent[0].Instance != domain.InstanceName(e.biz) {
		t.Fatalf("first message is not the notice: %+v", sent[0])
	}
	if len(sent[1].Buttons) != 3 || sent[1].Title != "Barbería Don Pepe" {
		t.Fatalf("second message is not the menu: %+v", sent[1])
	}
	c := e.store.Contacts[e.biz.String()+"|"+customer]
	if c.NoticeVersion != domain.NoticeVersion || c.NoticeSentAt.IsZero() {
		t.Fatalf("notice not recorded: %+v", c)
	}
	// The same WhatsApp message again (Evolution retries) is stored once and not answered twice.
	e.receive(t, e.biz, "wa-1", customer, domain.KindText, "hola")
	if n := len(e.gw.Messages()); n != 2 {
		t.Fatalf("a retried event was answered again: %d", n)
	}
	// Next message: the menu only (the notice goes once per number).
	e.receive(t, e.biz, "wa-2", customer, domain.KindButton, domain.ButtonServices)
	sent = e.gw.Messages()
	if len(sent) != 3 || !strings.Contains(sent[2].Text, "https://app.example.test/don-pepe") {
		t.Fatalf("services answer: %+v", sent[len(sent)-1])
	}
	for _, m := range e.store.Outbound(e.biz) {
		if m.Status != domain.StatusSent || m.WAMessageID == "" {
			t.Fatalf("outbound not marked sent: %+v", m)
		}
	}
}

func TestHumanAndStop(t *testing.T) {
	e := newEnv(t, nil)
	e.connect(t, e.biz)
	e.receive(t, e.biz, "wa-1", customer, domain.KindText, "hola")
	e.receive(t, e.biz, "wa-2", customer, domain.KindText, "HUMANO")
	sent := e.gw.Messages()
	if !strings.Contains(sent[len(sent)-1].Text, "equipo") {
		t.Fatalf("human answer: %q", sent[len(sent)-1].Text)
	}
	n := len(sent)
	e.receive(t, e.biz, "wa-3", customer, domain.KindText, "¿a qué hora abren?")
	if len(e.gw.Messages()) != n {
		t.Fatal("the assistant answered a conversation handed to the team")
	}
	// STOP still works while the team has it; afterwards nothing is answered until INICIAR.
	e.receive(t, e.biz, "wa-4", customer, domain.KindText, "stop")
	if len(e.gw.Messages()) != n+1 {
		t.Fatal("STOP not confirmed")
	}
	// The idle conversation closes; a new one is not answered while opted out.
	e.clock.Advance(25 * time.Hour)
	if err := e.svc.Retention(context.Background()); err != nil {
		t.Fatal(err)
	}
	e.receive(t, e.biz, "wa-5", customer, domain.KindText, "hola")
	if len(e.gw.Messages()) != n+1 {
		t.Fatal("answered an opted-out number")
	}
	e.receive(t, e.biz, "wa-6", customer, domain.KindText, "INICIAR")
	sent = e.gw.Messages()
	if len(sent) != n+2 || len(sent[len(sent)-1].Buttons) != 3 {
		t.Fatalf("INICIAR must answer with the menu: %+v", sent[len(sent)-1])
	}
}

func TestMessagesDropped(t *testing.T) {
	ctx := context.Background()
	t.Run("not linked", func(t *testing.T) {
		e := newEnv(t, nil)
		e.receive(t, e.biz, "wa-1", customer, domain.KindText, "hola")
		if len(e.store.Messages) != 0 {
			t.Fatal("stored a message of a business without a number")
		}
	})
	t.Run("allowlist", func(t *testing.T) {
		e := newEnv(t, func(c *application.Config) { c.Allowlist = []string{"+573000000000"} })
		e.connect(t, e.biz)
		e.receive(t, e.biz, "wa-1", customer, domain.KindText, "hola")
		if len(e.store.Messages) != 0 {
			t.Fatal("stored a number outside the allowlist")
		}
	})
	t.Run("switched off by the owner", func(t *testing.T) {
		e := newEnv(t, nil)
		e.connect(t, e.biz)
		if _, err := e.svc.SetEnabled(ctx, e.owner, e.biz, false); err != nil {
			t.Fatal(err)
		}
		e.receive(t, e.biz, "wa-1", customer, domain.KindText, "hola")
		if len(e.store.Messages) != 0 {
			t.Fatal("stored a message while switched off")
		}
	})
	t.Run("another business's instance name", func(t *testing.T) {
		e := newEnv(t, nil)
		e.connect(t, e.biz)
		e.receive(t, e.other, "wa-1", customer, domain.KindText, "hola")
		if len(e.store.Messages) != 0 {
			t.Fatal("stored a message for a business without a number")
		}
	})
	t.Run("closed business is not answered", func(t *testing.T) {
		e := newEnv(t, nil)
		e.connect(t, e.biz)
		e2 := application.NewService(application.Deps{Store: e.store, Gateway: e.gw, Clock: e.clock,
			Config:     application.Config{Enabled: true, MaxInstances: 5},
			Businesses: assistanttest.Businesses{e.biz: {Name: "Cerrado", Open: false}}})
		if err := e2.ReceiveMessage(ctx, domain.Inbound{Instance: domain.InstanceName(e.biz), WAMessageID: "wa-1", From: customer, Kind: domain.KindText, Text: "hola"}); err != nil {
			t.Fatal(err)
		}
		for _, j := range e.store.TakeJobs() {
			if err := e2.ProcessConversation(ctx, j.BusinessID, j.ConversationID); err != nil {
				t.Fatal(err)
			}
		}
		if len(e.store.Outbound(e.biz)) != 0 {
			t.Fatal("answered for a closed business")
		}
	})
}

func TestConversationsAreIsolatedByBusiness(t *testing.T) {
	e := newEnv(t, nil)
	e.connect(t, e.biz)
	e.connect(t, e.other)
	e.receive(t, e.biz, "same-id", customer, domain.KindText, "hola")
	e.receive(t, e.other, "same-id", customer, domain.KindText, "hola")
	var a, b int
	for _, s := range e.gw.Messages() {
		switch s.Instance {
		case domain.InstanceName(e.biz):
			a++
		case domain.InstanceName(e.other):
			b++
		}
	}
	if a != 2 || b != 2 || len(e.store.Conversations) != 2 {
		t.Fatalf("each business answers its own conversation: %d %d %d", a, b, len(e.store.Conversations))
	}
}

func TestSendFallbackAndFailures(t *testing.T) {
	e := newEnv(t, nil)
	e.connect(t, e.biz)
	e.gw.Fail["buttons"] = &assistanttest.GatewayError{Code: application.CodeGatewayRejected}
	e.receive(t, e.biz, "wa-1", customer, domain.KindText, "hola")
	sent := e.gw.Messages()
	if len(sent) != 2 || len(sent[1].Buttons) != 0 || !strings.Contains(sent[1].Text, "1️⃣") {
		t.Fatalf("refused buttons must go as text with the numbers: %+v", sent)
	}
	// A transient failure is retried by the job; a permanent one is FAILED.
	e.gw.Fail["text"] = &assistanttest.GatewayError{Code: "UNREACHABLE"}
	ctx := context.Background()
	if err := e.svc.ReceiveMessage(ctx, domain.Inbound{Instance: domain.InstanceName(e.biz), WAMessageID: "wa-2", From: customer, Kind: domain.KindAudio}); err != nil {
		t.Fatal(err)
	}
	var sendErr error
	for _, j := range e.store.TakeJobs() {
		if j.Kind == "process" {
			if err := e.svc.ProcessConversation(ctx, j.BusinessID, j.ConversationID); err != nil {
				t.Fatal(err)
			}
		}
	}
	for _, j := range e.store.TakeJobs() {
		sendErr = e.svc.SendPending(ctx, j.BusinessID, j.ConversationID)
	}
	if sendErr == nil {
		t.Fatal("a transient failure must return an error so the job is retried")
	}
	e.gw.Fail["text"] = &assistanttest.GatewayError{Code: "RECIPIENT_UNAVAILABLE", Permanent: true}
	conv := e.store.Outbound(e.biz)[len(e.store.Outbound(e.biz))-1].ConversationID
	if err := e.svc.SendPending(ctx, e.biz, conv); err != nil {
		t.Fatal(err)
	}
	last := e.store.Outbound(e.biz)[len(e.store.Outbound(e.biz))-1]
	if last.Status != domain.StatusFailed || last.ErrorCode != "RECIPIENT_UNAVAILABLE" {
		t.Fatalf("permanent failure: %+v", last)
	}
}

func TestMonitorAndRetention(t *testing.T) {
	e := newEnv(t, nil)
	ctx := context.Background()
	e.connect(t, e.biz)
	// An orphan instance of a business (e.g. an unlink whose deletion failed) is deleted; the
	// Booka number's instance is never touched.
	orphan := domain.InstanceName(e.other)
	e.gw.Instances[orphan] = application.GatewayInstance{Name: orphan, State: domain.GatewayClose}
	e.gw.Instances["booka"] = application.GatewayInstance{Name: "booka", State: domain.GatewayOpen}
	// The business's phone dropped.
	e.gw.Instances[domain.InstanceName(e.biz)] = application.GatewayInstance{Name: domain.InstanceName(e.biz), State: domain.GatewayClose}
	if err := e.svc.MonitorChannels(ctx); err != nil {
		t.Fatal(err)
	}
	if e.store.Channels[e.biz].Status != domain.ChannelDisconnected {
		t.Fatalf("status = %s", e.store.Channels[e.biz].Status)
	}
	if _, ok := e.gw.Instances[orphan]; ok {
		t.Fatal("orphan instance kept")
	}
	if _, ok := e.gw.Instances["booka"]; !ok {
		t.Fatal("the Booka number's instance was deleted")
	}
	if e.gw.Webhooks[domain.InstanceName(e.biz)] < 2 {
		t.Fatal("the monitor must keep the webhook configured")
	}
	// Retention: 90 days.
	e.gw.Open(domain.InstanceName(e.biz), "+573009998877")
	if err := e.svc.MonitorChannels(ctx); err != nil {
		t.Fatal(err)
	}
	e.receive(t, e.biz, "wa-1", customer, domain.KindText, "hola")
	if len(e.store.Messages) == 0 {
		t.Fatal("no messages")
	}
	e.clock.Advance(91 * 24 * time.Hour)
	if err := e.svc.Retention(ctx); err != nil {
		t.Fatal(err)
	}
	if len(e.store.Messages) != 0 {
		t.Fatalf("%d messages older than 90 days kept", len(e.store.Messages))
	}
}

// The owner first asks for a QR and then for a pairing code (found in the local test against
// QA's Evolution, 2026-12-17): Evolution gives no code while the QR session is open, so the
// instance is created again for the number. It is never logged out: Evolution would then never
// reconnect it by itself, neither right after the pairing nor after WhatsApp's drops.
func TestLinkPairingCodeAfterQR(t *testing.T) {
	e := newEnv(t, nil)
	ctx := context.Background()
	name := domain.InstanceName(e.biz)
	res, err := e.svc.Link(ctx, e.owner, e.biz, terms)
	if err != nil || res.QR == "" || res.PairingCode != "" {
		t.Fatalf("QR link %+v %v", res, err)
	}
	in := terms
	in.PhoneNumber = "+573009998877"
	res, err = e.svc.Link(ctx, e.owner, e.biz, in)
	if err != nil || res.PairingCode == "" {
		t.Fatalf("code after QR %+v %v", res, err)
	}
	if e.gw.Resets[name] != 1 || e.gw.Logouts[name] != 0 || e.gw.Webhooks[name] != 1 {
		t.Fatalf("resets=%d logouts=%d webhooks=%d, want 1, 0, 1", e.gw.Resets[name], e.gw.Logouts[name], e.gw.Webhooks[name])
	}
	// Asked again while that code is valid: the same session, no second reset.
	if res, err = e.svc.Link(ctx, e.owner, e.biz, in); err != nil || res.PairingCode == "" || e.gw.Resets[name] != 1 {
		t.Fatalf("code again %+v %v resets=%d", res, err, e.gw.Resets[name])
	}
	// The phone accepts the code; WhatsApp drops the connection later: Evolution reconnects it.
	e.gw.Open(name, "+573009998877")
	e.gw.Drop(name)
	if st := e.gw.Instances[name].State; st != domain.GatewayOpen {
		t.Fatalf("after a drop the instance is %s: it must reconnect by itself", st)
	}
}

// The gateway fails to create the instance again: the owner gets a gateway error and can retry.
func TestLinkPairingCodeResetFails(t *testing.T) {
	e := newEnv(t, nil)
	ctx := context.Background()
	if _, err := e.svc.Link(ctx, e.owner, e.biz, terms); err != nil {
		t.Fatal(err)
	}
	e.gw.Fail["reset"] = errors.New("boom")
	in := terms
	in.PhoneNumber = "+573009998877"
	if _, err := e.svc.Link(ctx, e.owner, e.biz, in); !errors.Is(err, application.ErrGateway) {
		t.Fatalf("reset failure: %v", err)
	}
	delete(e.gw.Fail, "reset")
	if res, err := e.svc.Link(ctx, e.owner, e.biz, in); err != nil || res.PairingCode == "" {
		t.Fatalf("retry %+v %v", res, err)
	}
}

// A phone that is already linked (the webhook has not arrived yet) is never logged out to give a
// code: the channel is recorded as connected.
func TestLinkPairingCodeNeverLogsOutALinkedPhone(t *testing.T) {
	e := newEnv(t, nil)
	ctx := context.Background()
	name := domain.InstanceName(e.biz)
	if _, err := e.svc.Link(ctx, e.owner, e.biz, terms); err != nil {
		t.Fatal(err)
	}
	e.gw.Open(name, "+573009998877")
	in := terms
	in.PhoneNumber = "+573009998877"
	if _, err := e.svc.Link(ctx, e.owner, e.biz, in); !errors.Is(err, application.ErrAlreadyLinked) {
		t.Fatalf("link of a linked phone: %v", err)
	}
	if e.gw.Logouts[name] != 0 || e.gw.Resets[name] != 0 || e.store.Channels[e.biz].Status != domain.ChannelConnected {
		t.Fatalf("logouts=%d resets=%d status=%s", e.gw.Logouts[name], e.gw.Resets[name], e.store.Channels[e.biz].Status)
	}
}

// After the phone accepts the code, Evolution may leave the instance closed (restart 515 skipped):
// while the owner is linking, asking for the state reopens the saved session; a linked or
// unlinked channel is never reconnected this way.
func TestChannelReconnectsWhileLinking(t *testing.T) {
	e := newEnv(t, nil)
	ctx := context.Background()
	name := domain.InstanceName(e.biz)
	in := terms
	in.PhoneNumber = "+573009998877"
	if _, err := e.svc.Link(ctx, e.owner, e.biz, in); err != nil {
		t.Fatal(err)
	}
	before := e.gw.Connects[name]
	e.gw.Close(name)
	v, err := e.svc.Channel(ctx, e.owner, e.biz)
	if err != nil || v.Status != string(domain.ChannelLinking) || e.gw.Connects[name] != before+1 {
		t.Fatalf("reconnect: %+v %v connects=%d", v, err, e.gw.Connects[name]-before)
	}
	if e.gw.Instances[name].State != domain.GatewayConnecting {
		t.Fatalf("state after reconnect %s", e.gw.Instances[name].State)
	}
	e.gw.Open(name, "+573009998877")
	if v, err = e.svc.Channel(ctx, e.owner, e.biz); err != nil || v.Status != string(domain.ChannelConnected) {
		t.Fatalf("linked: %+v %v", v, err)
	}
	// Linked, then the phone drops: DISCONNECTED, and GET does not reconnect it.
	e.gw.Close(name)
	before = e.gw.Connects[name]
	if err := e.svc.ReceiveConnection(ctx, application.ConnectionEvent{Instance: name, State: domain.GatewayClose}); err != nil {
		t.Fatal(err)
	}
	if v, err = e.svc.Channel(ctx, e.owner, e.biz); err != nil || v.Status != string(domain.ChannelDisconnected) || e.gw.Connects[name] != before {
		t.Fatalf("disconnected: %+v %v connects=%d", v, err, e.gw.Connects[name]-before)
	}
}

// A linked number that Evolution left closed without reconnecting it (found on QA, 2026-12-17:
// the phone said linked and no message arrived) is reopened by the monitor with its saved
// session; one that stays closed is not reopened again, and one closed by the phone (the
// webhook already said so) is never reopened.
func TestMonitorReopensAClosedNumber(t *testing.T) {
	e := newEnv(t, nil)
	ctx := context.Background()
	name := domain.InstanceName(e.biz)
	e.connect(t, e.biz)
	linkedAt := e.store.Channels[e.biz].LinkedAt
	e.gw.Close(name)
	before := e.gw.Connects[name]
	if err := e.svc.MonitorChannels(ctx); err != nil {
		t.Fatal(err)
	}
	if e.gw.Connects[name] != before+1 || e.store.Channels[e.biz].Status != domain.ChannelDisconnected {
		t.Fatalf("reopen: connects=%d status=%s", e.gw.Connects[name]-before, e.store.Channels[e.biz].Status)
	}
	// The session opens again: Evolution's event marks it connected.
	e.gw.Open(name, "+573009998877")
	if err := e.svc.ReceiveConnection(ctx, application.ConnectionEvent{Instance: name, State: domain.GatewayOpen}); err != nil {
		t.Fatal(err)
	}
	if c := e.store.Channels[e.biz]; c.Status != domain.ChannelConnected || c.LinkedAt.IsZero() || c.LinkedAt.Before(linkedAt) {
		t.Fatalf("after reopening: %s %v", c.Status, c.LinkedAt)
	}
	// Closed again and the reopening does not work: reopened once, then left to the owner.
	e.gw.Close(name)
	before = e.gw.Connects[name]
	for range 2 {
		if err := e.svc.MonitorChannels(ctx); err != nil {
			t.Fatal(err)
		}
		e.gw.Close(name)
	}
	if e.gw.Connects[name] != before+1 || e.store.Channels[e.biz].Status != domain.ChannelDisconnected {
		t.Fatalf("second drop: connects=%d status=%s", e.gw.Connects[name]-before, e.store.Channels[e.biz].Status)
	}
	// A disconnection the webhook reported (the phone unlinked Booka) is never reopened.
	e2 := newEnv(t, nil)
	e2.connect(t, e2.biz)
	name2 := domain.InstanceName(e2.biz)
	e2.gw.Close(name2)
	if err := e2.svc.ReceiveConnection(ctx, application.ConnectionEvent{Instance: name2, State: domain.GatewayClose}); err != nil {
		t.Fatal(err)
	}
	before = e2.gw.Connects[name2]
	if err := e2.svc.MonitorChannels(ctx); err != nil {
		t.Fatal(err)
	}
	if e2.gw.Connects[name2] != before {
		t.Fatalf("a number the phone unlinked was reopened")
	}
}

// INICIAR takes the conversation back from the team: the menu it shows answers (found on the
// phone, 2026-12-17: HUMAN → STOP → INICIAR showed a menu whose buttons got no answer).
func TestStartResumesTheAssistant(t *testing.T) {
	for _, stop := range []bool{true, false} {
		e := newEnv(t, nil)
		e.connect(t, e.biz)
		e.receive(t, e.biz, "wa-1", customer, domain.KindText, "hola")
		e.receive(t, e.biz, "wa-2", customer, domain.KindButton, domain.ButtonHuman)
		if stop {
			e.receive(t, e.biz, "wa-3", customer, domain.KindText, "STOP")
		}
		e.receive(t, e.biz, "wa-4", customer, domain.KindText, "INICIAR")
		sent := e.gw.Messages()
		if len(sent[len(sent)-1].Buttons) != 3 {
			t.Fatalf("stop=%v: INICIAR must answer with the menu: %+v", stop, sent[len(sent)-1])
		}
		n := len(sent)
		e.receive(t, e.biz, "wa-5", customer, domain.KindButton, domain.ButtonServices)
		sent = e.gw.Messages()
		if len(sent) != n+1 || !strings.Contains(sent[n].Text, "servicios") {
			t.Fatalf("stop=%v: the menu after INICIAR did not answer: %+v", stop, sent[n:])
		}
	}
}
