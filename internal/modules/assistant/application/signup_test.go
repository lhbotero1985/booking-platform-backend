package application_test

import (
	"bytes"
	"context"
	"errors"
	"regexp"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/lhbotero1985/booking-platform-backend/internal/modules/assistant/application"
	"github.com/lhbotero1985/booking-platform-backend/internal/modules/assistant/application/assistanttest"
	"github.com/lhbotero1985/booking-platform-backend/internal/modules/assistant/domain"
	identity "github.com/lhbotero1985/booking-platform-backend/internal/modules/identity/contract"
	"github.com/lhbotero1985/booking-platform-backend/internal/platform/authz"
	"github.com/lhbotero1985/booking-platform-backend/internal/platform/secretbox"
)

const (
	ownWABA   = "300000000000001"
	ownNumber = "300000000000002"
	ownPhone  = "+573004445566"
)

type signupEnv struct {
	*env
	meta   *assistanttest.Gateway
	signup *assistanttest.Signup
	box    *secretbox.Box
	cfg    application.Config
}

// newSignupEnv is an env whose owners connect their own Meta numbers (BOT7 M4); mut changes
// its config. The account ownWABA has ownNumber, a WhatsApp Business app number (coexistence).
func newSignupEnv(t *testing.T, mut func(*application.Config)) *signupEnv {
	t.Helper()
	box, err := secretbox.New(bytes.Repeat([]byte{7}, secretbox.KeySize))
	if err != nil {
		t.Fatal(err)
	}
	meta := assistanttest.NewGateway()
	e := &signupEnv{env: newEnvWithMeta(t, nil, meta), meta: meta, signup: assistanttest.NewSignup(), box: box}
	e.signup.Numbers[ownWABA+"/"+ownNumber] = application.SignupNumber{Phone: ownPhone, Registered: true}
	e.signup.Codes["code-1"] = "token-1"
	e.cfg = application.Config{
		Enabled: true, MaxInstances: 5, PublicAppURL: "https://app.example.test", Provider: domain.ProviderMeta,
		MetaSignup: application.MetaSignupConfig{AppID: "1198691366441065", ConfigID: "900000000000001"},
	}
	if mut != nil {
		mut(&e.cfg)
	}
	e.rebuild()
	return e
}

func (e *signupEnv) rebuild() {
	e.svc = application.NewService(application.Deps{
		Store: e.store, Gateway: e.gw, Meta: e.meta, Signup: e.signup, Sealer: e.box, Clock: e.clock, Notifier: e.notifier,
		Config: e.cfg,
		Team:   assistanttest.Team{e.biz: {e.owner.UserID: "Ana Dueña", e.prof.UserID: "Pedro Barbero"}},
		Businesses: assistanttest.Businesses{
			e.biz:   {Name: "Barbería Don Pepe", Slug: "don-pepe", Open: true},
			e.other: {Name: "Spa Otro", Slug: "spa-otro", Open: true},
		},
		Authz: roles{
			e.owner.UserID: {e.biz: identity.RoleOwner, e.other: identity.RoleOwner},
			e.prof.UserID:  {e.biz: identity.RoleProfessional},
		},
	})
}

func connectInput(code string) application.MetaConnectInput {
	return application.MetaConnectInput{Code: code, WABAID: ownWABA, PhoneNumberID: ownNumber, AcceptTerms: true, TermsVersion: domain.MetaTermsVersion}
}

func (e *signupEnv) open(t *testing.T, sealed []byte, biz uuid.UUID) string {
	t.Helper()
	b, err := e.box.Open(sealed, biz[:])
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

// BOT7 M4 (ADR-0041 §4): the owner connects the business's own number with what Embedded
// Signup returned; a WhatsApp Business app number (coexistence) is not registered again; the
// business token is kept sealed and the replies go through Meta.
func TestConnectMetaCoexistence(t *testing.T) {
	e := newSignupEnv(t, nil)
	ctx := context.Background()

	v, err := e.svc.Channel(ctx, e.owner, e.biz)
	if err != nil || v.MetaSignup == nil || v.MetaSignup.AppID != "1198691366441065" || v.MetaSignup.ConfigID != "900000000000001" || v.Provider != "" ||
		v.CurrentTermsVersion != domain.MetaTermsVersion {
		t.Fatalf("before: %+v %v", v, err)
	}
	if _, err := e.svc.ConnectMeta(ctx, e.prof, e.biz, connectInput("code-1")); !errors.Is(err, authz.ErrForbidden) {
		t.Fatalf("professional: %v", err)
	}
	if _, err := e.svc.ConnectMeta(ctx, e.owner, uuid.Must(uuid.NewV7()), connectInput("code-1")); !errors.Is(err, authz.ErrNotFound) {
		t.Fatalf("foreign business: %v", err)
	}

	v, err = e.svc.ConnectMeta(ctx, e.owner, e.biz, connectInput("code-1"))
	if err != nil || v.Status != string(domain.ChannelConnected) || v.Phone != ownPhone || !v.Enabled || v.Provider != string(domain.ProviderMeta) {
		t.Fatalf("%+v %v", v, err)
	}
	c := e.store.Channels[e.biz]
	if c.Provider != domain.ProviderMeta || c.PhoneNumberID != ownNumber || c.WABAID != ownWABA || c.TermsAcceptedBy != e.owner.UserID ||
		c.TermsVersion != domain.MetaTermsVersion || !c.Serves() {
		t.Fatalf("channel %+v", c)
	}
	if len(e.signup.Registered) != 0 || e.signup.Subscribed[ownWABA] != 1 {
		t.Fatalf("registered %v, subscribed %v", e.signup.Registered, e.signup.Subscribed)
	}
	creds := e.store.Credentials[e.biz]
	if bytes.Contains(creds.Token, []byte("token-1")) || e.open(t, creds.Token, e.biz) != "token-1" || creds.PIN != nil || creds.KeyVersion != 1 {
		t.Fatalf("credentials %+v", creds)
	}
	// Sealed for this business: another owner cannot open them.
	if _, err := e.box.Open(creds.Token, e.other[:]); err == nil {
		t.Fatal("token opened for another business")
	}
	last := e.store.Audits[len(e.store.Audits)-1]
	if last.Action != application.AuditMetaConnected || last.Metadata["phone_number_id"] != ownNumber || last.Metadata["registered_by_booka"] != "false" {
		t.Fatalf("audit %+v", last)
	}

	// The messenger gets the business token for its number; "" for any other (Booka's token).
	tokens := application.NewMetaTokens(e.store, e.box)
	if tok, err := tokens.Token(ctx, ownNumber); err != nil || tok != "token-1" {
		t.Fatalf("token %q %v", tok, err)
	}
	if tok, err := tokens.Token(ctx, metaNumberID); err != nil || tok != "" {
		t.Fatalf("other number %q %v", tok, err)
	}
	if tok, err := application.NewMetaTokens(e.store, nil).Token(ctx, ownNumber); err != nil || tok != "" {
		t.Fatalf("no key %q %v", tok, err)
	}

	// The customers' messages are answered through Meta.
	if err := e.svc.ReceiveMessage(ctx, domain.Inbound{PhoneNumberID: ownNumber, WAMessageID: "wamid.1", From: customer, Kind: domain.KindText, Text: "hola"}); err != nil {
		t.Fatal(err)
	}
	e.runJobs(t)
	if len(e.meta.Messages()) == 0 {
		t.Fatal("no reply through Meta")
	}

	// Connecting the same number again renews the token and keeps the dates and the switch.
	created := e.store.Credentials[e.biz].CreatedAt
	if _, err := e.svc.SetEnabled(ctx, e.owner, e.biz, false); err != nil {
		t.Fatal(err)
	}
	e.clock.Advance(time.Hour)
	e.signup.Codes["code-2"] = "token-2"
	if _, err := e.svc.ConnectMeta(ctx, e.owner, e.biz, connectInput("code-2")); err != nil {
		t.Fatal(err)
	}
	c2, creds2 := e.store.Channels[e.biz], e.store.Credentials[e.biz]
	if e.open(t, creds2.Token, e.biz) != "token-2" || !creds2.CreatedAt.Equal(created) || !c2.LinkedAt.Equal(c.LinkedAt) || c2.Enabled {
		t.Fatalf("again: %+v %+v", c2, creds2)
	}

	// The number serves one business; the business, one number.
	e.signup.Codes["code-3"] = "token-3"
	if _, err := e.svc.ConnectMeta(ctx, e.owner, e.other, connectInput("code-3")); !errors.Is(err, application.ErrNumberInUse) {
		t.Fatalf("number in use: %v", err)
	}
	if _, ok := e.signup.Codes["code-3"]; !ok {
		t.Fatal("the code was spent on a refused connection")
	}
	e.signup.Numbers[ownWABA+"/300000000000003"] = application.SignupNumber{Phone: "+573004445567", Registered: true}
	in := connectInput("code-3")
	in.PhoneNumberID = "300000000000003"
	if _, err := e.svc.ConnectMeta(ctx, e.owner, e.biz, in); !errors.Is(err, application.ErrAlreadyLinked) {
		t.Fatalf("second number: %v", err)
	}

	// Unlinking deletes the credentials and stops the account's webhooks.
	if err := e.svc.Unlink(ctx, e.owner, e.biz); err != nil {
		t.Fatal(err)
	}
	if _, ok := e.store.Credentials[e.biz]; ok || len(e.signup.Unsubscribed) != 1 || e.signup.Unsubscribed[0] != ownWABA {
		t.Fatalf("after unlink: creds %v, unsubscribed %v", ok, e.signup.Unsubscribed)
	}
	if tok, err := tokens.Token(ctx, ownNumber); err != nil || tok != "" {
		t.Fatalf("token after unlink %q %v", tok, err)
	}
	// Then it can serve another business.
	if _, err := e.svc.ConnectMeta(ctx, e.owner, e.other, connectInput("code-3")); err != nil {
		t.Fatalf("number freed: %v", err)
	}
}

// A new number (not on the Cloud API) is registered with a random PIN, kept sealed.
func TestConnectMetaRegistersNewNumber(t *testing.T) {
	e := newSignupEnv(t, nil)
	ctx := context.Background()
	e.signup.Numbers[ownWABA+"/"+ownNumber] = application.SignupNumber{Phone: ownPhone}
	if _, err := e.svc.ConnectMeta(ctx, e.owner, e.biz, connectInput("code-1")); err != nil {
		t.Fatal(err)
	}
	pin := e.signup.Registered[ownNumber]
	if !regexp.MustCompile(`^[0-9]{6}$`).MatchString(pin) {
		t.Fatalf("pin %q", pin)
	}
	creds := e.store.Credentials[e.biz]
	if creds.PIN == nil || bytes.Contains(creds.PIN, []byte(pin)) || e.open(t, creds.PIN, e.biz) != pin {
		t.Fatal("pin not sealed")
	}
	if last := e.store.Audits[len(e.store.Audits)-1]; last.Metadata["registered_by_booka"] != "true" {
		t.Fatalf("audit %+v", last)
	}
}

func TestConnectMetaRefusals(t *testing.T) {
	ctx := context.Background()
	e := newSignupEnv(t, nil)
	var verr *application.ValidationError
	fields := func(in application.MetaConnectInput) map[string]string {
		t.Helper()
		_, err := e.svc.ConnectMeta(ctx, e.owner, e.biz, in)
		if !errors.As(err, &verr) {
			t.Fatalf("%+v: %v", in, err)
		}
		out := map[string]string{}
		for _, f := range verr.Fields {
			out[f.Field] = f.Code
		}
		return out
	}
	bad := application.MetaConnectInput{Code: "", WABAID: "x", PhoneNumberID: "+57300", AcceptTerms: false}
	got := fields(bad)
	if got["code"] != application.CodeInvalidCode || got["wabaId"] != application.CodeInvalidID ||
		got["phoneNumberId"] != application.CodeInvalidID || got["acceptTerms"] != application.CodeTermsRequired {
		t.Fatalf("%v", got)
	}
	booka := newSignupEnv(t, func(c *application.Config) { c.BookaNumberID = ownNumber })
	if _, err := booka.svc.ConnectMeta(ctx, booka.owner, booka.biz, connectInput("code-1")); !errors.As(err, &verr) ||
		verr.Fields[0].Code != application.CodeBookaNumber {
		t.Fatalf("Booka's number: %v", err)
	}
	long := connectInput(string(bytes.Repeat([]byte("a"), 2049)))
	if got := fields(long); got["code"] != application.CodeInvalidCode {
		t.Fatalf("long code: %v", got)
	}
	old := connectInput("code-1")
	old.TermsVersion = "2020-01"
	if got := fields(old); got["termsVersion"] != application.CodeTermsVersion {
		t.Fatalf("old terms: %v", got)
	}
	// The QR's terms (Evolution) are not Meta's.
	qr := connectInput("code-1")
	qr.TermsVersion = domain.TermsVersion
	if got := fields(qr); got["termsVersion"] != application.CodeTermsVersion {
		t.Fatalf("QR terms: %v", got)
	}
	// A code Meta rejects (expired or used) is the owner's to retry.
	if got := fields(connectInput("expired")); got["code"] != application.CodeInvalidCode {
		t.Fatalf("expired code: %v", got)
	}
	// A number that is not in the account.
	in := connectInput("code-1")
	in.PhoneNumberID = "300000000000009"
	if got := fields(in); got["phoneNumberId"] != application.CodeUnknownMetaNumber {
		t.Fatalf("unknown number: %v", got)
	}
	if len(e.store.Channels) != 0 || len(e.store.Credentials) != 0 || len(e.signup.Subscribed) != 0 {
		t.Fatal("something was stored or subscribed")
	}

	// Meta failing midway leaves nothing stored.
	e.signup.Codes["code-1"] = "token-1"
	e.signup.Fail["subscribe"] = &assistanttest.SignupError{Code: "2"}
	if _, err := e.svc.ConnectMeta(ctx, e.owner, e.biz, connectInput("code-1")); !errors.Is(err, application.ErrGateway) {
		t.Fatalf("meta down: %v", err)
	}
	if len(e.store.Channels) != 0 || len(e.store.Credentials) != 0 {
		t.Fatal("stored after a failure")
	}
	// Meta's number without a phone is a gateway failure too.
	e.signup.Fail = map[string]error{}
	e.signup.Codes["code-1"] = "token-1"
	e.signup.Numbers[ownWABA+"/"+ownNumber] = application.SignupNumber{Phone: "Test Number", Registered: true}
	if _, err := e.svc.ConnectMeta(ctx, e.owner, e.biz, connectInput("code-1")); !errors.Is(err, application.ErrGateway) {
		t.Fatalf("no phone: %v", err)
	}

	// A business served by Evolution unlinks it first.
	q := newSignupEnv(t, nil)
	q.store.Channels[q.biz] = domain.Channel{BusinessID: q.biz, Provider: domain.ProviderEvolution, Instance: domain.InstanceName(q.biz),
		Status: domain.ChannelConnected, Phone: "+573009998877", Enabled: true}
	if _, err := q.svc.ConnectMeta(ctx, q.owner, q.biz, connectInput("code-1")); !errors.Is(err, application.ErrAlreadyLinked) {
		t.Fatalf("over Evolution: %v", err)
	}

	// Off, Evolution as the provider, or Embedded Signup not configured.
	for name, c := range map[string]struct {
		mut  func(*application.Config)
		want error
	}{
		"disabled":  {func(c *application.Config) { c.Enabled = false }, application.ErrDisabled},
		"evolution": {func(c *application.Config) { c.Provider = domain.ProviderEvolution }, application.ErrLinkUnavailable},
		"no config": {func(c *application.Config) { c.MetaSignup.ConfigID = "" }, application.ErrLinkUnavailable},
	} {
		u := newSignupEnv(t, c.mut)
		if _, err := u.svc.ConnectMeta(ctx, u.owner, u.biz, connectInput("code-1")); !errors.Is(err, c.want) {
			t.Errorf("%s: %v", name, err)
		}
		if v, _ := u.svc.Channel(ctx, u.owner, u.biz); v.MetaSignup != nil {
			t.Errorf("%s: offered %+v", name, v.MetaSignup)
		}
	}
}

// The worker checks the numbers the businesses connected: one Meta no longer serves, or whose
// token was revoked, is DISCONNECTED; serving again, CONNECTED. Booka's own numbers are not.
func TestMonitorMetaNumbers(t *testing.T) {
	ctx := context.Background()
	e := newSignupEnv(t, nil)
	if _, err := e.svc.ConnectMeta(ctx, e.owner, e.biz, connectInput("code-1")); err != nil {
		t.Fatal(err)
	}
	// Booka's own number on the other business (no credentials).
	e.store.Channels[e.other] = domain.Channel{BusinessID: e.other, Provider: domain.ProviderMeta, PhoneNumberID: metaNumberID,
		Status: domain.ChannelConnected, Phone: "+15551705984", Enabled: true}
	status := func() domain.ChannelStatus { return e.store.Channels[e.biz].Status }

	if err := e.svc.MonitorChannels(ctx); err != nil || status() != domain.ChannelConnected {
		t.Fatalf("serving: %v %s", err, status())
	}
	if e.signup.Checks[metaNumberID] != 0 || e.signup.Checks[ownNumber] != 1 {
		t.Fatalf("checks %v", e.signup.Checks)
	}
	e.signup.States[ownNumber] = application.MetaHealth{Status: "DISCONNECTED"}
	if err := e.svc.MonitorChannels(ctx); err != nil || status() != domain.ChannelDisconnected {
		t.Fatalf("not serving: %v %s", err, status())
	}
	delete(e.signup.States, ownNumber)
	if err := e.svc.MonitorChannels(ctx); err != nil || status() != domain.ChannelConnected {
		t.Fatalf("serving again: %v %s", err, status())
	}
	// Low quality is only logged.
	e.signup.States[ownNumber] = application.MetaHealth{Serving: true, Status: "CONNECTED", Quality: "RED"}
	if err := e.svc.MonitorChannels(ctx); err != nil || status() != domain.ChannelConnected {
		t.Fatalf("red: %v %s", err, status())
	}
	// Meta not answering changes nothing.
	e.signup.Fail["health"] = &assistanttest.SignupError{Code: "2"}
	if err := e.svc.MonitorChannels(ctx); err != nil || status() != domain.ChannelConnected {
		t.Fatalf("meta down: %v %s", err, status())
	}
	// The owner removed Booka (in Meta or the WhatsApp Business app): the token is revoked.
	delete(e.signup.Fail, "health")
	e.signup.RevokedTokens["token-1"] = true
	if err := e.svc.MonitorChannels(ctx); err != nil || status() != domain.ChannelDisconnected {
		t.Fatalf("revoked: %v %s", err, status())
	}
	if e.store.Channels[e.other].Status != domain.ChannelConnected {
		t.Fatal("Booka's number changed")
	}
	// Unlinking with a revoked token still deletes the credentials.
	if err := e.svc.Unlink(ctx, e.owner, e.biz); err != nil {
		t.Fatal(err)
	}
	if _, ok := e.store.Credentials[e.biz]; ok {
		t.Fatal("credentials kept")
	}
}
