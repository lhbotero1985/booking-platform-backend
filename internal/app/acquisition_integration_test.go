//go:build integration

package app

import (
	"io"
	"log/slog"
	"testing"
	"time"

	"github.com/google/uuid"

	bizapp "github.com/lhbotero1985/booking-platform-backend/internal/modules/businesses/application"
	catapp "github.com/lhbotero1985/booking-platform-backend/internal/modules/catalog/application"
	idapp "github.com/lhbotero1985/booking-platform-backend/internal/modules/identity/application"
	"github.com/lhbotero1985/booking-platform-backend/internal/modules/identity/application/apptest"
	identitycontract "github.com/lhbotero1985/booking-platform-backend/internal/modules/identity/contract"
	idpg "github.com/lhbotero1985/booking-platform-backend/internal/modules/identity/infrastructure/postgres"
	profapp "github.com/lhbotero1985/booking-platform-backend/internal/modules/professionals/application"
	profdomain "github.com/lhbotero1985/booking-platform-backend/internal/modules/professionals/domain"
	subapp "github.com/lhbotero1985/booking-platform-backend/internal/modules/subscriptions/application"
	"github.com/lhbotero1985/booking-platform-backend/internal/modules/subscriptions/infrastructure/gateway/fake"
	"github.com/lhbotero1985/booking-platform-backend/internal/platform/clock"
	"github.com/lhbotero1985/booking-platform-backend/internal/platform/period"
	"github.com/lhbotero1985/booking-platform-backend/internal/platform/pgtest"
)

// TestAcquisitionAndSetupOnPostgres (task M3, ADR-0028), with the real SQL and modules: the
// channel of each new business, the stamp of the completed setup (coordinates, an ACTIVE service
// performed by a bookable professional with working hours), the spend and the CAC per channel,
// and the MRR series rebuilt from the history.
func TestAcquisitionAndSetupOnPostgres(t *testing.T) {
	ctx := t.Context()
	pool := migratedPool(t)
	identity := idapp.NewService(idapp.Deps{
		Store: idpg.NewStore(pool, nil), Hasher: &apptest.Hasher{}, Mailer: &apptest.Mailer{}, Clock: clock.System{},
		Logger: slog.New(slog.NewTextHandler(io.Discard, nil)),
	})
	subs := NewSubscriptionsService(pool, identity)
	biz := NewBusinessesService(pool, identity, NewGeographyService(pool, identity), subs)
	profs := NewProfessionalsService(pool, identity)
	catalog := NewCatalogService(pool, identity, biz, profs)
	LinkPublicCatalog(biz, catalog, profs, biz)
	LinkSubscriptionMetrics(subs, biz)
	gw := fake.New("secreto", "https://api.test")
	subs.SetPayments(gw, "https://app.test/pagos/resultado")
	admin := identitycontract.Principal{UserID: uuid.Must(uuid.NewV7()), IsPlatformAdmin: true}

	create := func(name, channel string, coords bool) (identitycontract.Principal, uuid.UUID) {
		t.Helper()
		ownerID, _ := activeUser(t, pool, "ACTIVE")
		in := bizapp.BusinessInput{Types: []string{"barberia"}, Name: name, ContactPhone: "3001234567", CityID: pgtest.SeedCaliID,
			AddressLine: "Calle 1", AcquisitionChannel: channel}
		if coords {
			lat, lng := 3.45, -76.53
			in.Latitude, in.Longitude = &lat, &lng
		}
		p := identitycontract.Principal{UserID: ownerID}
		b, err := biz.CreateOwnBusiness(ctx, p, in)
		if err != nil {
			t.Fatal(err)
		}
		return p, b.ID()
	}
	owner, ready := create("Barbería Lista", "INSTAGRAM", true)
	_, unknown := create("Barbería Sin Mapa", "", false)
	channelOf := func(id uuid.UUID) string {
		t.Helper()
		var ch string
		if err := pool.QueryRow(ctx, `SELECT channel FROM business_acquisitions WHERE business_id = $1`, id).Scan(&ch); err != nil {
			t.Fatal(err)
		}
		return ch
	}
	if channelOf(ready) != "INSTAGRAM" || channelOf(unknown) != "UNKNOWN" {
		t.Fatalf("channels %s %s", channelOf(ready), channelOf(unknown))
	}

	stamp := func(want int) {
		t.Helper()
		if n, err := biz.StampCompletedSetups(ctx); err != nil || n != want {
			t.Fatalf("stamped %d, want %d: %v", n, want, err)
		}
	}
	stamp(0)
	_, barberEmail := activeUser(t, pool, "ACTIVE")
	juan, err := profs.Create(ctx, owner, ready, profapp.CreateInput{Email: barberEmail, DisplayName: "Juan"})
	if err != nil {
		t.Fatal(err)
	}
	s, err := catalog.CreateService(ctx, owner, ready, catapp.ServiceInput{Name: "Corte", DurationMinutes: ptrTo(30), PriceMinor: ptrTo(int64(2_500_000))})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := catalog.ReplaceProfessionalServices(ctx, owner, ready, juan.ID, []uuid.UUID{s.ID}); err != nil {
		t.Fatal(err)
	}
	stamp(0) // bookable, but Juan has no working hours yet
	if _, err := profs.ReplaceSchedule(ctx, owner, ready, juan.ID, []profdomain.DayInput{
		{Weekday: "MONDAY", WorkingHours: []profdomain.RangeInput{{Start: "09:00", End: "18:00"}}},
	}); err != nil {
		t.Fatal(err)
	}
	stamp(1)
	stamp(0) // once
	if n := count(t, pool, `SELECT count(*) FROM businesses WHERE setup_completed_at IS NOT NULL`); n != 1 {
		t.Fatalf("stamped businesses %d", n)
	}

	bogota, _ := time.LoadLocation(period.DefaultTimeZone)
	now := time.Now().In(bogota)
	today := now.Format("2006-01-02")
	m, err := biz.SetupMetrics(ctx, admin, period.Query{From: today, To: today, GroupBy: "week"})
	if err != nil {
		t.Fatal(err)
	}
	w := m.Series[0].Value
	if m.Total != 2 || m.Completed != 1 || m.Pending != 1 || len(m.Series) != 1 || w.Completed != 1 || w.Registered != 2 ||
		w.RegisteredCompleted != 1 || *w.CompletedPercent() != 50 || w.AverageDaysToComplete == nil || *w.AverageDaysToComplete != 0 {
		t.Fatalf("setup %+v %+v", m, w)
	}

	// The business pays its plan during the demo: a first payment of INSTAGRAM.
	res, err := subs.Checkout(ctx, owner, ready, subapp.CheckoutInput{Plan: "solo", Period: "MONTHLY"})
	if err != nil {
		t.Fatal(err)
	}
	body, sig, err := gw.SignedEvent(res.Payment.Reference, fake.OutcomeApproved, res.Payment.Amount, res.Payment.Currency)
	if err != nil {
		t.Fatal(err)
	}
	if err := subs.HandlePaymentEvent(ctx, fake.Name, body, func(string) string { return sig }); err != nil {
		t.Fatal(err)
	}
	month := now.Format("2006-01")
	for _, in := range []subapp.SpendInput{
		{Month: month, Channel: "INSTAGRAM", Currency: "COP", Amount: 40_000_000},
		{Month: month, Channel: "GOOGLE", Currency: "COP", Amount: 10_000_000},
		{Month: month, Channel: "INSTAGRAM", Currency: "COP", Amount: 60_000_000}, // replaces the first one
	} {
		if _, err := subs.RecordSpend(ctx, admin, in); err != nil {
			t.Fatal(err)
		}
	}
	list, err := subs.ListSpend(ctx, admin, month, month)
	if err != nil || len(list) != 2 {
		t.Fatalf("spend %+v %v", list, err)
	}
	a, err := subs.AcquisitionMetrics(ctx, admin, period.Query{From: today, To: today, GroupBy: "month"})
	if err != nil {
		t.Fatal(err)
	}
	if len(a.Currencies) != 1 {
		t.Fatalf("acquisition %+v", a)
	}
	cop := a.Currencies[0]
	if cop.Currency != "COP" || cop.Totals.Spend != 70_000_000 || cop.Totals.FirstPayments != 1 || *cop.Totals.CAC() != 70_000_000 ||
		len(cop.ByChannel) != 2 || cop.ByChannel[0].Channel != "INSTAGRAM" || *cop.ByChannel[0].CAC() != 60_000_000 ||
		cop.ByChannel[1].Channel != "GOOGLE" || cop.ByChannel[1].CAC() != nil {
		t.Fatalf("cop %+v", cop)
	}
	if len(a.Channels) != 2 || a.Channels[0] != (subapp.ChannelRegistrations{Channel: "INSTAGRAM", NewBusinesses: 1}) ||
		a.Channels[1] != (subapp.ChannelRegistrations{Channel: "UNKNOWN", NewBusinesses: 1}) {
		t.Fatalf("registrations %+v", a.Channels)
	}

	// The MRR now: the plan Solo, monthly.
	r, err := subs.RevenueMetrics(ctx, admin, period.Query{From: today, To: today})
	if err != nil {
		t.Fatal(err)
	}
	if len(r.Currencies) != 1 || len(r.Currencies[0].MRR) != 1 || r.Currencies[0].MRR[0].Value != (subapp.MRRPoint{MRR: 2_990_000, Paying: 1}) {
		t.Fatalf("mrr %+v", r.Currencies)
	}
	if err := subs.DeleteSpend(ctx, admin, list[0].ID); err != nil {
		t.Fatal(err)
	}
	if n := count(t, pool, `SELECT count(*) FROM acquisition_spend`); n != 1 {
		t.Fatalf("spend left %d", n)
	}
}
