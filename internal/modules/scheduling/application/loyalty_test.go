package application_test

import (
	"context"
	"errors"
	"testing"

	"github.com/google/uuid"

	"github.com/lhbotero1985/booking-platform-backend/internal/modules/scheduling/application"
)

type fakeRewards struct {
	err      error
	reserved []uuid.UUID // appointments
}

func (f *fakeRewards) ReserveReward(_ context.Context, _, customerID, _, appointmentID uuid.UUID) error {
	if f.err != nil {
		return f.err
	}
	if customerID == uuid.Nil {
		return errors.New("no customer")
	}
	f.reserved = append(f.reserved, appointmentID)
	return nil
}

func TestBookWithLoyaltyReward(t *testing.T) {
	ctx := context.Background()
	e := newBookingEnv(t)
	e.cat.percent = 20
	in := e.in(e.day(9, 0), "premio-ana-0001")
	in.UseLoyaltyReward = true

	// Not linked to the loyalty module: no reward to use.
	if _, err := e.svc.Book(ctx, e.ana, in); !errors.Is(err, application.ErrLoyaltyRewardUnavailable) {
		t.Fatalf("not linked: %v", err)
	}
	rewards := &fakeRewards{err: application.ErrLoyaltyServiceNotEligible}
	e.svc.SetLoyaltyRewards(rewards)
	in.IdempotencyKey = "premio-ana-0002"
	if _, err := e.svc.Book(ctx, e.ana, in); !errors.Is(err, application.ErrLoyaltyServiceNotEligible) {
		t.Fatalf("not eligible: %v", err)
	}
	if len(e.store.Appointments) != 0 {
		t.Fatalf("a refused reward rolls the booking back: %d", len(e.store.Appointments))
	}

	rewards.err = nil
	in.IdempotencyKey = "premio-ana-0003"
	a, err := e.svc.Book(ctx, e.ana, in)
	if err != nil {
		t.Fatal(err)
	}
	if !a.Service.LoyaltyReward || a.Service.PriceMinor != 0 || a.Service.ListPrice() != 2_500_000 || a.Service.DiscountPercent != 0 {
		t.Errorf("free appointment: %+v", a.Service)
	}
	if len(rewards.reserved) != 1 || rewards.reserved[0] != a.ID {
		t.Errorf("reserved: %v", rewards.reserved)
	}
	// The same key without the reward is another booking.
	in.UseLoyaltyReward = false
	if _, err := e.svc.Book(ctx, e.ana, in); !errors.Is(err, application.ErrIdempotencyKeyReused) {
		t.Errorf("key reused: %v", err)
	}

	// A paid booking does not touch the rewards.
	paid, err := e.svc.Book(ctx, e.ana, e.in(e.day(10, 0), "pagada-ana-0001"))
	if err != nil || paid.Service.LoyaltyReward || paid.Service.PriceMinor != 2_000_000 || len(rewards.reserved) != 1 {
		t.Errorf("paid: %+v %v", paid.Service, err)
	}
}
