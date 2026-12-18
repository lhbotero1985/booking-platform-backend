//go:build integration

package app

import (
	"errors"
	"io"
	"log/slog"
	"sync"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	bizapp "github.com/lhbotero1985/booking-platform-backend/internal/modules/businesses/application"
	idapp "github.com/lhbotero1985/booking-platform-backend/internal/modules/identity/application"
	"github.com/lhbotero1985/booking-platform-backend/internal/modules/identity/application/apptest"
	identitycontract "github.com/lhbotero1985/booking-platform-backend/internal/modules/identity/contract"
	idpg "github.com/lhbotero1985/booking-platform-backend/internal/modules/identity/infrastructure/postgres"
	profapp "github.com/lhbotero1985/booking-platform-backend/internal/modules/professionals/application"
	subapp "github.com/lhbotero1985/booking-platform-backend/internal/modules/subscriptions/application"
	"github.com/lhbotero1985/booking-platform-backend/internal/platform/clock"
	"github.com/lhbotero1985/booking-platform-backend/internal/platform/pgtest"
)

// TestPlansOnPostgres (ADR-0023): the plans of migration 00032, the professionals limit under
// concurrent creations (the subscription's lock serializes them), the plan change refused below
// the active professionals, the editing of plans and the one-demo-per-account index.
func TestPlansOnPostgres(t *testing.T) {
	ctx := t.Context()
	pool := migratedPool(t)
	identity := idapp.NewService(idapp.Deps{
		Store: idpg.NewStore(pool, nil), Hasher: &apptest.Hasher{}, Mailer: &apptest.Mailer{}, Clock: clock.System{},
		Logger: slog.New(slog.NewTextHandler(io.Discard, nil)),
	})
	subs := NewSubscriptionsService(pool, identity)
	biz := NewBusinessesService(pool, identity, NewGeographyService(pool, identity), subs)
	profs := NewProfessionalsService(pool, identity)
	LinkPlanLimits(subs, profs)
	admin := identitycontract.Principal{UserID: uuid.Must(uuid.NewV7()), IsPlatformAdmin: true}

	plans, err := subs.ActivePlans(ctx)
	if err != nil || len(plans) != 4 {
		t.Fatalf("plans = %+v, %v", plans, err)
	}
	// Migration 00066 (phase PG): Booka Gratis first, and what each plan includes.
	for i, want := range []struct {
		key           string
		max           int // 0: unlimited
		month, annum  int64
		appointments  int // 0: unlimited
		whatsapp      bool
		conversations int
		powered       bool
	}{
		{"gratis", 1, 0, 0, 50, false, 0, true},
		{"solo", 1, 2990000, 28704000, 0, true, 300, false},
		{"pro", 5, 5990000, 57504000, 0, true, 1000, false},
		{"premium", 0, 8990000, 86208000, 0, true, 3000, false},
	} {
		p := plans[i]
		gotMax, gotAppts := 0, 0
		if p.MaxProfessionals != nil {
			gotMax = *p.MaxProfessionals
		}
		if p.MonthlyAppointments != nil {
			gotAppts = *p.MonthlyAppointments
		}
		if p.Key != want.key || gotMax != want.max || p.MonthlyPrice != want.month || p.AnnualPrice != want.annum || p.Currency != "COP" ||
			gotAppts != want.appointments || p.WhatsAppNotifications != want.whatsapp || p.AssistantConversations != want.conversations ||
			p.PoweredByBooka != want.powered {
			t.Errorf("plan %d = %+v, want %+v", i, p, want)
		}
	}
	// The prices are both 0 (the free plan) or both in the paid ranges.
	if _, err := pool.Exec(ctx, `UPDATE plans SET monthly_price_minor = 0 WHERE key = 'solo'`); err == nil {
		t.Error("a paid plan at 0 must violate plans_prices_valid")
	}
	if _, err := pool.Exec(ctx, `UPDATE plans SET monthly_appointments = 0 WHERE key = 'gratis'`); err == nil {
		t.Error("0 appointments must violate the check")
	}

	ownerID, _ := activeUser(t, pool, "ACTIVE")
	owner := identitycontract.Principal{UserID: ownerID}
	b, err := biz.CreateOwnBusiness(ctx, owner, bizapp.BusinessInput{
		Types: []string{"barberia"}, Name: "Barbería Planes", ContactPhone: "3001234567", CityID: pgtest.SeedCaliID, AddressLine: "Calle 1",
	})
	if err != nil {
		t.Fatal(err)
	}
	if n := count(t, pool, `SELECT count(*) FROM subscriptions WHERE business_id = $1 AND trial_owner_id = $2 AND status = 'TRIALING'`, b.ID(), ownerID); n != 1 {
		t.Fatalf("the first business must carry the account's demo")
	}
	// The unique index is the safety net of one demo per account.
	other, _ := activeUser(t, pool, "ACTIVE")
	otherBiz, err := biz.CreateOwnBusiness(ctx, identitycontract.Principal{UserID: other}, bizapp.BusinessInput{
		Types: []string{"spa"}, Name: "Spa Otro", ContactPhone: "3001234567", CityID: pgtest.SeedCaliID, AddressLine: "Calle 2",
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `UPDATE subscriptions SET trial_owner_id = $1 WHERE business_id = $2`, ownerID, otherBiz.ID()); err == nil {
		t.Error("two demos of one account must violate subscriptions_one_trial_per_owner")
	}

	// 12 simultaneous creations in a demo (5): exactly 5 professionals.
	created, refused := createConcurrently(t, pool, profs, owner, b.ID(), 12)
	if created != 5 || refused != 7 {
		t.Fatalf("concurrent creations: %d created, %d refused; want 5 and 7", created, refused)
	}
	if n := count(t, pool, `SELECT count(*) FROM professionals WHERE business_id = $1 AND status = 'ACTIVE'`, b.ID()); n != 5 {
		t.Fatalf("active professionals = %d, want 5", n)
	}

	// Plan changes: Solo is too small for 5; Pro fits; Premium is unlimited.
	var small *subapp.PlanTooSmallError
	if _, err := subs.ChangePlan(ctx, admin, b.ID(), "solo"); !errors.As(err, &small) || small.Active != 5 || small.Max != 1 {
		t.Fatalf("change to solo with 5 active: %v", err)
	}
	if sub, err := subs.ChangePlan(ctx, admin, b.ID(), "pro"); err != nil || sub.PlanKey != "pro" {
		t.Fatalf("change to pro: %+v %v", sub, err)
	}
	var plan string
	if err := pool.QueryRow(ctx, `SELECT plan_key FROM subscriptions WHERE business_id = $1`, b.ID()).Scan(&plan); err != nil || plan != "pro" {
		t.Errorf("stored plan = %q %v", plan, err)
	}
	if _, err := subs.ChangePlan(ctx, admin, b.ID(), "premium"); err != nil {
		t.Fatal(err)
	}
	if created, _ := createConcurrently(t, pool, profs, owner, b.ID(), 3); created != 3 {
		t.Errorf("premium must take every professional, created %d", created)
	}
	if n := count(t, pool, `SELECT count(*) FROM audit_log WHERE business_id = $1 AND action = 'subscription.plan_changed'`, b.ID()); n != 2 {
		t.Errorf("plan change audit entries = %d, want 2", n)
	}
	if sum, err := subs.SummaryOf(ctx, b.ID()); err != nil || sum.PlanName != "Booka Premium" || sum.MaxProfessionals != nil {
		t.Errorf("summary = %+v %v", sum, err)
	}

	// Editing plans: the name is unique without case; an unlimited plan stores NULL.
	if _, err := subs.UpdatePlan(ctx, admin, "pro", subapp.PlanPatch{Name: ptrTo("BOOKA SOLO")}); !errors.Is(err, subapp.ErrPlanNameTaken) {
		t.Errorf("taken name: %v", err)
	}
	p, err := subs.UpdatePlan(ctx, admin, "pro", subapp.PlanPatch{SetMaxProfessionals: true, MonthlyPrice: ptrTo(int64(6490000))})
	if err != nil || p.MaxProfessionals != nil || p.MonthlyPrice != 6490000 {
		t.Fatalf("update pro: %+v %v", p, err)
	}
	if n := count(t, pool, `SELECT count(*) FROM plans WHERE key = 'pro' AND max_professionals IS NULL AND monthly_price_minor = 6490000`); n != 1 {
		t.Error("the plan change was not stored")
	}
	// What a plan includes is stored too (phase PG); the free plan is never assigned.
	if _, err := subs.UpdatePlan(ctx, admin, "gratis", subapp.PlanPatch{
		SetMonthlyAppointments: true, MonthlyAppointments: ptrTo(60), WhatsAppNotifications: ptrTo(true), AssistantConversations: ptrTo(5),
	}); err != nil {
		t.Fatal(err)
	}
	if n := count(t, pool, `SELECT count(*) FROM plans WHERE key = 'gratis' AND monthly_appointments = 60 AND whatsapp_notifications
		AND assistant_conversations = 5 AND powered_by_booka AND monthly_price_minor = 0`); n != 1 {
		t.Error("the free plan change was not stored")
	}
	if _, err := subs.ChangePlan(ctx, admin, b.ID(), "gratis"); !errors.Is(err, subapp.ErrPlanNotPurchasable) {
		t.Errorf("assign the free plan: %v", err)
	}
	if f, err := subs.FeaturesOf(ctx, b.ID()); err != nil || f.AssistantConversations != 3000 || f.MonthlyAppointments != nil {
		t.Errorf("premium features = %+v %v", f, err)
	}
	if _, err := subs.UpdatePlan(ctx, admin, "gold", subapp.PlanPatch{Active: ptrTo(false)}); !errors.Is(err, subapp.ErrPlanNotFound) {
		t.Errorf("unknown plan: %v", err)
	}
	if n := count(t, pool, `SELECT count(*) FROM audit_log WHERE action = 'plan.updated'`); n != 2 {
		t.Errorf("plan audit entries = %d, want 1", n)
	}
}

// createConcurrently starts n professional creations at once (new verified accounts) and counts
// the created ones and those refused by the plan.
func createConcurrently(t *testing.T, pool *pgxpool.Pool, profs *profapp.Service, owner identitycontract.Principal, businessID uuid.UUID, n int) (created, refused int) {
	t.Helper()
	ctx := t.Context()
	emails := make([]string, n)
	for i := range emails {
		_, emails[i] = activeUser(t, pool, "ACTIVE")
	}
	// Open every connection of the pool first, so the creations really overlap.
	var conns []*pgxpool.Conn
	for range pool.Config().MaxConns {
		c, err := pool.Acquire(ctx)
		if err != nil {
			t.Fatal(err)
		}
		conns = append(conns, c)
	}
	for _, c := range conns {
		c.Release()
	}
	var (
		wg   sync.WaitGroup
		mu   sync.Mutex
		gate = make(chan struct{})
	)
	for i := range n {
		wg.Add(1)
		go func() {
			defer wg.Done()
			<-gate
			_, err := profs.Create(ctx, owner, businessID, profapp.CreateInput{Email: emails[i], DisplayName: "Profesional"})
			var limit *profapp.PlanLimitError
			mu.Lock()
			defer mu.Unlock()
			switch {
			case err == nil:
				created++
			case errors.As(err, &limit):
				refused++
			default:
				t.Errorf("creation %d: %v", i, err)
			}
		}()
	}
	close(gate)
	wg.Wait()
	return created, refused
}
