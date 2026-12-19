//go:build integration

package app

import (
	"context"
	"testing"

	"github.com/google/uuid"

	schedapp "github.com/lhbotero1985/booking-platform-backend/internal/modules/scheduling/application"
)

type recordedDigests []schedapp.StaffDigest

func (r *recordedDigests) SendStaffDigest(_ context.Context, d schedapp.StaffDigest) error {
	*r = append(*r, d)
	return nil
}

// TestStaffDigestOnPostgres (FID-2, P80): at 20:00 in the business's time zone the professional
// gets one notice with the appointments of the day that ended and are still open; the completed
// ones are left out and the notice is recorded once per professional and day.
func TestStaffDigestOnPostgres(t *testing.T) {
	ctx := t.Context()
	w := newBookingWorld(t)
	ana := w.customer(t)
	var ids []uuid.UUID
	for i, h := range []int{9, 10} {
		a, err := w.sched.Book(ctx, ana, w.in(w.at(h, 0), "aviso-ana-000"+string(rune('1'+i))))
		if err != nil {
			t.Fatal(err)
		}
		ids = append(ids, a.ID)
	}
	w.clk.Advance(w.at(11, 0).Sub(w.clk.Now()))
	for _, act := range []schedapp.Action{schedapp.ActionStart, schedapp.ActionComplete} {
		if _, err := w.sched.StaffChange(ctx, w.owner, w.biz, ids[0], act, ""); err != nil {
			t.Fatal(err)
		}
	}

	var got recordedDigests
	w.sched.SetDigestSender(&got)
	w.clk.Advance(w.at(20, 10).Sub(w.clk.Now()))
	n, err := w.sched.SendStaffDigests(ctx)
	if err != nil || n != 1 || len(got) != 1 {
		t.Fatalf("sent %d, %v, %+v", n, err, got)
	}
	d := got[0]
	if d.BusinessID != w.biz || d.ProfessionalID != w.pro || len(d.Appointments) != 1 || d.Appointments[0].ID != ids[1] {
		t.Errorf("digest: %+v", d)
	}
	if a := d.Appointments[0]; a.ServiceName != "Corte" || a.CustomerName == "" || !a.Start.Equal(w.at(10, 0)) {
		t.Errorf("appointment: %+v", a)
	}
	if c := count(t, w.pool, `SELECT count(*) FROM staff_digests WHERE business_id = $1 AND professional_id = $2 AND local_date = '2030-03-05' AND appointments = 1`, w.biz, w.pro); c != 1 {
		t.Errorf("staff_digests rows = %d, want 1", c)
	}
	w.clk.Advance(w.at(20, 40).Sub(w.clk.Now()))
	if n, err := w.sched.SendStaffDigests(ctx); n != 0 || err != nil || len(got) != 1 {
		t.Errorf("second run: %d %v", n, err)
	}
}
