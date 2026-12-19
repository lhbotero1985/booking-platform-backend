package application_test

import (
	"context"
	"errors"
	"testing"

	"github.com/google/uuid"

	"github.com/lhbotero1985/booking-platform-backend/internal/modules/loyalty/application"
	scheduling "github.com/lhbotero1985/booking-platform-backend/internal/modules/scheduling/contract"
)

// TestRewardLifecycle (FID-3): a free appointment reserves the oldest reward; completing it
// spends the reward without a stamp; canceling it or a no-show returns it.
func TestRewardLifecycle(t *testing.T) {
	e := newEnv(t)
	ctx := context.Background()
	ana := uuid.Must(uuid.NewV7())
	free := func() uuid.UUID { return uuid.Must(uuid.NewV7()) }

	// Without a program the service is not eligible.
	if err := e.svc.ReserveReward(ctx, e.biz, ana, e.corte, free()); !errors.Is(err, scheduling.ErrLoyaltyServiceNotEligible) {
		t.Fatalf("no program: %v", err)
	}
	if _, err := e.svc.PutProgram(ctx, e.owner, e.biz, application.ProgramInput{StampsRequired: ptr(2), Active: ptr(true), Earn: all(), Reward: only(e.corte)}); err != nil {
		t.Fatal(err)
	}
	if err := e.svc.ReserveReward(ctx, e.biz, ana, e.barba, free()); !errors.Is(err, scheduling.ErrLoyaltyServiceNotEligible) {
		t.Fatalf("barba is not given for free: %v", err)
	}
	if err := e.svc.ReserveReward(ctx, e.biz, ana, e.corte, free()); !errors.Is(err, scheduling.ErrLoyaltyRewardUnavailable) {
		t.Fatalf("no reward yet: %v", err)
	}
	for range 2 {
		if err := e.svc.AppointmentEventRecorded(ctx, e.completed(ana, e.corte)); err != nil {
			t.Fatal(err)
		}
	}
	status := func() string {
		rs := e.store.Rewards(e.biz, ana)
		if len(rs) != 1 {
			t.Fatalf("rewards: %+v", rs)
		}
		return rs[0].Status
	}
	if status() != "AVAILABLE" {
		t.Fatal("want one available reward")
	}

	// Reserved: a second free appointment finds nothing.
	first := free()
	if err := e.svc.ReserveReward(ctx, e.biz, ana, e.corte, first); err != nil || status() != "RESERVED" {
		t.Fatalf("reserve: %v %s", err, status())
	}
	if err := e.svc.ReserveReward(ctx, e.biz, ana, e.corte, free()); !errors.Is(err, scheduling.ErrLoyaltyRewardUnavailable) {
		t.Fatalf("one reward, one appointment: %v", err)
	}

	// Canceled or no-show: returned.
	for _, typ := range []string{scheduling.EventCancelled, scheduling.EventNoShow} {
		ev := e.completed(ana, e.corte)
		ev.Type, ev.AppointmentID = typ, first
		if err := e.svc.AppointmentEventRecorded(ctx, ev); err != nil || status() != "AVAILABLE" {
			t.Fatalf("%s: %v %s", typ, err, status())
		}
		first = free()
		if err := e.svc.ReserveReward(ctx, e.biz, ana, e.corte, first); err != nil {
			t.Fatal(err)
		}
	}

	// Paused program: the reward is still honored; completing spends it and earns no stamp.
	if _, err := e.svc.PutProgram(ctx, e.owner, e.biz, application.ProgramInput{StampsRequired: ptr(2), Active: ptr(false), Earn: all(), Reward: only(e.corte)}); err != nil {
		t.Fatal(err)
	}
	if _, err := e.svc.PutProgram(ctx, e.owner, e.biz, application.ProgramInput{StampsRequired: ptr(2), Active: ptr(true), Earn: all(), Reward: only(e.corte)}); err != nil {
		t.Fatal(err)
	}
	done := e.completed(ana, e.corte)
	done.AppointmentID = first
	if err := e.svc.AppointmentEventRecorded(ctx, done); err != nil || status() != "REDEEMED" {
		t.Fatalf("complete: %v %s", err, status())
	}
	if c := e.store.Card(e.biz, ana); c.Stamps != 0 || c.TotalStamps != 2 {
		t.Errorf("a free appointment earns no stamp: %+v", c)
	}
	if rs := e.store.Rewards(e.biz, ana); rs[0].RedeemedAt == nil {
		t.Error("redeemedAt not set")
	}
}
