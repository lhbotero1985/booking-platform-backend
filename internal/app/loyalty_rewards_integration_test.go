//go:build integration

package app

import (
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"

	loyaltyapp "github.com/lhbotero1985/booking-platform-backend/internal/modules/loyalty/application"
	schedapp "github.com/lhbotero1985/booking-platform-backend/internal/modules/scheduling/application"
)

// TestLoyaltyRewardsOnPostgres (FID-3, ADR-0043): a reward books one free appointment, also when
// the customer and the staff ask for it at the same time; canceling returns it; completing the
// free appointment spends it and earns no stamp.
func TestLoyaltyRewardsOnPostgres(t *testing.T) {
	ctx := t.Context()
	w := newBookingWorld(t)
	loyalty := NewLoyaltyService(w.pool, w.identity, w.catalog, w.sched, w.bizSvc)
	LinkLoyalty(w.sched, loyalty)
	in := loyaltyapp.ProgramInput{StampsRequired: ptrTo(2), Active: ptrTo(true), Earn: loyaltyapp.ServiceSet{Set: true}, Reward: loyaltyapp.ServiceSet{Set: true}}
	if _, err := loyalty.PutProgram(ctx, w.owner, w.biz, in); err != nil {
		t.Fatal(err)
	}
	ana := w.customer(t)
	var paid []uuid.UUID
	for i, h := range []int{9, 10} {
		a, err := w.sched.Book(ctx, ana, w.in(w.at(h, 0), "premio-paga-000"+string(rune('1'+i))))
		if err != nil {
			t.Fatal(err)
		}
		paid = append(paid, a.ID)
	}
	w.clk.Advance(w.at(11, 5).Sub(w.clk.Now()))
	for _, id := range paid {
		for _, act := range []schedapp.Action{schedapp.ActionStart, schedapp.ActionComplete} {
			if _, err := w.sched.StaffChange(ctx, w.owner, w.biz, id, act, ""); err != nil {
				t.Fatal(err)
			}
		}
	}
	var customer uuid.UUID
	if err := w.pool.QueryRow(ctx, `SELECT customer_id FROM appointments WHERE id = $1`, paid[0]).Scan(&customer); err != nil {
		t.Fatal(err)
	}
	rewards := func(status string) int {
		return count(t, w.pool, `SELECT count(*) FROM loyalty_rewards WHERE business_id = $1 AND customer_id = $2 AND status = $3`, w.biz, customer, status)
	}
	if rewards("AVAILABLE") != 1 {
		t.Fatalf("want one reward after two stamps")
	}

	// The customer (app) and the staff (agenda) use the one reward at the same time: one wins.
	next := func(h int) time.Time { return time.Date(2030, 3, 12, h, 0, 0, 0, w.bogota) }
	var (
		wg   sync.WaitGroup
		errs [2]error
		ids  [2]uuid.UUID
	)
	wg.Add(2)
	go func() {
		defer wg.Done()
		b := w.in(next(9), "premio-app-0001")
		b.UseLoyaltyReward = true
		a, err := w.sched.Book(ctx, ana, b)
		ids[0], errs[0] = a.ID, err
	}()
	go func() {
		defer wg.Done()
		a, err := w.sched.BookManual(ctx, w.owner, w.biz, schedapp.ManualInput{
			ProfessionalID: w.pro, ServiceID: w.svc, CustomerID: customer, Start: next(10), Confirmed: true,
			IdempotencyKey: "premio-agenda-0001", UseLoyaltyReward: true,
		})
		ids[1], errs[1] = a.ID, err
	}()
	wg.Wait()
	won := -1
	for i, err := range errs {
		switch {
		case err == nil:
			won = i
		case !errors.Is(err, schedapp.ErrLoyaltyRewardUnavailable):
			t.Fatalf("booking %d: %v", i, err)
		}
	}
	if won < 0 || (errs[0] == nil && errs[1] == nil) {
		t.Fatalf("exactly one free booking must win: %v", errs)
	}
	free := ids[won] //nolint:gosec // won is 0 or 1 (checked above)
	if rewards("RESERVED") != 1 || rewards("AVAILABLE") != 0 {
		t.Fatal("the reward must be reserved once")
	}
	if n := count(t, w.pool, `SELECT count(*) FROM appointments WHERE business_id = $1 AND customer_id = $2 AND start_at >= $3`, w.biz, customer, next(0)); n != 1 {
		t.Errorf("free appointments = %d, want 1 (the loser rolled back)", n)
	}
	var price, list int64
	var flag bool
	if err := w.pool.QueryRow(ctx, `SELECT price_minor, list_price_minor, loyalty_reward FROM appointments WHERE id = $1`, free).Scan(&price, &list, &flag); err != nil {
		t.Fatal(err)
	}
	var servicePrice int64
	if err := w.pool.QueryRow(ctx, `SELECT price_minor FROM services WHERE id = $1`, w.svc).Scan(&servicePrice); err != nil {
		t.Fatal(err)
	}
	if !flag || price != 0 || list != servicePrice {
		t.Errorf("free appointment: price %d list %d flag %v (service %d)", price, list, flag, servicePrice)
	}

	// Canceled: the reward is back; booked again and completed: spent, no stamp.
	if _, err := w.sched.StaffChange(ctx, w.owner, w.biz, free, schedapp.ActionCancel, "El cliente pidió otro día"); err != nil {
		t.Fatal(err)
	}
	if rewards("AVAILABLE") != 1 {
		t.Fatal("canceling must return the reward")
	}
	again, err := w.sched.BookManual(ctx, w.owner, w.biz, schedapp.ManualInput{
		ProfessionalID: w.pro, ServiceID: w.svc, CustomerID: customer, Start: next(11), Confirmed: true,
		IdempotencyKey: "premio-agenda-0002", UseLoyaltyReward: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	w.clk.Advance(next(11).Add(45 * time.Minute).Sub(w.clk.Now()))
	for _, act := range []schedapp.Action{schedapp.ActionStart, schedapp.ActionComplete} {
		if _, err := w.sched.StaffChange(ctx, w.owner, w.biz, again.ID, act, ""); err != nil {
			t.Fatal(err)
		}
	}
	if rewards("REDEEMED") != 1 || rewards("AVAILABLE")+rewards("RESERVED") != 0 {
		t.Error("completing must spend the reward")
	}
	var stamps, total int
	if err := w.pool.QueryRow(ctx, `SELECT stamps, total_stamps FROM loyalty_cards WHERE business_id = $1 AND customer_id = $2`, w.biz, customer).Scan(&stamps, &total); err != nil {
		t.Fatal(err)
	}
	if stamps != 0 || total != 2 {
		t.Errorf("card = %d/%d; a free appointment earns no stamp", stamps, total)
	}
	// Nothing left: the next free booking is refused.
	_, err = w.sched.BookManual(ctx, w.owner, w.biz, schedapp.ManualInput{
		ProfessionalID: w.pro, ServiceID: w.svc, CustomerID: customer, Start: time.Date(2030, 3, 19, 9, 0, 0, 0, w.bogota), Confirmed: true,
		IdempotencyKey: "premio-agenda-0003", UseLoyaltyReward: true,
	})
	if !errors.Is(err, schedapp.ErrLoyaltyRewardUnavailable) {
		t.Errorf("no reward left: %v", err)
	}
}
