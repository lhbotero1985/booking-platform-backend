//go:build integration

package app

import (
	"testing"
	"time"

	"github.com/google/uuid"

	loyaltyapp "github.com/lhbotero1985/booking-platform-backend/internal/modules/loyalty/application"
	schedapp "github.com/lhbotero1985/booking-platform-backend/internal/modules/scheduling/application"
)

// TestLoyaltyMetricsOnPostgres (FID-7, ADR-0043): the owner's figures after real stamps, a reward
// used for a free appointment and a customer who came once.
func TestLoyaltyMetricsOnPostgres(t *testing.T) {
	ctx := t.Context()
	w := newBookingWorld(t)
	loyalty := NewLoyaltyService(w.pool, w.identity, w.catalog, w.sched, w.bizSvc)
	LinkLoyalty(w.sched, loyalty)
	if m, err := loyalty.Metrics(ctx, w.owner, w.biz); err != nil || m != (loyaltyapp.Metrics{}) {
		t.Fatalf("no program: %+v %v", m, err)
	}
	if _, err := loyalty.Metrics(ctx, w.barber, w.biz); err == nil {
		t.Fatal("a professional reads the owner's figures")
	}
	in := loyaltyapp.ProgramInput{StampsRequired: ptrTo(2), Active: ptrTo(true), Earn: loyaltyapp.ServiceSet{Set: true}, Reward: loyaltyapp.ServiceSet{Set: true}}
	if _, err := loyalty.PutProgram(ctx, w.owner, w.biz, in); err != nil {
		t.Fatal(err)
	}
	ana, bruno := w.customer(t), w.customer(t)
	if _, err := w.identity.SetPhone(ctx, bruno, "300 765 4321"); err != nil { // customer(t) gives every one the same mobile
		t.Fatal(err)
	}
	complete := func(ids ...uuid.UUID) {
		t.Helper()
		for _, id := range ids {
			for _, act := range []schedapp.Action{schedapp.ActionStart, schedapp.ActionComplete} {
				if _, err := w.sched.StaffChange(ctx, w.owner, w.biz, id, act, ""); err != nil {
					t.Fatal(err)
				}
			}
		}
	}
	var ids []uuid.UUID
	for i, h := range []int{9, 10, 11} {
		p := ana
		if h == 11 {
			p = bruno
		}
		a, err := w.sched.Book(ctx, p, w.in(w.at(h, 0), "cifras-premio-"+string(rune('1'+i))))
		if err != nil {
			t.Fatal(err)
		}
		ids = append(ids, a.ID)
	}
	w.clk.Advance(w.at(12, 5).Sub(w.clk.Now()))
	complete(ids...)

	// Ana uses her reward the next Tuesday.
	next := time.Date(2030, 3, 12, 9, 0, 0, 0, w.bogota)
	in2 := w.in(next, "cifras-premio-gratis")
	in2.UseLoyaltyReward = true
	free, err := w.sched.Book(ctx, ana, in2)
	if err != nil {
		t.Fatal(err)
	}
	m, err := loyalty.Metrics(ctx, w.owner, w.biz)
	if err != nil {
		t.Fatal(err)
	}
	want := loyaltyapp.Metrics{RewardsEarned: 1, RewardsReserved: 1, AppointmentStamps: 3, CustomersWithStamps: 2, ReturningCustomers: 1}
	if m != want {
		t.Errorf("reserved: %+v, want %+v", m, want)
	}
	w.clk.Advance(next.Add(45 * time.Minute).Sub(w.clk.Now()))
	complete(free.ID)
	m, _ = loyalty.Metrics(ctx, w.owner, w.biz)
	want = loyaltyapp.Metrics{RewardsEarned: 1, RewardsRedeemed: 1, AppointmentStamps: 3, CustomersWithStamps: 2, ReturningCustomers: 1}
	if m != want {
		t.Errorf("redeemed: %+v, want %+v", m, want)
	}
}
