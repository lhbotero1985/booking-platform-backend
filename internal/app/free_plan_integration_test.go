//go:build integration

package app

import (
	"errors"
	"testing"

	bizapp "github.com/lhbotero1985/booking-platform-backend/internal/modules/businesses/application"
	profapp "github.com/lhbotero1985/booking-platform-backend/internal/modules/professionals/application"
	subscontract "github.com/lhbotero1985/booking-platform-backend/internal/modules/subscriptions/contract"
	"github.com/lhbotero1985/booking-platform-backend/internal/platform/pgtest"
)

// TestFreePlanOnPostgres (phase PG, PG-B3): an ended demo goes down to Booka Gratis (ACTIVE,
// plan gratis) with the metrics history row TRIALING→FREE; of its two professionals the owner's
// profile stays and the other one becomes inactive with its appointment kept; the account's
// next business starts on Booka Gratis and, while it is there, a third one is refused; the one-off
// command converts a legacy EXPIRED business.
func TestFreePlanOnPostgres(t *testing.T) {
	ctx := t.Context()
	w := newBookingWorld(t)
	subs := NewSubscriptionsService(w.pool, w.identity)
	LinkPlanLimits(subs, w.profs)

	var ownerEmail string
	if err := w.pool.QueryRow(ctx, `SELECT email FROM users WHERE id = $1`, w.owner.UserID).Scan(&ownerEmail); err != nil {
		t.Fatal(err)
	}
	mine, err := w.profs.Create(ctx, w.owner, w.biz, profapp.CreateInput{Email: ownerEmail, DisplayName: "Dueño"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := w.sched.Book(ctx, w.customer(t), w.in(w.at(9, 0), "antes-de-gratis")); err != nil {
		t.Fatal(err)
	}

	// The demo ends.
	if _, err := w.pool.Exec(ctx, `UPDATE subscriptions SET trial_ends_at = now() - interval '1 hour' WHERE business_id = $1`, w.biz); err != nil {
		t.Fatal(err)
	}
	if n, err := subs.ExpireDueTrials(ctx); n != 1 || err != nil {
		t.Fatalf("expire: %d %v", n, err)
	}
	var status, plan string
	if err := w.pool.QueryRow(ctx, `SELECT status, coalesce(plan_key, '') FROM subscriptions WHERE business_id = $1`, w.biz).Scan(&status, &plan); err != nil {
		t.Fatal(err)
	}
	if status != "ACTIVE" || plan != "gratis" {
		t.Fatalf("after the demo: %s %s", status, plan)
	}
	if ok, err := subs.Entitled(ctx, w.biz); !ok || err != nil {
		t.Errorf("Booka Gratis is visible: %v %v", ok, err)
	}
	if n := count(t, w.pool, `SELECT count(*) FROM subscription_status_changes WHERE business_id = $1 AND from_status = 'TRIALING' AND to_status = 'FREE'`, w.biz); n != 1 {
		t.Errorf("TRIALING→FREE rows = %d", n)
	}
	for id, want := range map[any]string{mine.ID: "ACTIVE", w.pro: "INACTIVE"} {
		var st string
		if err := w.pool.QueryRow(ctx, `SELECT status FROM professionals WHERE id = $1`, id).Scan(&st); err != nil || st != want {
			t.Errorf("professional %v: %s %v, want %s", id, st, err, want)
		}
	}
	if n := count(t, w.pool, `SELECT count(*) FROM audit_log WHERE business_id = $1 AND action = 'professional.deactivated_by_plan'`, w.biz); n != 1 {
		t.Errorf("deactivation audits = %d", n)
	}
	if n := w.activeAppointments(t); n != 1 {
		t.Errorf("the inactive professional keeps its appointment: %d", n)
	}

	// The second business starts on Booka Gratis; the third waits for it to pay.
	in := bizapp.BusinessInput{Types: []string{"barberia"}, Name: "Barbería Dos", ContactPhone: "3001234567", CityID: pgtest.SeedCaliID, AddressLine: "Calle 2"}
	second, err := w.bizSvc.CreateOwnBusiness(ctx, w.owner, in)
	if err != nil {
		t.Fatal(err)
	}
	if err := w.pool.QueryRow(ctx, `SELECT status, coalesce(plan_key, '') FROM subscriptions WHERE business_id = $1`, second.ID()).Scan(&status, &plan); err != nil || status != "ACTIVE" || plan != "gratis" {
		t.Fatalf("second business: %s %s %v", status, plan, err)
	}
	if n := count(t, w.pool, `SELECT count(*) FROM audit_log WHERE business_id = $1 AND action = 'subscription.free_started'`, second.ID()); n != 1 {
		t.Errorf("free_started audits = %d", n)
	}
	in.Name = "Barbería Tres"
	if _, err := w.bizSvc.CreateOwnBusiness(ctx, w.owner, in); !errors.Is(err, subscontract.ErrUnpaidBusinessPending) {
		t.Errorf("third business: %v", err)
	}

	// The one-off command: a legacy EXPIRED business goes down to Booka Gratis (dry run first).
	if _, err := w.pool.Exec(ctx, `UPDATE subscriptions SET status = 'EXPIRED', plan_key = NULL, expired_at = now() WHERE business_id = $1`, second.ID()); err != nil {
		t.Fatal(err)
	}
	if n, err := subs.ConvertLegacyToFree(ctx, false); n != 1 || err != nil {
		t.Fatalf("dry run: %d %v", n, err)
	}
	if n, err := subs.ConvertLegacyToFree(ctx, true); n != 1 || err != nil {
		t.Fatalf("apply: %d %v", n, err)
	}
	if err := w.pool.QueryRow(ctx, `SELECT status, coalesce(plan_key, '') FROM subscriptions WHERE business_id = $1`, second.ID()).Scan(&status, &plan); err != nil || status != "ACTIVE" || plan != "gratis" {
		t.Fatalf("converted: %s %s %v", status, plan, err)
	}
	if n := count(t, w.pool, `SELECT count(*) FROM subscription_status_changes WHERE business_id = $1 AND from_status = 'EXPIRED' AND to_status = 'FREE'`, second.ID()); n != 1 {
		t.Errorf("EXPIRED→FREE rows = %d", n)
	}
	if n, err := subs.ConvertLegacyToFree(ctx, true); n != 0 || err != nil {
		t.Errorf("repeated: %d %v", n, err)
	}
}
