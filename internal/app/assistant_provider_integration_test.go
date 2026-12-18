//go:build integration

package app

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"testing"
	"time"

	"github.com/google/uuid"

	assistantapp "github.com/lhbotero1985/booking-platform-backend/internal/modules/assistant/application"
	"github.com/lhbotero1985/booking-platform-backend/internal/modules/assistant/application/assistanttest"
	"github.com/lhbotero1985/booking-platform-backend/internal/modules/assistant/domain"
	assistantpg "github.com/lhbotero1985/booking-platform-backend/internal/modules/assistant/infrastructure/postgres"
	bizapp "github.com/lhbotero1985/booking-platform-backend/internal/modules/businesses/application"
	idapp "github.com/lhbotero1985/booking-platform-backend/internal/modules/identity/application"
	"github.com/lhbotero1985/booking-platform-backend/internal/modules/identity/application/apptest"
	identitycontract "github.com/lhbotero1985/booking-platform-backend/internal/modules/identity/contract"
	idpg "github.com/lhbotero1985/booking-platform-backend/internal/modules/identity/infrastructure/postgres"
	"github.com/lhbotero1985/booking-platform-backend/internal/platform/clock"
	"github.com/lhbotero1985/booking-platform-backend/internal/platform/jobs"
	"github.com/lhbotero1985/booking-platform-backend/internal/platform/pgtest"
)

// TestAssistantProviderOnPostgres (BOT7 M1, ADR-0041): a channel keeps its provider; an Evolution
// channel has an instance and no phone number id, a Meta one the opposite; a Meta number belongs
// to one business only; and the cap of instances counts Evolution channels only.
func TestAssistantProviderOnPostgres(t *testing.T) {
	ctx := t.Context()
	pool := migratedPool(t)
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	identity := idapp.NewService(idapp.Deps{
		Store: idpg.NewStore(pool, nil), Hasher: &apptest.Hasher{}, Mailer: &apptest.Mailer{}, Clock: clock.System{}, Logger: logger,
	})
	biz := NewBusinessesService(pool, identity, NewGeographyService(pool, identity), NewSubscriptionsService(pool, identity))
	admin := identitycontract.Principal{UserID: uuid.Must(uuid.NewV7()), IsPlatformAdmin: true}
	ownerID, ownerEmail := activeUser(t, pool, "ACTIVE")
	newBiz := func(name string) uuid.UUID {
		b, err := biz.CreateBusiness(ctx, admin, bizapp.CreateInput{
			Types: []string{"barberia"}, Name: name, ContactPhone: "3001234567", CityID: pgtest.SeedCaliID,
			AddressLine: "Calle 5 # 38-25", OwnerEmail: ownerEmail,
		})
		if err != nil {
			t.Fatal(err)
		}
		return b.ID()
	}
	bizEvo, bizMeta, bizOther := newBiz("Barbería Evolution"), newBiz("Spa Meta"), newBiz("Uñas Otro")
	inserter, err := jobs.NewInsertClient(pool, logger)
	if err != nil {
		t.Fatal(err)
	}
	store := assistantpg.NewStore(pool, inserter)
	now := time.Now().UTC().Truncate(time.Microsecond)
	channel := func(b uuid.UUID) domain.Channel {
		return domain.Channel{BusinessID: b, Status: domain.ChannelConnected, Phone: "+573009998877", Enabled: true,
			TermsVersion: domain.TermsVersion, TermsAcceptedBy: ownerID, TermsAcceptedAt: now, CreatedAt: now, UpdatedAt: now}
	}
	save := func(c domain.Channel) error {
		return store.WithinTx(ctx, func(tx assistantapp.Tx) error { return tx.SaveChannel(ctx, c) })
	}
	read := func(b uuid.UUID) domain.Channel {
		var c domain.Channel
		if err := store.WithinTx(ctx, func(tx assistantapp.Tx) (err error) { c, err = tx.Channel(ctx, b); return err }); err != nil {
			t.Fatal(err)
		}
		return c
	}

	// A channel saved without a provider (every channel before BOT7) is an Evolution one.
	evo := channel(bizEvo)
	evo.Instance = domain.InstanceName(bizEvo)
	if err := save(evo); err != nil {
		t.Fatal(err)
	}
	if got := read(bizEvo); got.Provider != domain.ProviderEvolution || got.Instance != evo.Instance || got.PhoneNumberID != "" {
		t.Fatalf("evolution channel: %+v", got)
	}
	meta := channel(bizMeta)
	meta.Provider, meta.PhoneNumberID, meta.WABAID = domain.ProviderMeta, "100000000000001", "200000000000002"
	if err := save(meta); err != nil {
		t.Fatal(err)
	}
	if got := read(bizMeta); got.Provider != domain.ProviderMeta || got.Instance != "" || got.PhoneNumberID != meta.PhoneNumberID ||
		got.WABAID != meta.WABAID || got.Line() != meta.PhoneNumberID {
		t.Fatalf("meta channel: %+v", got)
	}

	// The database refuses the mixed or incomplete lines, and a Meta number in two businesses.
	bad := map[string]domain.Channel{}
	c := channel(bizOther)
	c.Provider, c.Instance, c.PhoneNumberID = domain.ProviderMeta, domain.InstanceName(bizOther), "100000000000009"
	bad["meta with an instance"] = c
	c = channel(bizOther)
	c.Provider = domain.ProviderMeta
	bad["meta without a phone number id"] = c
	c = channel(bizOther)
	c.Instance, c.PhoneNumberID = domain.InstanceName(bizOther), "100000000000009"
	bad["evolution with a phone number id"] = c
	c = channel(bizOther)
	c.Provider, c.PhoneNumberID = domain.ProviderMeta, meta.PhoneNumberID
	bad["a Meta number of another business"] = c
	c = channel(bizOther)
	c.Provider, c.PhoneNumberID = domain.ProviderMeta, "+573001112233"
	bad["a phone instead of its id"] = c
	c = channel(bizOther)
	c.Provider, c.Instance = "twilio", domain.InstanceName(bizOther)
	bad["an unknown provider"] = c
	for name, c := range bad {
		if err := save(c); err == nil {
			t.Errorf("%s: stored", name)
		}
	}

	// The cap counts the Evolution numbers only.
	var n int
	if err := store.WithinTx(ctx, func(tx assistantapp.Tx) (err error) { n, err = tx.CountActiveChannels(ctx); return err }); err != nil {
		t.Fatal(err)
	}
	if n != 1 {
		t.Fatalf("active Evolution channels = %d, want 1", n)
	}
	if got := count(t, pool, `SELECT count(*) FROM assistant_channels WHERE status <> 'REMOVED'`); got != 2 {
		t.Fatalf("active channels = %d", got)
	}

	// M3: a voice note to the Meta number (as the webhook reports it: by phone number id, twice,
	// without length) is stored once in its business, transcribed with the length read from the
	// audio, and answered through Meta.
	evoGW, metaMsgr, voice := assistanttest.NewGateway(), assistanttest.NewGateway(), assistanttest.NewTranscriber()
	metaMsgr.AudioSeconds = 21
	voice.Heard[`{"id": "media-1"}`] = assistantapp.Transcript{Text: "Quiero un corte", Confidence: 0.9} // jsonb keeps it with a space
	svc := assistantapp.NewService(assistantapp.Deps{
		Store: store, Gateway: evoGW, Meta: metaMsgr, Businesses: assistantBusinesses{biz}, Authz: identity, Team: identity,
		Transcriber: voice, Clock: clock.NewFixed(now), Logger: logger,
		Config: assistantapp.Config{Enabled: true, MaxInstances: 5, PublicAppURL: "https://app.example.test"},
	})
	in := domain.Inbound{PhoneNumberID: meta.PhoneNumberID, WAMessageID: "wamid.M1", From: "+573001110088", Kind: domain.KindAudio,
		Media: json.RawMessage(`{"id":"media-1"}`)}
	for range 2 {
		if err := svc.ReceiveMessage(ctx, in); err != nil {
			t.Fatal(err)
		}
	}
	if got := count(t, pool, `SELECT count(*) FROM assistant_messages WHERE wa_message_id = 'wamid.M1' AND business_id = $1`, bizMeta); got != 1 {
		t.Fatalf("meta messages = %d", got)
	}
	var conv uuid.UUID
	if err := pool.QueryRow(ctx, `SELECT conversation_id FROM assistant_messages WHERE wa_message_id = 'wamid.M1'`).Scan(&conv); err != nil {
		t.Fatal(err)
	}
	if err := svc.ProcessConversation(ctx, bizMeta, conv); err != nil {
		t.Fatal(err)
	}
	var state string
	var secs int32
	if err := pool.QueryRow(ctx, `SELECT transcript_state, audio_seconds FROM assistant_messages WHERE wa_message_id = 'wamid.M1'`).Scan(&state, &secs); err != nil ||
		state != "DONE" || secs != 21 {
		t.Fatalf("voice note: %s %d %v", state, secs, err)
	}
	if got := count(t, pool, `SELECT count(*) FROM assistant_usage WHERE business_id = $1 AND audio_seconds = 21 AND transcriptions = 1`, bizMeta); got != 1 {
		t.Fatal("usage without the length read from the audio")
	}
	if err := svc.SendPending(ctx, bizMeta, conv); err != nil {
		t.Fatal(err)
	}
	if len(metaMsgr.Messages()) == 0 || len(evoGW.Messages()) != 0 || metaMsgr.Downloads[0] != meta.PhoneNumberID {
		t.Fatalf("replies: meta %d, evolution %d, downloads %v", len(metaMsgr.Messages()), len(evoGW.Messages()), metaMsgr.Downloads)
	}

	// M5: the administrator links the Meta number to another business only after it is
	// unlinked (unique among the active channels, migration 00064).
	svc = assistantapp.NewService(assistantapp.Deps{
		Store: store, Gateway: evoGW, Meta: metaMsgr, MetaNumbers: fixedMetaNumber{meta.PhoneNumberID: "+15551705984"},
		Businesses: assistantBusinesses{biz}, Authz: identity, Team: identity, Clock: clock.NewFixed(now), Logger: logger,
		Config: assistantapp.Config{Enabled: true, MaxInstances: 5, PublicAppURL: "https://app.example.test"},
	})
	link := assistantapp.MetaLinkInput{PhoneNumberID: meta.PhoneNumberID}
	adminID, _ := activeUser(t, pool, "ACTIVE") // terms_accepted_by names a real user
	admin = identitycontract.Principal{UserID: adminID, IsPlatformAdmin: true}
	if _, err := svc.LinkMetaNumber(ctx, admin, bizOther, link); !errors.Is(err, assistantapp.ErrNumberInUse) {
		t.Fatalf("number in use: %v", err)
	}
	if err := svc.Unlink(ctx, identitycontract.Principal{UserID: ownerID}, bizMeta); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.LinkMetaNumber(ctx, admin, bizOther, link); err != nil {
		t.Fatalf("number freed: %v", err)
	}
	if got := count(t, pool, `SELECT count(*) FROM assistant_channels WHERE phone_number_id = $1`, meta.PhoneNumberID); got != 2 {
		t.Fatalf("rows with the number = %d (one REMOVED, one active)", got)
	}
	if got := count(t, pool, `SELECT count(*) FROM audit_log WHERE action = $1 AND business_id = $2`, assistantapp.AuditMetaLinked, bizOther); got != 1 {
		t.Fatalf("meta link audits = %d", got)
	}
	// Two active channels with the same number are refused by the database itself.
	dup := channel(bizMeta)
	dup.Provider, dup.PhoneNumberID = domain.ProviderMeta, meta.PhoneNumberID
	if err := save(dup); err == nil {
		t.Fatal("two active channels with one Meta number")
	}
}

type fixedMetaNumber map[string]string

func (f fixedMetaNumber) MetaNumber(_ context.Context, id string) (assistantapp.MetaNumber, error) {
	p, ok := f[id]
	if !ok {
		return assistantapp.MetaNumber{}, assistantapp.ErrNotFound
	}
	return assistantapp.MetaNumber{Phone: p}, nil
}
