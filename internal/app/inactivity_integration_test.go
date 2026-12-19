//go:build integration

package app

import (
	"errors"
	"io"
	"log/slog"
	"testing"
	"time"

	"github.com/google/uuid"

	bizapp "github.com/lhbotero1985/booking-platform-backend/internal/modules/businesses/application"
	idapp "github.com/lhbotero1985/booking-platform-backend/internal/modules/identity/application"
	"github.com/lhbotero1985/booking-platform-backend/internal/modules/identity/application/apptest"
	identitycontract "github.com/lhbotero1985/booking-platform-backend/internal/modules/identity/contract"
	idpg "github.com/lhbotero1985/booking-platform-backend/internal/modules/identity/infrastructure/postgres"
	subapp "github.com/lhbotero1985/booking-platform-backend/internal/modules/subscriptions/application"
	"github.com/lhbotero1985/booking-platform-backend/internal/platform/clock"
	"github.com/lhbotero1985/booking-platform-backend/internal/platform/pgtest"
)

// TestInactivityOnPostgres (phase PG, PG-B6): with the real SQL and River, a business on Booka
// Gratis without a member access for 6 months gets one notice job; at 12 months it is archived
// and its page is gone; a paid plan is never touched; a member access brings it back (audited)
// and the next accesses within the hour write nothing.
func TestInactivityOnPostgres(t *testing.T) {
	ctx := t.Context()
	pool := migratedPool(t)
	identity := idapp.NewService(idapp.Deps{
		Store: idpg.NewStore(pool, nil), Hasher: &apptest.Hasher{}, Mailer: &apptest.Mailer{}, Clock: clock.System{},
		Logger: slog.New(slog.NewTextHandler(io.Discard, nil)),
	})
	subs := NewSubscriptionsService(pool, identity)
	biz := NewBusinessesService(pool, identity, NewGeographyService(pool, identity), subs)
	exec := func(sql string, args ...any) {
		t.Helper()
		if _, err := pool.Exec(ctx, sql, args...); err != nil {
			t.Fatal(err)
		}
	}
	create := func(name string) (uuid.UUID, string) {
		t.Helper()
		ownerID, _ := activeUser(t, pool, "ACTIVE")
		b, err := biz.CreateOwnBusiness(ctx, identitycontract.Principal{UserID: ownerID}, bizapp.BusinessInput{
			Types: []string{"barberia"}, Name: name, ContactPhone: "3001234567", CityID: pgtest.SeedCaliID, AddressLine: "Calle 1",
		})
		if err != nil {
			t.Fatal(err)
		}
		return b.ID(), string(b.Slug())
	}
	free, slug := create("Barbería Quieta")
	paid, _ := create("Barbería Paga")
	exec(`UPDATE subscriptions SET status = 'ACTIVE', plan_key = 'gratis', trial_ends_at = NULL,
		last_member_access_at = now() - interval '7 months' WHERE business_id = $1`, free)
	exec(`UPDATE subscriptions SET status = 'ACTIVE', plan_key = 'pro', trial_ends_at = NULL, billing_period = 'MONTHLY',
		period_start = now(), period_end = now() + interval '20 days', period_amount_minor = 5990000, last_member_access_at = now() - interval '3 years' WHERE business_id = $1`, paid)
	notices := func() int {
		return count(t, pool, `SELECT count(*) FROM river_job WHERE kind = 'subscriptions.notice'
			AND args->>'businessId' = $1 AND args->>'notice' = $2`, free.String(), subapp.NoticeInactive)
	}

	for range 2 {
		if err := subs.RunBilling(ctx); err != nil {
			t.Fatal(err)
		}
	}
	if notices() != 1 || count(t, pool, `SELECT count(*) FROM subscriptions WHERE business_id = $1 AND inactivity_notice_at IS NOT NULL AND archived_at IS NULL`, free) != 1 {
		t.Fatalf("inactivity notices = %d", notices())
	}
	if _, err := biz.GetPublic(ctx, slug); err != nil {
		t.Fatalf("a noticed business stays visible: %v", err)
	}

	// 13 months without access, noticed long ago: archived, its page is gone.
	exec(`UPDATE subscriptions SET last_member_access_at = now() - interval '13 months', inactivity_notice_at = now() - interval '6 months'
		WHERE business_id = $1`, free)
	if err := subs.RunBilling(ctx); err != nil {
		t.Fatal(err)
	}
	if count(t, pool, `SELECT count(*) FROM subscriptions WHERE business_id = $1 AND archived_at IS NOT NULL`, free) != 1 {
		t.Fatal("the business must be archived")
	}
	if _, err := biz.GetPublic(ctx, slug); !errors.Is(err, bizapp.ErrNotFound) {
		t.Errorf("archived page: %v", err)
	}
	if count(t, pool, `SELECT count(*) FROM subscriptions WHERE business_id = $1 AND inactivity_notice_at IS NULL AND archived_at IS NULL`, paid) != 1 {
		t.Error("a paid plan is never noticed nor archived")
	}

	// A member enters: back and visible, audited once; within the hour nothing is written.
	at := time.Now()
	if err := subs.MembersAccessed(ctx, []uuid.UUID{free, paid}, at); err != nil {
		t.Fatal(err)
	}
	if _, err := biz.GetPublic(ctx, slug); err != nil {
		t.Errorf("back after the access: %v", err)
	}
	if count(t, pool, `SELECT count(*) FROM subscriptions WHERE business_id = $1 AND archived_at IS NULL AND inactivity_notice_at IS NULL
		AND last_member_access_at > now() - interval '1 minute'`, free) != 1 {
		t.Error("the access must clear the notice and the archive")
	}
	if err := subs.MembersAccessed(ctx, []uuid.UUID{free}, at.Add(10*time.Minute)); err != nil {
		t.Fatal(err)
	}
	var last time.Time
	if err := pool.QueryRow(ctx, `SELECT last_member_access_at FROM subscriptions WHERE business_id = $1`, free).Scan(&last); err != nil || !last.Equal(at.Truncate(time.Microsecond)) {
		t.Errorf("rewritten within the hour: %v %v", last, err)
	}
	for action, want := range map[string]int{subapp.AuditInactivityNotice: 1, subapp.AuditArchived: 1, subapp.AuditUnarchived: 1} {
		if n := count(t, pool, `SELECT count(*) FROM audit_log WHERE business_id = $1 AND action = $2`, free, action); n != want {
			t.Errorf("%s audits = %d, want %d", action, n, want)
		}
	}
}
