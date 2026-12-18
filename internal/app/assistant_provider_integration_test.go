//go:build integration

package app

import (
	"io"
	"log/slog"
	"testing"
	"time"

	"github.com/google/uuid"

	assistantapp "github.com/lhbotero1985/booking-platform-backend/internal/modules/assistant/application"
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
}
