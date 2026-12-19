//go:build integration

package app

import (
	"errors"
	"fmt"
	"io"
	"log/slog"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"

	bizapp "github.com/lhbotero1985/booking-platform-backend/internal/modules/businesses/application"
	"github.com/lhbotero1985/booking-platform-backend/internal/modules/businesses/domain"
	idapp "github.com/lhbotero1985/booking-platform-backend/internal/modules/identity/application"
	"github.com/lhbotero1985/booking-platform-backend/internal/modules/identity/application/apptest"
	identitycontract "github.com/lhbotero1985/booking-platform-backend/internal/modules/identity/contract"
	idpg "github.com/lhbotero1985/booking-platform-backend/internal/modules/identity/infrastructure/postgres"
	subscriptions "github.com/lhbotero1985/booking-platform-backend/internal/modules/subscriptions/contract"
	"github.com/lhbotero1985/booking-platform-backend/internal/platform/clock"
	"github.com/lhbotero1985/booking-platform-backend/internal/platform/pgtest"
)

// TestSelfServiceOnboardingOnPostgres (ADR-0018): business ACTIVE + OWNER + 7-day demo commit
// together; one demo per account (the next one starts on Booka Gratis, phase PG) and no other
// business while that one is on it, even under concurrent requests; once it is paid, the
// account creates more (paid businesses have no limit); the Idempotency-Key gives one business;
// ended demos go down to Booka Gratis with the real SQL of the hourly job.
func TestSelfServiceOnboardingOnPostgres(t *testing.T) {
	ctx := t.Context()
	pool := migratedPool(t)
	identity := idapp.NewService(idapp.Deps{
		Store: idpg.NewStore(pool, nil), Hasher: &apptest.Hasher{}, Mailer: &apptest.Mailer{}, Clock: clock.System{},
		Logger: slog.New(slog.NewTextHandler(io.Discard, nil)),
	})
	subs := NewSubscriptionsService(pool, identity)
	biz := NewBusinessesService(pool, identity, NewGeographyService(pool, identity), subs)
	userID, _ := activeUser(t, pool, "ACTIVE")
	owner := identitycontract.Principal{UserID: userID}
	in := bizapp.BusinessInput{Types: []string{"barberia"}, Name: "Barbería Autoservicio", ContactPhone: "3001234567", CityID: pgtest.SeedCaliID, AddressLine: "Calle 1"}

	// Three simultaneous requests of the same account: the demo, one on Booka Gratis, one refused.
	var wg sync.WaitGroup
	results := make([]error, 3)
	created := make([]*domain.Business, 3)
	for i := range results {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			// Different names: the slugs do not collide, so only the per-account lock serializes them.
			named := in
			named.Name = fmt.Sprintf("%s %d", in.Name, i)
			created[i], results[i] = biz.CreateOwnBusiness(ctx, owner, named)
		}(i)
	}
	wg.Wait()
	var b *domain.Business
	ok, already := 0, 0
	for i, err := range results {
		switch {
		case err == nil:
			ok++
			if count(t, pool, `SELECT count(*) FROM subscriptions WHERE business_id = $1 AND status = 'TRIALING'`, created[i].ID()) == 1 {
				b = created[i]
			}
		case errors.Is(err, subscriptions.ErrUnpaidBusinessPending):
			already++
		default:
			t.Fatalf("request %d: %v", i, err)
		}
	}
	if ok != 2 || already != 1 {
		t.Fatalf("concurrent self-service: %d created, %d refused; want 2 and 1", ok, already)
	}
	if n := count(t, pool, `SELECT count(*) FROM businesses b JOIN memberships m ON m.business_id = b.id
		JOIN subscriptions s ON s.business_id = b.id WHERE m.user_id = $1 AND m.role = 'OWNER' AND s.status = 'TRIALING'
		AND s.trial_owner_id = m.user_id`, userID); n != 1 || b == nil {
		t.Fatalf("businesses owned with the demo = %d, want 1 (one demo per account)", n)
	}
	if n := count(t, pool, `SELECT count(*) FROM businesses b JOIN memberships m ON m.business_id = b.id
		JOIN subscriptions s ON s.business_id = b.id WHERE m.user_id = $1 AND s.status = 'ACTIVE' AND s.plan_key = 'gratis'
		AND s.trial_ends_at IS NULL AND s.trial_owner_id IS NULL`, userID); n != 1 {
		t.Errorf("businesses on Booka Gratis = %d, want 1 (phase PG)", n)
	}
	if b.Status() != domain.StatusActive {
		t.Errorf("status = %s, want ACTIVE", b.Status())
	}
	var status string
	var ends time.Time
	if err := pool.QueryRow(ctx, `SELECT status, trial_ends_at FROM subscriptions WHERE business_id = $1`, b.ID()).Scan(&status, &ends); err != nil {
		t.Fatal(err)
	}
	if status != "TRIALING" || time.Until(ends) < 7*24*time.Hour-time.Minute || time.Until(ends) > 7*24*time.Hour {
		t.Errorf("subscription = %s ending %v", status, ends)
	}
	if n := count(t, pool, `SELECT count(*) FROM audit_log WHERE business_id = $1 AND action IN
		('business.created', 'membership.granted', 'subscription.trial_started')`, b.ID()); n != 3 {
		t.Errorf("audit entries = %d, want 3", n)
	}
	if n := count(t, pool, `SELECT count(*) FROM businesses WHERE name LIKE 'Barbería Autoservicio %'`); n != 2 {
		t.Errorf("businesses with that name = %d: the refused request left a row behind", n)
	}
	if entitled, err := subs.Entitled(ctx, b.ID()); err != nil || !entitled {
		t.Errorf("entitled during the demo: %v %v", entitled, err)
	}
	if n := count(t, pool, `SELECT count(*) FROM subscriptions s JOIN memberships m ON m.business_id = s.business_id
		WHERE m.user_id = $1 AND s.owner_id = m.user_id`, userID); n != 2 {
		t.Errorf("subscriptions with their owner = %d, want 2", n)
	}
	// Paid businesses have no limit: paying the one on Booka Gratis lets the account create another.
	if _, err := pool.Exec(ctx, `UPDATE subscriptions SET plan_key = 'solo' WHERE owner_id = $1 AND plan_key = 'gratis' AND trial_owner_id IS NULL`, userID); err != nil {
		t.Fatal(err)
	}
	third := in
	third.Name = "Barbería Tercera"
	if _, err := biz.CreateOwnBusiness(ctx, owner, third); err != nil {
		t.Fatalf("a business after paying the free one: %v", err)
	}
	third.Name = "Barbería Cuarta"
	if _, err := biz.CreateOwnBusiness(ctx, owner, third); !errors.Is(err, subscriptions.ErrUnpaidBusinessPending) {
		t.Errorf("a fourth while the third is on Booka Gratis: %v", err)
	}

	// P-11: three simultaneous requests with the same Idempotency-Key give one business.
	keyUser, _ := activeUser(t, pool, "ACTIVE")
	keyed := in
	keyed.Name, keyed.IdempotencyKey = "Barbería Con Clave", "portal-create-0001"
	ids := make([]uuid.UUID, 3)
	for i := range ids {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			kb, err := biz.CreateOwnBusiness(ctx, identitycontract.Principal{UserID: keyUser}, keyed)
			if err != nil {
				t.Errorf("keyed request %d: %v", i, err)
				return
			}
			ids[i] = kb.ID()
		}(i)
	}
	wg.Wait()
	if ids[0] != ids[1] || ids[1] != ids[2] || ids[0] == uuid.Nil {
		t.Errorf("same key, businesses %v", ids)
	}
	if n := count(t, pool, `SELECT count(*) FROM businesses WHERE name = 'Barbería Con Clave'`); n != 1 {
		t.Errorf("businesses with the same key = %d, want 1", n)
	}
	keyed.Name = "Otro Nombre"
	if _, err := biz.CreateOwnBusiness(ctx, identitycontract.Principal{UserID: keyUser}, keyed); !errors.Is(err, bizapp.ErrIdempotencyKeyReused) {
		t.Errorf("same key, other data: %v", err)
	}

	// The OWNER manages it: moving to Medellín takes Antioquia as division (location FKs).
	medellin := uuid.MustParse("01a20aae-7e61-7c3f-898e-2a023921bf54")
	updated, err := biz.UpdateBusiness(ctx, owner, b.ID(), bizapp.UpdateInput{CityID: &medellin, AddressLine: ptrTo("Cra 70 # 1-1")})
	if err != nil || updated.Location().CityID != medellin {
		t.Fatalf("owner update: %v %v", updated, err)
	}
	var division uuid.UUID
	if err := pool.QueryRow(ctx, `SELECT division_id FROM businesses WHERE id = $1`, b.ID()).Scan(&division); err != nil ||
		division != uuid.MustParse("01a20aae-7e5a-7f3e-953c-9ec690399d8d") {
		t.Errorf("division after moving = %v, %v", division, err)
	}
	m, err := biz.GetManaged(ctx, owner, b.ID())
	if err != nil || m.Subscription.Status != "TRIALING" || !m.Subscription.Entitled {
		t.Errorf("managed view: %+v %v", m.Subscription, err)
	}
	stranger, _ := activeUser(t, pool, "ACTIVE")
	if _, err := biz.UpdateBusiness(ctx, identitycontract.Principal{UserID: stranger}, b.ID(), bizapp.UpdateInput{Name: ptrTo("Ajena")}); !errors.Is(err, identitycontract.ErrNotFound) {
		t.Errorf("stranger update: %v, want ErrNotFound", err)
	}
	if n := count(t, pool, `SELECT count(*) FROM audit_log WHERE business_id = $1 AND action = 'business.updated'
		AND metadata->>'fields' = 'location'`, b.ID()); n != 1 {
		t.Errorf("business.updated entries = %d", n)
	}

	// The demo ends: the hourly job's SQL moves it to Booka Gratis (phase PG), still visible.
	if _, err := pool.Exec(ctx, `UPDATE subscriptions SET trial_ends_at = now() - interval '1 minute' WHERE business_id = $1`, b.ID()); err != nil {
		t.Fatal(err)
	}
	n, err := subs.ExpireDueTrials(ctx)
	if err != nil || n < 1 {
		t.Fatalf("expire: %d %v", n, err)
	}
	var plan string
	if err := pool.QueryRow(ctx, `SELECT status, coalesce(plan_key, '') FROM subscriptions WHERE business_id = $1`, b.ID()).Scan(&status, &plan); err != nil ||
		status != "ACTIVE" || plan != "gratis" {
		t.Errorf("after the demo: %s %s %v", status, plan, err)
	}
	if entitled, _ := subs.Entitled(ctx, b.ID()); !entitled {
		t.Error("a business on Booka Gratis is entitled")
	}
	if n := count(t, pool, `SELECT count(*) FROM audit_log WHERE business_id = $1 AND action = 'subscription.expired'
		AND actor_user_id IS NULL AND metadata->>'source' = 'job'`, b.ID()); n != 1 {
		t.Errorf("expiry audit entries = %d", n)
	}
	// Deleting a business removes its subscription (CASCADE) — memberships still RESTRICT it.
	if _, err := pool.Exec(ctx, `DELETE FROM businesses WHERE id = $1`, b.ID()); err == nil {
		t.Error("a business with an OWNER must not be deletable")
	}
}

func ptrTo[T any](v T) *T { return &v }
