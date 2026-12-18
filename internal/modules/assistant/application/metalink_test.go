package application_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/lhbotero1985/booking-platform-backend/internal/modules/assistant/application"
	"github.com/lhbotero1985/booking-platform-backend/internal/modules/assistant/application/assistanttest"
	"github.com/lhbotero1985/booking-platform-backend/internal/modules/assistant/domain"
	identity "github.com/lhbotero1985/booking-platform-backend/internal/modules/identity/contract"
	"github.com/lhbotero1985/booking-platform-backend/internal/platform/authz"
)

// metaNumbers are the numbers of Booka's fake Meta account.
type metaNumbers struct {
	phones map[string]string
	err    error
}

func (m metaNumbers) MetaNumber(_ context.Context, id string) (application.MetaNumber, error) {
	if m.err != nil {
		return application.MetaNumber{}, m.err
	}
	p, ok := m.phones[id]
	if !ok {
		return application.MetaNumber{}, application.ErrNotFound
	}
	return application.MetaNumber{Phone: p}, nil
}

// newMetaEnv is an env whose Meta account has metaNumberID (and a second number).
func newMetaEnv(t *testing.T, nums application.MetaNumbers) (*env, *assistanttest.Gateway) {
	t.Helper()
	meta := assistanttest.NewGateway()
	e := newEnvWithMeta(t, nil, meta)
	e.svc = application.NewService(application.Deps{
		Store: e.store, Gateway: e.gw, Meta: meta, MetaNumbers: nums, Clock: e.clock, Notifier: e.notifier,
		Config: application.Config{Enabled: true, MaxInstances: 5, PublicAppURL: "https://app.example.test", BookaNumberID: bookaNumberID},
		Team:   assistanttest.Team{e.biz: {e.owner.UserID: "Ana Dueña"}},
		Businesses: assistanttest.Businesses{
			e.biz:   {Name: "Barbería Don Pepe", Slug: "don-pepe", Open: true},
			e.other: {Name: "Spa Otro", Slug: "spa-otro", Open: true},
		},
		Authz: roles{e.owner.UserID: {e.biz: identity.RoleOwner, e.other: identity.RoleOwner}},
	})
	return e, meta
}

// bookaNumberID is Booka's notifications number in these tests.
const bookaNumberID = "100000000000009"

var admin = identity.Principal{UserID: uuid.Must(uuid.NewV7()), IsPlatformAdmin: true}

// BOT7 M5 (ADR-0041 §5): only Booka's team links a number of its Meta account; Meta is asked for
// it; it serves at once; it is audited; a number serves one business at a time.
func TestLinkMetaNumber(t *testing.T) {
	nums := metaNumbers{phones: map[string]string{metaNumberID: "+15551705984", "100000000000002": "+15551705985"}}
	e, meta := newMetaEnv(t, nums)
	ctx := context.Background()
	in := application.MetaLinkInput{PhoneNumberID: metaNumberID, WABAID: "200000000000002"}

	if _, err := e.svc.LinkMetaNumber(ctx, e.owner, e.biz, in); !errors.Is(err, authz.ErrForbidden) {
		t.Fatalf("owner: %v", err)
	}
	var verr *application.ValidationError
	for _, bad := range []application.MetaLinkInput{{PhoneNumberID: "+15551705984"}, {PhoneNumberID: ""}, {PhoneNumberID: "1", WABAID: "x"}} {
		if _, err := e.svc.LinkMetaNumber(ctx, admin, e.biz, bad); !errors.As(err, &verr) || verr.Fields[0].Code != application.CodeInvalidID {
			t.Errorf("%+v: %v", bad, err)
		}
	}
	if _, err := e.svc.LinkMetaNumber(ctx, admin, e.biz, application.MetaLinkInput{PhoneNumberID: "999"}); !errors.As(err, &verr) ||
		verr.Fields[0].Code != application.CodeUnknownMetaNumber {
		t.Fatalf("unknown number: %v", err)
	}
	// Booka's notifications number: its messages never reach the assistant.
	if _, err := e.svc.LinkMetaNumber(ctx, admin, e.biz, application.MetaLinkInput{PhoneNumberID: bookaNumberID}); !errors.As(err, &verr) ||
		verr.Fields[0].Code != application.CodeBookaNumber {
		t.Fatalf("Booka's number: %v", err)
	}
	if _, err := e.svc.LinkMetaNumber(ctx, admin, uuid.Must(uuid.NewV7()), in); !errors.Is(err, application.ErrNotFound) {
		t.Fatalf("unknown business: %v", err)
	}

	v, err := e.svc.LinkMetaNumber(ctx, admin, e.biz, in)
	if err != nil || v.Status != string(domain.ChannelConnected) || v.Phone != "+15551705984" || !v.Enabled {
		t.Fatalf("%+v %v", v, err)
	}
	c := e.store.Channels[e.biz]
	if c.Provider != domain.ProviderMeta || c.PhoneNumberID != metaNumberID || c.WABAID != in.WABAID || c.Instance != "" ||
		c.TermsAcceptedBy != admin.UserID || c.TermsVersion != domain.MetaTermsVersion || !c.Serves() {
		t.Fatalf("channel %+v", c)
	}
	last := e.store.Audits[len(e.store.Audits)-1]
	if last.Action != application.AuditMetaLinked || last.Metadata["phone_number_id"] != metaNumberID {
		t.Fatalf("audit %+v", last)
	}
	// Again: nothing changes; no Evolution instance was created.
	if _, err := e.svc.LinkMetaNumber(ctx, admin, e.biz, in); err != nil || len(e.gw.Instances) != 0 {
		t.Fatalf("again: %v, instances %d", err, len(e.gw.Instances))
	}
	// Another number for the same business, or the same number for another business, is refused.
	if _, err := e.svc.LinkMetaNumber(ctx, admin, e.biz, application.MetaLinkInput{PhoneNumberID: "100000000000002"}); !errors.Is(err, application.ErrAlreadyLinked) {
		t.Fatalf("second number: %v", err)
	}
	if _, err := e.svc.LinkMetaNumber(ctx, admin, e.other, in); !errors.Is(err, application.ErrNumberInUse) {
		t.Fatalf("number in use: %v", err)
	}
	// The customers' messages reach it and are answered through Meta.
	if err := e.svc.ReceiveMessage(ctx, domain.Inbound{PhoneNumberID: metaNumberID, WAMessageID: "wamid.1", From: customer, Kind: domain.KindText, Text: "hola"}); err != nil {
		t.Fatal(err)
	}
	e.runJobs(t)
	if len(meta.Messages()) == 0 {
		t.Fatal("no reply through Meta")
	}
	// Once unlinked, the number can serve another business.
	if err := e.svc.Unlink(ctx, e.owner, e.biz); err != nil {
		t.Fatal(err)
	}
	if _, err := e.svc.LinkMetaNumber(ctx, admin, e.other, in); err != nil {
		t.Fatalf("number freed: %v", err)
	}
}

func TestLinkMetaNumberRefusals(t *testing.T) {
	ctx := context.Background()
	in := application.MetaLinkInput{PhoneNumberID: metaNumberID}
	// A business linked by Evolution unlinks it first.
	e, _ := newMetaEnv(t, metaNumbers{phones: map[string]string{metaNumberID: "+15551705984"}})
	e.connect(t, e.biz)
	if _, err := e.svc.LinkMetaNumber(ctx, admin, e.biz, in); !errors.Is(err, application.ErrAlreadyLinked) {
		t.Fatalf("over Evolution: %v", err)
	}
	// After the unlink the old instance is left to the monitor and the channel is Meta's.
	if err := e.svc.Unlink(ctx, e.owner, e.biz); err != nil {
		t.Fatal(err)
	}
	if _, err := e.svc.LinkMetaNumber(ctx, admin, e.biz, in); err != nil || e.store.Channels[e.biz].Instance != "" {
		t.Fatalf("after unlink: %v %+v", err, e.store.Channels[e.biz])
	}
	// Meta not answering is a gateway failure; without Meta there is nothing to link.
	g, _ := newMetaEnv(t, metaNumbers{err: &assistanttest.GatewayError{Code: "PROVIDER_ERROR"}})
	if _, err := g.svc.LinkMetaNumber(ctx, admin, g.biz, in); !errors.Is(err, application.ErrGateway) {
		t.Fatalf("meta down: %v", err)
	}
	// A number Meta describes without a usable phone is not linked.
	bad, _ := newMetaEnv(t, metaNumbers{phones: map[string]string{metaNumberID: ""}})
	if _, err := bad.svc.LinkMetaNumber(ctx, admin, bad.biz, in); !errors.Is(err, application.ErrGateway) || len(bad.store.Channels) != 0 {
		t.Fatalf("no phone: %v %+v", err, bad.store.Channels)
	}
	n := newEnv(t, nil)
	if _, err := n.svc.LinkMetaNumber(ctx, admin, n.biz, in); !errors.Is(err, application.ErrLinkUnavailable) {
		t.Fatalf("no meta: %v", err)
	}
	off := newEnv(t, func(c *application.Config) { c.Enabled = false })
	if _, err := off.svc.LinkMetaNumber(ctx, admin, off.biz, in); !errors.Is(err, application.ErrDisabled) {
		t.Fatalf("off: %v", err)
	}
}

// A Meta number writes from the inbox only within 24 hours of the customer's last message; an
// Evolution number has no such window.
func TestInboxReplyWindow(t *testing.T) {
	ctx := context.Background()
	for _, provider := range []domain.Provider{domain.ProviderMeta, domain.ProviderEvolution} {
		e, _ := newMetaEnv(t, metaNumbers{phones: map[string]string{metaNumberID: "+15551705984"}})
		if provider == domain.ProviderMeta {
			if _, err := e.svc.LinkMetaNumber(ctx, admin, e.biz, application.MetaLinkInput{PhoneNumberID: metaNumberID}); err != nil {
				t.Fatal(err)
			}
		} else {
			e.connect(t, e.biz)
		}
		in := domain.Inbound{PhoneNumberID: metaNumberID, WAMessageID: "wamid.1", From: customer, Kind: domain.KindText, Text: "HUMANO"}
		if provider == domain.ProviderEvolution {
			in.PhoneNumberID, in.Instance = "", domain.InstanceName(e.biz)
		}
		if err := e.svc.ReceiveMessage(ctx, in); err != nil {
			t.Fatal(err)
		}
		e.runJobs(t)
		var conv uuid.UUID
		for id := range e.store.Conversations {
			conv = id
		}
		e.clock.Advance(23 * time.Hour)
		if _, err := e.svc.ReplyConversation(ctx, e.owner, e.biz, conv, "¿Sigues ahí?"); err != nil {
			t.Fatalf("%s within 24 h: %v", provider, err)
		}
		e.clock.Advance(2 * time.Hour)
		_, err := e.svc.ReplyConversation(ctx, e.owner, e.biz, conv, "¿Sigues ahí?")
		if provider == domain.ProviderMeta && !errors.Is(err, application.ErrWindowClosed) {
			t.Fatalf("meta after 25 h: %v", err)
		}
		if provider == domain.ProviderEvolution && err != nil {
			t.Fatalf("evolution after 25 h: %v", err)
		}
	}
}
