//go:build integration

package app

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"

	bizapp "github.com/lhbotero1985/booking-platform-backend/internal/modules/businesses/application"
	bizpg "github.com/lhbotero1985/booking-platform-backend/internal/modules/businesses/infrastructure/postgres"
	idapp "github.com/lhbotero1985/booking-platform-backend/internal/modules/identity/application"
	"github.com/lhbotero1985/booking-platform-backend/internal/modules/identity/application/apptest"
	identitycontract "github.com/lhbotero1985/booking-platform-backend/internal/modules/identity/contract"
	idpg "github.com/lhbotero1985/booking-platform-backend/internal/modules/identity/infrastructure/postgres"
	prosapp "github.com/lhbotero1985/booking-platform-backend/internal/modules/prospecting/application"
	prosdomain "github.com/lhbotero1985/booking-platform-backend/internal/modules/prospecting/domain"
	prospg "github.com/lhbotero1985/booking-platform-backend/internal/modules/prospecting/infrastructure/postgres"
	"github.com/lhbotero1985/booking-platform-backend/internal/platform/clock"
	"github.com/lhbotero1985/booking-platform-backend/internal/platform/jobs"
	"github.com/lhbotero1985/booking-platform-backend/internal/platform/pgtest"
)

// scriptedPlaces is Google for the test: barbershops only around one point of Cali. The first
// grid cell that holds the point answers 60 places (Google's cap), so the sweep must split it;
// its quarters answer 2 more each. Place "p-7" was lost by Google; "p-3" has the phone of a Booka
// business; "p-5" uses a competitor; every third place has no website.
type scriptedPlaces struct {
	mu            sync.Mutex
	searches      int
	details       int
	splitSearches int
}

var hotspot = prosdomain.LatLng{Lat: 3.4500, Lng: -76.5300}

func (s *scriptedPlaces) SearchIDs(_ context.Context, req prosapp.SearchRequest) (prosapp.SearchPage, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.searches++
	a := req.Area
	if req.Type != "barber_shop" {
		return prosapp.SearchPage{}, nil
	}
	if a.SideDegrees() < prosdomain.CellDegrees*0.9 { // a quarter of the split cell
		s.splitSearches++
		c := prosdomain.LatLng{Lat: (a.Low.Lat + a.High.Lat) / 2, Lng: (a.Low.Lng + a.High.Lng) / 2}
		return prosapp.SearchPage{IDs: []string{fmt.Sprintf("q-%.4f%.4f-a", c.Lat, c.Lng), fmt.Sprintf("q-%.4f%.4f-b", c.Lat, c.Lng)}}, nil
	}
	if hotspot.Lat < a.Low.Lat || hotspot.Lat >= a.High.Lat || hotspot.Lng < a.Low.Lng || hotspot.Lng >= a.High.Lng {
		return prosapp.SearchPage{}, nil
	}
	page := 1
	if req.PageToken != "" {
		_, _ = fmt.Sscanf(req.PageToken, "page%d", &page)
	}
	out := prosapp.SearchPage{}
	for i := (page-1)*20 + 1; i <= page*20; i++ {
		out.IDs = append(out.IDs, fmt.Sprintf("p-%d", i))
	}
	if page < 3 {
		out.NextPageToken = fmt.Sprintf("page%d", page+1)
	}
	return out, nil
}

func (s *scriptedPlaces) Details(_ context.Context, placeID string) (prosdomain.Details, error) {
	s.mu.Lock()
	s.details++
	s.mu.Unlock()
	if placeID == "p-7" {
		return prosdomain.Details{}, prosapp.ErrPlaceNotFound
	}
	var n int
	_, _ = fmt.Sscanf(placeID, "p-%d", &n)
	d := prosdomain.Details{
		Name: "Barbería " + placeID, Address: "Cali", Phone: fmt.Sprintf("+5730055510%02d", n%100),
		Rating: 4.5, RatingsCount: 10 + n, HasHours: true, GoogleStatus: prosdomain.GoogleOperational, Lat: 3.45, Lng: -76.53,
	}
	switch {
	case placeID == "p-3":
		d.Phone = "+573005559999" // the Booka business below
	case placeID == "p-5":
		d.Website = "https://booksy.com/es-co/x"
	case n%3 != 0:
		d.Website = "https://barberia-" + placeID + ".example.test"
	}
	return d, nil
}

// TestProspectingOnPostgres (PR-1..PR-4, ADR-0045): only the platform administrator; the sweep
// splits the cells that hit Google's cap, details the new places within the month's budget and
// leaves the rest pending; the list hides the Booka businesses, the closed places and the ones
// not to contact; opening a card refreshes old details and is audited; status, AI mark and notes;
// one sweep at a time; the hourly tick starts the weekly one.
func TestProspectingOnPostgres(t *testing.T) {
	ctx := t.Context()
	pool := migratedPool(t)
	identity := idapp.NewService(idapp.Deps{
		Store: idpg.NewStore(pool, nil), Hasher: &apptest.Hasher{}, Mailer: &apptest.Mailer{}, Clock: clock.System{},
		Logger: slog.New(slog.NewTextHandler(io.Discard, nil)),
	})
	inserter, err := jobs.NewInsertClient(pool, slog.New(slog.NewTextHandler(io.Discard, nil)))
	if err != nil {
		t.Fatal(err)
	}
	subs := NewSubscriptionsService(pool, identity)
	biz := NewBusinessesService(pool, identity, NewGeographyService(pool, identity), subs)
	ownerID, _ := activeUser(t, pool, "ACTIVE")
	if _, err := biz.CreateOwnBusiness(ctx, identitycontract.Principal{UserID: ownerID}, bizapp.BusinessInput{
		Types: []string{"barberia"}, Name: "Barbería Ya En Booka", ContactPhone: "3005559999", CityID: pgtest.SeedCaliID, AddressLine: "Calle 1",
	}); err != nil {
		t.Fatal(err)
	}

	google := &scriptedPlaces{}
	loc := time.FixedZone("Bogota", -5*3600)
	service := func(budgetUSD int64, places prosapp.Places) *prosapp.Service {
		return prosapp.NewService(prosapp.Deps{
			Store: prospg.NewStore(pool, inserter), Places: places, Booka: knownBusinesses{bizpg.NewStore(pool)}, Authz: identity,
			Clock:  clock.System{},
			Config: prosapp.Config{Configured: true, Cities: []string{"cali"}, BudgetMicros: budgetUSD * 1_000_000, Location: loc},
		})
	}
	admin := identitycontract.Principal{UserID: ownerID, IsPlatformAdmin: true}
	someone := identitycontract.Principal{UserID: ownerID}

	// Only the platform administrator.
	if _, err := service(10, google).Summary(ctx, someone); !errors.Is(err, identitycontract.ErrForbidden) {
		t.Fatalf("non-admin summary: %v", err)
	}
	// Without a key nothing runs.
	off := prosapp.NewService(prosapp.Deps{Store: prospg.NewStore(pool, inserter), Authz: identity, Config: prosapp.Config{Cities: []string{"cali"}}})
	if _, err := off.StartSweep(ctx, admin); !errors.Is(err, prosapp.ErrNotConfigured) {
		t.Fatalf("unconfigured start: %v", err)
	}
	if started, err := off.Tick(ctx); started || err != nil {
		t.Fatalf("unconfigured tick: %v %v", started, err)
	}

	// The free details of the month are used up and the budget is 0: the sweep finds the places
	// but details none.
	month := time.Now().UTC()
	if _, err := pool.Exec(ctx, `INSERT INTO prospect_usage (month, detail_calls) VALUES ($1, 1000)`,
		time.Date(month.Year(), month.Month(), 1, 0, 0, 0, 0, time.UTC)); err != nil {
		t.Fatal(err)
	}
	run := func(svc *prosapp.Service) prosdomain.Sweep {
		t.Helper()
		sw, err := svc.StartSweep(ctx, admin)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := svc.StartSweep(ctx, admin); !errors.Is(err, prosapp.ErrSweepRunning) {
			t.Fatalf("second sweep: %v", err)
		}
		if err := svc.RunSweep(ctx, sw.ID); err != nil {
			t.Fatal(err)
		}
		list, err := svc.Sweeps(ctx, admin)
		if err != nil || len(list) == 0 || list[0].ID != sw.ID {
			t.Fatalf("sweeps %v %v", list, err)
		}
		return list[0]
	}
	sw := run(service(0, google))
	if sw.Status != prosdomain.SweepDone || sw.NewPlaces != 68 || sw.Detailed != 0 || sw.Pending != 68 || sw.CostMicros != 0 {
		t.Fatalf("sweep without budget: %+v", sw)
	}
	if google.splitSearches != 4 {
		t.Errorf("split searches = %d, want 4 (one saturated cell split in quarters)", google.splitSearches)
	}
	if google.details != 0 {
		t.Errorf("details called %d times without budget", google.details)
	}

	// A budget of 0.20 USD pays 10 details; the rest wait.
	sw = run(service(0, google)) // still nothing
	if sw.NewPlaces != 0 || sw.Detailed != 0 {
		t.Fatalf("repeat sweep: %+v", sw)
	}
	small := prosapp.NewService(prosapp.Deps{
		Store: prospg.NewStore(pool, inserter), Places: google, Booka: knownBusinesses{bizpg.NewStore(pool)}, Authz: identity,
		Config: prosapp.Config{Configured: true, Cities: []string{"cali"}, BudgetMicros: 200_000, Location: loc},
	})
	sw = run(small)
	if sw.Detailed != 10 || sw.Pending != 58 || sw.CostMicros != 200_000 {
		t.Fatalf("sweep with 0.20 USD: %+v", sw)
	}
	sw = run(service(10, google))
	if sw.Detailed != 58 || sw.Pending != 0 || sw.Status != prosdomain.SweepDone {
		t.Fatalf("sweep with 10 USD: %+v", sw)
	}
	svc := service(10, google)

	// The list: 68 places minus the Booka business (p-3) and the lost one (p-7).
	items, total, err := svc.List(ctx, admin, prosapp.ListInput{Limit: 100})
	if err != nil || total != 66 || len(items) != 66 {
		t.Fatalf("list: %d/%d %v", len(items), total, err)
	}
	for i, p := range items {
		if p.PlaceID == "p-3" || p.PlaceID == "p-7" {
			t.Fatalf("hidden place listed: %s", p.PlaceID)
		}
		if i > 0 && p.Score > items[i-1].Score {
			t.Fatalf("not sorted by score at %d", i)
		}
	}
	noWeb, nTotal, err := svc.List(ctx, admin, prosapp.ListInput{NoWebsite: true, WithPhone: true, Limit: 100})
	if err != nil || nTotal == 0 || nTotal >= total {
		t.Fatalf("no-website list %d %v", nTotal, err)
	}
	for _, p := range noWeb {
		if p.WebsiteKind != prosdomain.WebsiteNone || p.Details.Phone == "" {
			t.Fatalf("no-website item %+v", p)
		}
	}
	if _, _, err := svc.List(ctx, admin, prosapp.ListInput{City: "bogota", Sort: "nope", MinScore: 101}); err == nil {
		t.Fatal("invalid filters accepted")
	} else {
		var verr *prosapp.ValidationError
		if !errors.As(err, &verr) || len(verr.Fields) != 3 {
			t.Fatalf("filters: %v", err)
		}
	}
	page2, total2, err := svc.List(ctx, admin, prosapp.ListInput{Limit: 50, Offset: 50})
	if err != nil || len(page2) != 16 || total2 != 66 {
		t.Fatalf("page 2: %d/%d %v", len(page2), total2, err)
	}
	if _, totalPast, err := svc.List(ctx, admin, prosapp.ListInput{Limit: 50, Offset: 500}); err != nil || totalPast != 66 {
		t.Fatalf("past the end: %d %v", totalPast, err)
	}
	found, _, err := svc.List(ctx, admin, prosapp.ListInput{Search: "p-12", Limit: 10})
	if err != nil || len(found) != 1 || found[0].PlaceID != "p-12" {
		t.Fatalf("search: %v %v", found, err)
	}

	// The card: audited, and old details are asked again.
	target := found[0]
	if _, err := pool.Exec(ctx, `UPDATE prospects SET details_at = now() - interval '3 days' WHERE id = $1`, target.ID); err != nil {
		t.Fatal(err)
	}
	before := google.details
	card, err := svc.Get(ctx, admin, target.ID)
	if err != nil || !card.Refreshed || google.details != before+1 {
		t.Fatalf("card refresh: %+v %v (details %d→%d)", card.Refreshed, err, before, google.details)
	}
	if card, err = svc.Get(ctx, admin, target.ID); err != nil || card.Refreshed {
		t.Fatalf("fresh card refreshed again: %v", err)
	}
	var viewed int
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM audit_log WHERE action = 'admin.prospect_viewed' AND resource_id = $1`, target.ID.String()).Scan(&viewed); err != nil || viewed != 2 {
		t.Fatalf("viewed audits %d %v", viewed, err)
	}
	if _, err := svc.Get(ctx, admin, uuid.Must(uuid.NewV7())); !errors.Is(err, prosapp.ErrNotFound) {
		t.Fatalf("unknown card: %v", err)
	}

	// Status, AI mark and notes.
	bad := "SOMETHING"
	if _, err := svc.Update(ctx, admin, target.ID, prosapp.UpdateInput{Status: &bad}); err == nil {
		t.Fatal("bad status accepted")
	}
	dnc, yes := "DO_NOT_CONTACT", "YES"
	upd, err := svc.Update(ctx, admin, target.ID, prosapp.UpdateInput{Status: &dnc, AIUse: &yes})
	if err != nil || upd.Status != prosdomain.StatusDoNotContact || upd.AIUse != prosdomain.AIYes || upd.UpdatedBy == nil {
		t.Fatalf("update: %+v %v", upd, err)
	}
	if _, total3, _ := svc.List(ctx, admin, prosapp.ListInput{}); total3 != 65 {
		t.Fatalf("do-not-contact still listed: %d", total3)
	}
	if only, n, _ := svc.List(ctx, admin, prosapp.ListInput{Status: "DO_NOT_CONTACT"}); n != 1 || only[0].ID != target.ID {
		t.Fatalf("do-not-contact filter: %d", n)
	}
	if _, err := svc.AddNote(ctx, admin, target.ID, "   "); err == nil {
		t.Fatal("empty note accepted")
	}
	if _, err := svc.AddNote(ctx, admin, target.ID, "Llamé el 22/12: no le interesa."); err != nil {
		t.Fatal(err)
	}
	if card, err = svc.Get(ctx, admin, target.ID); err != nil || len(card.Notes) != 1 {
		t.Fatalf("notes %v %v", card.Notes, err)
	}

	// The figures.
	o, err := svc.Summary(ctx, admin)
	if err != nil {
		t.Fatal(err)
	}
	if !o.Configured || o.Totals.Total != 66 || o.Totals.InBooka != 1 || o.Totals.Closed != 1 || o.Totals.Pending != 0 ||
		o.MonthDetailCalls != 1000+69 || o.LastSweep == nil {
		t.Fatalf("summary %+v", o)
	}

	// The hourly tick: a sweep already ran in this week's slot, so nothing starts; without one it
	// starts the weekly sweep.
	if started, err := svc.Tick(ctx); err != nil || started {
		t.Fatalf("tick after this week's sweeps: %v %v", started, err)
	}
	if _, err := pool.Exec(ctx, `UPDATE prospect_sweeps SET started_at = started_at - interval '8 days'`); err != nil {
		t.Fatal(err)
	}
	if started, err := svc.Tick(ctx); err != nil || !started {
		t.Fatalf("weekly tick: %v %v", started, err)
	}
	var scheduled int
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM prospect_sweeps WHERE trigger = 'SCHEDULED' AND status = 'RUNNING'`).Scan(&scheduled); err != nil || scheduled != 1 {
		t.Fatalf("scheduled sweeps %d %v", scheduled, err)
	}
	var queued int
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM river_job WHERE kind = 'prospecting.sweep'`).Scan(&queued); err != nil || queued != 5 {
		t.Fatalf("queued sweep jobs %d %v", queued, err)
	}
}

// cappedPlaces is Google with its daily cap on Place Details: three places of every category
// around one point of Cali, and ErrQuota once the details of the day run out.
type cappedPlaces struct {
	mu       sync.Mutex
	searches int
	details  int
	left     int // details left today
}

func (c *cappedPlaces) SearchIDs(_ context.Context, req prosapp.SearchRequest) (prosapp.SearchPage, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.searches++
	a := req.Area
	if hotspot.Lat < a.Low.Lat || hotspot.Lat >= a.High.Lat || hotspot.Lng < a.Low.Lng || hotspot.Lng >= a.High.Lng {
		return prosapp.SearchPage{}, nil
	}
	return prosapp.SearchPage{IDs: []string{req.Type + "-1", req.Type + "-2", req.Type + "-3"}}, nil
}

func (c *cappedPlaces) Details(_ context.Context, placeID string) (prosdomain.Details, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.left <= 0 {
		return prosdomain.Details{}, prosapp.ErrQuota
	}
	c.left--
	c.details++
	return prosdomain.Details{Name: "Negocio " + placeID, Address: "Cali", Phone: "+573005551000", RatingsCount: 20,
		Rating: 4.6, GoogleStatus: prosdomain.GoogleOperational, Lat: 3.45, Lng: -76.53}, nil
}

// TestProspectingDailyDetailsOnPostgres (ADR-0045, after the first real sweep in QA): Google's
// daily cap on details ends a sweep DONE with QUOTA and the categories take turns; from 07:00
// Bogota the hourly tick starts a details-only run (no search) while places are pending and the
// month's budget allows it, once a day.
func TestProspectingDailyDetailsOnPostgres(t *testing.T) {
	ctx := t.Context()
	pool := migratedPool(t)
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	identity := idapp.NewService(idapp.Deps{
		Store: idpg.NewStore(pool, nil), Hasher: &apptest.Hasher{}, Mailer: &apptest.Mailer{}, Clock: clock.System{}, Logger: logger,
	})
	inserter, err := jobs.NewInsertClient(pool, logger)
	if err != nil {
		t.Fatal(err)
	}
	loc := time.FixedZone("Bogota", -5*3600)
	// Wednesday 2026-12-23 08:00 Bogota: after this week's slot (Monday 06:00) and today's 07:00.
	clk := clock.NewFixed(time.Date(2026, 12, 23, 8, 0, 0, 0, loc))
	google := &cappedPlaces{left: 4}
	service := func(budgetUSD int64) *prosapp.Service {
		return prosapp.NewService(prosapp.Deps{
			Store: prospg.NewStore(pool, inserter), Places: google, Booka: knownBusinesses{bizpg.NewStore(pool)}, Authz: identity,
			Clock: clk, Config: prosapp.Config{Configured: true, Cities: []string{"cali"}, BudgetMicros: budgetUSD * 1_000_000, Location: loc},
		})
	}
	svc := service(10)
	ownerID, _ := activeUser(t, pool, "ACTIVE")
	admin := identitycontract.Principal{UserID: ownerID, IsPlatformAdmin: true}
	last := func() prosdomain.Sweep {
		t.Helper()
		list, err := svc.Sweeps(ctx, admin)
		if err != nil || len(list) == 0 {
			t.Fatalf("sweeps %v %v", list, err)
		}
		return list[0]
	}
	tick := func(want bool) {
		t.Helper()
		if started, err := svc.Tick(ctx); err != nil || started != want {
			t.Fatalf("tick = %v %v, want %v", started, err, want)
		}
	}
	// backdate moves every sweep to 06:30 of the fixed day: this week's sweep ran, today's didn't.
	backdate := func() {
		t.Helper()
		if _, err := pool.Exec(ctx, `UPDATE prospect_sweeps SET started_at = $1`, time.Date(2026, 12, 23, 6, 30, 0, 0, loc)); err != nil {
			t.Fatal(err)
		}
	}

	// A sweep finds 18 places (3 of each of the 6 categories); Google stops the details after 4.
	sw, err := svc.StartSweep(ctx, admin)
	if err != nil {
		t.Fatal(err)
	}
	if err := svc.RunSweep(ctx, sw.ID); err != nil {
		t.Fatalf("a capped sweep must not fail the job: %v", err)
	}
	got := last()
	if got.Status != prosdomain.SweepDone || got.Error != "QUOTA" || got.NewPlaces != 18 || got.Detailed != 4 || got.Pending != 14 {
		t.Fatalf("capped sweep: %+v", got)
	}
	var categories int
	if err := pool.QueryRow(ctx, `SELECT count(DISTINCT category) FROM prospects WHERE details_at IS NOT NULL`).Scan(&categories); err != nil || categories != 4 {
		t.Fatalf("the 4 detailed places span %d categories (%v), want 4: the categories take turns", categories, err)
	}

	// Today's run already happened (the sweep started after 07:00).
	tick(false)
	// Before 07:00 a new day's run does not start.
	backdate()
	clk.Set(time.Date(2026, 12, 23, 6, 45, 0, 0, loc))
	tick(false)
	// From 07:00: a details-only run, no searches; Google caps it again (6 more).
	clk.Set(time.Date(2026, 12, 23, 9, 0, 0, 0, loc))
	google.left = 6
	searches := google.searches
	tick(true)
	got = last()
	if got.Trigger != prosdomain.TriggerDetails || got.Status != prosdomain.SweepRunning {
		t.Fatalf("daily run: %+v", got)
	}
	tick(false) // one at a time
	if err := svc.RunSweep(ctx, got.ID); err != nil {
		t.Fatal(err)
	}
	got = last()
	if got.Status != prosdomain.SweepDone || got.Error != "QUOTA" || got.SearchCalls != 0 || got.Detailed != 6 || got.Pending != 8 || google.searches != searches {
		t.Fatalf("capped daily run: %+v (searches %d → %d)", got, searches, google.searches)
	}

	// No budget left this month: no run even with places pending.
	backdate()
	if _, err := pool.Exec(ctx, `UPDATE prospect_usage SET detail_calls = 1000`); err != nil {
		t.Fatal(err)
	}
	svc = service(0)
	tick(false)
	if _, err := pool.Exec(ctx, `UPDATE prospect_usage SET detail_calls = 10`); err != nil {
		t.Fatal(err)
	}
	svc = service(10)

	// The next run details the rest without a cap and ends clean.
	google.left = 100
	tick(true)
	got = last()
	if err := svc.RunSweep(ctx, got.ID); err != nil {
		t.Fatal(err)
	}
	got = last()
	if got.Status != prosdomain.SweepDone || got.Error != "" || got.Detailed != 8 || got.Pending != 0 {
		t.Fatalf("last daily run: %+v", got)
	}
	// Nothing pending: no more daily runs.
	backdate()
	tick(false)
}
