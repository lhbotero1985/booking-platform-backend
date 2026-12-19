//go:build integration

package app

import (
	"errors"
	"fmt"
	"sync"
	"testing"
	"time"

	identitycontract "github.com/lhbotero1985/booking-platform-backend/internal/modules/identity/contract"
	schedapp "github.com/lhbotero1985/booking-platform-backend/internal/modules/scheduling/application"
)

// TestPlanAppointmentLimitUnderConcurrency (phase PG, PG-B2): a business on Booka Gratis (its
// cap lowered to 3 here) gets 20 bookings of different slots at the same moment: exactly 3 go
// through, the rest are ErrPlanAppointmentLimit, and the staff can still book.
func TestPlanAppointmentLimitUnderConcurrency(t *testing.T) {
	ctx := t.Context()
	w := newBookingWorld(t)
	exec := func(sql string, args ...any) {
		t.Helper()
		if _, err := w.pool.Exec(ctx, sql, args...); err != nil {
			t.Fatal(err)
		}
	}
	exec(`UPDATE plans SET monthly_appointments = 3 WHERE key = 'gratis'`)
	exec(`UPDATE subscriptions SET status = 'ACTIVE', plan_key = 'gratis', trial_ends_at = NULL WHERE business_id = $1`, w.biz)
	w.sched.SetPlanFeatures(NewSubscriptionsService(w.pool, w.identity))

	var (
		mu         sync.Mutex
		wg         sync.WaitGroup
		ok, capped int
		others     []error
	)
	customers := make([]identitycontract.Principal, 20)
	for i := range customers {
		customers[i] = w.customer(t)
	}
	start := make(chan struct{})
	for i := range 20 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			<-start
			// 09:00, 09:40, 10:20… and the next Tuesdays: no two in the same slot.
			at := w.at(9, 0).AddDate(0, 0, 7*(i/4)).Add(40 * time.Minute * time.Duration(i%4))
			_, err := w.sched.Book(ctx, customers[i], w.in(at, fmt.Sprintf("cupo-gratis-%02d", i)))
			mu.Lock()
			defer mu.Unlock()
			switch {
			case err == nil:
				ok++
			case errors.Is(err, schedapp.ErrPlanAppointmentLimit):
				capped++
			default:
				others = append(others, err)
			}
		}()
	}
	close(start)
	wg.Wait()
	if ok != 3 || capped != 17 || len(others) > 0 {
		t.Fatalf("%d ok, %d capped, others %v", ok, capped, others)
	}
	if used, limit, err := w.sched.OnlineAppointmentsThisMonth(ctx, w.biz); err != nil || used != 3 || limit == nil || *limit != 3 {
		t.Fatalf("usage: %d %v %v", used, limit, err)
	}
	// The staff's bookings are not capped nor counted.
	w.walkIn(t, w.pro, w.at(9, 0).AddDate(0, 0, 35), "mostrador-gratis") // a Tuesday no online booking used
	if used, _, err := w.sched.OnlineAppointmentsThisMonth(ctx, w.biz); err != nil || used != 3 {
		t.Fatalf("usage after a walk-in: %d %v", used, err)
	}
}
