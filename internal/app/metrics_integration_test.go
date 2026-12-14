//go:build integration

package app

import (
	"context"
	"io"
	"log/slog"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	bizapp "github.com/lhbotero1985/booking-platform-backend/internal/modules/businesses/application"
	bizpg "github.com/lhbotero1985/booking-platform-backend/internal/modules/businesses/infrastructure/postgres"
	idapp "github.com/lhbotero1985/booking-platform-backend/internal/modules/identity/application"
	"github.com/lhbotero1985/booking-platform-backend/internal/modules/identity/application/apptest"
	identitycontract "github.com/lhbotero1985/booking-platform-backend/internal/modules/identity/contract"
	idpg "github.com/lhbotero1985/booking-platform-backend/internal/modules/identity/infrastructure/postgres"
	notifpg "github.com/lhbotero1985/booking-platform-backend/internal/modules/notifications/infrastructure/postgres"
	schedpg "github.com/lhbotero1985/booking-platform-backend/internal/modules/scheduling/infrastructure/postgres"
	subapp "github.com/lhbotero1985/booking-platform-backend/internal/modules/subscriptions/application"
	"github.com/lhbotero1985/booking-platform-backend/internal/modules/subscriptions/infrastructure/gateway/fake"
	"github.com/lhbotero1985/booking-platform-backend/internal/platform/clock"
	"github.com/lhbotero1985/booking-platform-backend/internal/platform/db"
	"github.com/lhbotero1985/booking-platform-backend/internal/platform/media"
	"github.com/lhbotero1985/booking-platform-backend/internal/platform/period"
	"github.com/lhbotero1985/booking-platform-backend/internal/platform/pgtest"
)

// TestSubscriptionMetricsOnPostgres (ADR-0027): with the real SQL, every change of a
// subscription and every decided payment lands in the history, the aggregates group it in the
// calendar of the query, and the revenue and the growth survive the purge of the businesses.
func TestSubscriptionMetricsOnPostgres(t *testing.T) {
	ctx := t.Context()
	pool := migratedPool(t)
	identity := idapp.NewService(idapp.Deps{
		Store: idpg.NewStore(pool, nil), Hasher: &apptest.Hasher{}, Mailer: &apptest.Mailer{}, Clock: clock.System{},
		Logger: slog.New(slog.NewTextHandler(io.Discard, nil)),
	})
	subs := NewSubscriptionsService(pool, identity)
	geo := NewGeographyService(pool, identity)
	biz := NewBusinessesService(pool, identity, geo, subs)
	LinkSubscriptionMetrics(subs, biz)
	biz.SetCityNames(geo)
	gw := fake.New("secreto", "https://api.test")
	subs.SetPayments(gw, "https://app.test/pagos/resultado")
	files, err := media.NewLocal(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	purger := businessPurger{steps: []interface {
		PurgeBusiness(ctx context.Context, businessID uuid.UUID) error
	}{notifpg.NewStore(pool, nil), schedpg.NewStore(pool), idpg.NewStore(pool, nil), bizpg.NewStore(pool)}, files: files}
	subs.SetPurger(purger)
	admin := identitycontract.Principal{UserID: uuid.Must(uuid.NewV7()), IsPlatformAdmin: true}

	create := func(owner identitycontract.Principal, name string) uuid.UUID {
		t.Helper()
		b, err := biz.CreateOwnBusiness(ctx, owner, bizapp.BusinessInput{
			Types: []string{"barberia"}, Name: name, ContactPhone: "3001234567", CityID: pgtest.SeedCaliID, AddressLine: "Calle 1",
		})
		if err != nil {
			t.Fatal(err)
		}
		return b.ID()
	}
	pay := func(owner identitycontract.Principal, id uuid.UUID, plan, outcome string) {
		t.Helper()
		res, err := subs.Checkout(ctx, owner, id, subapp.CheckoutInput{Plan: plan, Period: "MONTHLY"})
		if err != nil {
			t.Fatal(err)
		}
		body, sig, err := gw.SignedEvent(res.Payment.Reference, outcome, res.Payment.Amount, res.Payment.Currency)
		if err != nil {
			t.Fatal(err)
		}
		if err := subs.HandlePaymentEvent(ctx, fake.Name, body, func(string) string { return sig }); err != nil {
			t.Fatal(err)
		}
	}
	exec := func(q string, args ...any) {
		t.Helper()
		if _, err := pool.Exec(ctx, q, args...); err != nil {
			t.Fatal(err)
		}
	}

	ana, _ := activeUser(t, pool, "ACTIVE")
	beto, _ := activeUser(t, pool, "ACTIVE")
	owner, other := identitycontract.Principal{UserID: ana}, identitycontract.Principal{UserID: beto}
	first := create(owner, "Barbería Uno")          // Ana's demo
	pay(owner, first, "solo", fake.OutcomeApproved) // paid during the demo
	second := create(owner, "Barbería Dos")         // pending payment
	pay(owner, second, "pro", fake.OutcomeDeclined)
	pay(owner, second, "pro", fake.OutcomeApproved) // PENDING_PAYMENT → ACTIVE
	third := create(other, "Barbería Tres")         // Beto's demo, never paid

	// Beto's demo ends (the hourly job), its retention ends and it is deleted.
	exec(`UPDATE subscriptions SET trial_ends_at = now() - interval '1 minute' WHERE business_id = $1`, third)
	if _, err := subs.ExpireDueTrials(ctx); err != nil {
		t.Fatal(err)
	}
	exec(`UPDATE subscriptions SET expired_at = now() - interval '31 days', deletion_notice_at = now() - interval '8 days' WHERE business_id = $1`, third)
	if err := subs.RunBilling(ctx); err != nil {
		t.Fatal(err)
	}
	if n := count(t, pool, `SELECT count(*) FROM businesses WHERE id = $1`, third); n != 0 {
		t.Fatal("the third business must be deleted")
	}
	if n := count(t, pool, `SELECT count(*) FROM subscription_status_changes WHERE business_id = $1`, third); n != 3 {
		t.Fatalf("history of the deleted business = %d rows, want 3 (created, expired, purged)", n)
	}

	bogota, _ := time.LoadLocation(period.DefaultTimeZone)
	today := time.Now().In(bogota).Format("2006-01-02")
	q := period.Query{From: today, To: today}
	revenue := func() subapp.RevenueFigures {
		t.Helper()
		r, err := subs.RevenueMetrics(ctx, admin, q)
		if err != nil {
			t.Fatal(err)
		}
		if len(r.Currencies) != 1 || r.Currencies[0].Currency != "COP" || len(r.Currencies[0].Series) != 1 ||
			r.Currencies[0].Series[0].Period != today || r.Currencies[0].Series[0].Value != r.Currencies[0].Totals {
			t.Fatalf("revenue %+v", r)
		}
		return r.Currencies[0].Totals
	}
	var paid int64
	if err := pool.QueryRow(ctx, `SELECT sum(amount_minor) FROM payments WHERE status = 'APPROVED'`).Scan(&paid); err != nil {
		t.Fatal(err)
	}
	before := revenue()
	if before.Revenue != paid || before.Payments != 2 || before.Subscribe != paid || before.Failed != 1 || before.FailedAmount == 0 {
		t.Fatalf("revenue %+v (paid %d)", before, paid)
	}

	g, err := subs.GrowthMetrics(ctx, admin, q)
	if err != nil {
		t.Fatal(err)
	}
	want := subapp.GrowthFigures{NewBusinesses: 3, NewTrials: 2, NewUnpaid: 1, FirstPayments: 2, TrialsConverted: 1, TrialsExpired: 1, Purged: 1}
	if g.Totals != want || g.PayingAtStart != 0 || *g.TrialConversionPercent() != 50 || g.ChurnPercent() != nil {
		t.Fatalf("growth %+v, paying at start %d", g.Totals, g.PayingAtStart)
	}
	// Tomorrow both paid businesses are paying (paying during the demo makes it ACTIVE at once).
	tomorrow := time.Now().In(bogota).AddDate(0, 0, 1).Format("2006-01-02")
	if g, err = subs.GrowthMetrics(ctx, admin, period.Query{From: tomorrow, To: tomorrow}); err != nil || g.PayingAtStart != 2 {
		t.Fatalf("paying tomorrow %d: %v", g.PayingAtStart, err)
	}

	s, err := subs.SubscriptionsMetrics(ctx, admin)
	if err != nil {
		t.Fatal(err)
	}
	if s.Total != 2 || s.ByStatus["ACTIVE"] != 2 || s.UpToDate != 2 || len(s.Recurring) != 1 || s.Recurring[0].Paying != 2 ||
		s.Recurring[0].MRR != 2990000+5990000 {
		t.Fatalf("snapshot %+v", s.Snapshot)
	}

	// Deleting a paid business keeps the revenue (no foreign key from the history).
	if err := db.WithTx(ctx, pool, func(tx pgx.Tx) error { return purger.PurgeBusiness(db.ContextWithTx(ctx, tx), second) }); err != nil {
		t.Fatal(err)
	}
	if n := count(t, pool, `SELECT count(*) FROM payments WHERE business_id = $1`, second); n != 0 {
		t.Fatal("its payments go with the business")
	}
	if after := revenue(); after != before {
		t.Fatalf("revenue after the deletion %+v, before %+v", after, before)
	}

	// The businesses that remain, by status, type and place (with the names of geography).
	m, err := biz.BusinessesMetrics(ctx, admin)
	if err != nil {
		t.Fatal(err)
	}
	types := map[string]int{}
	for _, ty := range m.ByType {
		types[ty.Key] = ty.Businesses
	}
	if m.Total != 1 || m.ByStatus["ACTIVE"]+m.ByStatus["PENDING_REVIEW"] != 1 || types["barberia"] != 1 || types["spa"] != 0 ||
		len(m.ByCity) != 1 || m.ByCity[0].CityID != pgtest.SeedCaliID || m.ByCity[0].City != "Cali" || m.ByCity[0].Division == "" ||
		len(m.ByCountry) != 1 || m.ByCountry[0].Code != "CO" || m.ByCountry[0].Name != "Colombia" {
		t.Fatalf("businesses %+v", m)
	}
}
