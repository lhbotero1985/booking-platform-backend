//go:build integration

package app

import (
	"errors"
	"io"
	"log/slog"
	"testing"
	"time"

	"github.com/google/uuid"

	assistantapp "github.com/lhbotero1985/booking-platform-backend/internal/modules/assistant/application"
	notifdomain "github.com/lhbotero1985/booking-platform-backend/internal/modules/notifications/domain"
	schedapp "github.com/lhbotero1985/booking-platform-backend/internal/modules/scheduling/application"
	waitapp "github.com/lhbotero1985/booking-platform-backend/internal/modules/waitlist/application"
	waitdomain "github.com/lhbotero1985/booking-platform-backend/internal/modules/waitlist/domain"
	waitpg "github.com/lhbotero1985/booking-platform-backend/internal/modules/waitlist/infrastructure/postgres"
	"github.com/lhbotero1985/booking-platform-backend/internal/platform/jobs"
)

type waitWorld struct {
	notifWorld
	wl *waitapp.Service
}

// newWaitWorld: the booking world (Tuesday 5 March 2030, 09:00–12:00, "Corte" 40 min) with the
// waitlist linked to scheduling and to the notifications, on the world's clock.
func newWaitWorld(t *testing.T) waitWorld {
	t.Helper()
	w := waitWorld{notifWorld: newNotifWorld(t)}
	inserter, err := jobs.NewInsertClient(w.pool, slog.New(slog.NewTextHandler(io.Discard, nil)))
	if err != nil {
		t.Fatal(err)
	}
	w.wl = waitapp.NewService(waitapp.Deps{
		Store: waitpg.NewStore(w.pool, inserter), Identity: w.identity, Customers: w.sched,
		Availability: WaitlistAvailability{Businesses: w.bizSvc, Offer: w.catalog, Scheduling: w.sched}, Clock: w.clk,
	})
	LinkWaitlist(w.sched, w.wl)
	LinkWaitlistNotices(w.wl, w.notif)
	return w
}

func (w waitWorld) join(pro uuid.UUID) waitapp.JoinInput {
	return waitapp.JoinInput{BusinessID: w.biz, ServiceID: w.svc, ProfessionalID: pro, Date: "2030-03-05", Window: "MORNING"}
}

// waitlistMessages are the notices of the business's offers, by the customer's entry.
func (w waitWorld) waitlistMessages(t *testing.T, entryID uuid.UUID) []uuid.UUID {
	t.Helper()
	rows, err := w.pool.Query(t.Context(), `SELECT m.id FROM notification_messages m JOIN waitlist_offers o ON o.id = m.waitlist_offer_id
		WHERE o.entry_id = $1 AND m.kind = 'WAITLIST_SLOT_AVAILABLE' AND m.channel = 'WHATSAPP' ORDER BY m.created_at`, entryID)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var out []uuid.UUID
	for rows.Next() {
		var id uuid.UUID
		if err := rows.Scan(&id); err != nil {
			t.Fatal(err)
		}
		out = append(out, id)
	}
	return out
}

// TestWaitlistOnPostgres (LE-1..LE-3, ADR-0044): a customer joins only a full day; a
// cancellation queues the matching run, which offers the freed time to the waiting customers in
// one wave and queues their notices; booking it closes the entry as BOOKED and the other notice is
// no longer sent; the entries expire at the end of their window and are deleted after 30 days.
func TestWaitlistOnPostgres(t *testing.T) {
	ctx := t.Context()
	w := newWaitWorld(t)
	ana, beto, carla := w.customer(t), w.customer(t), w.customer(t)

	var slots *waitapp.SlotsAvailableError
	if _, err := w.wl.Join(ctx, beto, w.join(w.pro)); !errors.As(err, &slots) || len(slots.Slots) == 0 {
		t.Fatalf("free day: %v", err)
	}
	var appts []uuid.UUID
	for i, h := range [][2]int{{9, 0}, {9, 40}, {10, 20}, {11, 0}} {
		a, err := w.sched.Book(ctx, ana, w.in(w.at(h[0], h[1]), "lista-ana-000"+string(rune('1'+i))))
		if err != nil {
			t.Fatal(err)
		}
		appts = append(appts, a.ID)
	}
	b, err := w.wl.Join(ctx, beto, w.join(w.pro))
	if err != nil {
		t.Fatal(err)
	}
	if b.Status != waitdomain.StatusActive || b.Window != waitdomain.WindowMorning || b.ServiceName != "Corte" || b.ProfessionalName != "Juan" ||
		!b.From.Equal(w.at(0, 0)) || !b.To.Equal(w.at(12, 0)) {
		t.Errorf("entry %+v", b)
	}
	if _, err := w.wl.Join(ctx, beto, w.join(w.pro)); !errors.Is(err, waitapp.ErrDuplicate) {
		t.Errorf("duplicate: %v", err)
	}
	c, err := w.wl.Join(ctx, carla, w.join(uuid.Nil)) // any professional
	if err != nil {
		t.Fatal(err)
	}
	day, err := w.wl.DayList(ctx, w.owner, w.biz, "2030-03-05")
	if err != nil || len(day) != 2 || day[0].CustomerPhone != "+573001234567" {
		t.Errorf("day list %+v %v", day, err)
	}
	if _, err := w.wl.DayList(ctx, beto, w.biz, "2030-03-05"); err == nil {
		t.Error("a customer read the staff list")
	}

	// The cancellation frees 09:40: the run is queued in its transaction.
	if _, err := w.sched.StaffChange(ctx, w.owner, w.biz, appts[1], schedapp.ActionCancel, "Imprevisto"); err != nil {
		t.Fatal(err)
	}
	if n := count(t, w.pool, `SELECT count(*) FROM river_job WHERE kind = 'waitlist.match' AND args->>'business_id' = $1`, w.biz.String()); n != 1 {
		t.Errorf("match jobs %d", n)
	}
	offered, err := w.wl.Match(ctx, w.biz)
	if err != nil || offered != 2 {
		t.Fatalf("wave: %d %v", offered, err)
	}
	if n := count(t, w.pool, `SELECT count(*) FROM waitlist_offers WHERE business_id = $1 AND start_at = $2`, w.biz, w.at(9, 40)); n != 2 {
		t.Errorf("offers %d", n)
	}
	if n := count(t, w.pool, `SELECT count(*) FROM notification_messages WHERE business_id = $1 AND waitlist_offer_id IS NOT NULL`, w.biz); n != 4 {
		t.Errorf("notices %d", n)
	}
	// Both got the offer in one wave (at most 3): nobody is left waiting, so no later wave.
	if n := count(t, w.pool, `SELECT count(*) FROM river_job WHERE kind = 'waitlist.match' AND (args->>'rerun')::boolean`); n != 0 {
		t.Errorf("rerun jobs %d", n)
	}
	if again, err := w.wl.Match(ctx, w.biz); err != nil || again != 0 {
		t.Errorf("second run offered %d %v", again, err)
	}

	// Beto's notice goes while the time is free.
	bm := w.waitlistMessages(t, b.ID)
	if len(bm) != 1 {
		t.Fatalf("Beto's notices %d", len(bm))
	}
	if err := w.notif.Send(ctx, bm[0], false); err != nil {
		t.Fatal(err)
	}
	sent := w.sender.Delivered()
	if len(sent) == 0 {
		t.Fatal("nothing sent")
	}
	last := sent[len(sent)-1]
	if last.Kind != notifdomain.KindWaitlistSlot || last.Content.BusinessSlug != w.slug || last.Content.ServiceID != w.svc ||
		last.Content.ProfessionalID != w.pro || !last.Content.Start.Equal(w.at(9, 40)) || last.Content.ServiceName != "Corte" {
		t.Errorf("notice %+v", last)
	}

	// Beto books it: his entry is BOOKED; Carla's notice is no longer sent.
	booked, err := w.sched.Book(ctx, beto, w.in(w.at(9, 40), "lista-beto-0001"))
	if err != nil {
		t.Fatal(err)
	}
	var status string
	var apptID *uuid.UUID
	if err := w.pool.QueryRow(ctx, `SELECT status, appointment_id FROM waitlist_entries WHERE id = $1`, b.ID).Scan(&status, &apptID); err != nil {
		t.Fatal(err)
	}
	if status != "BOOKED" || apptID == nil || *apptID != booked.ID {
		t.Errorf("Beto's entry %s %v", status, apptID)
	}
	cm := w.waitlistMessages(t, c.ID)
	if len(cm) != 1 {
		t.Fatalf("Carla's notices %d", len(cm))
	}
	if err := w.notif.Send(ctx, cm[0], false); err != nil {
		t.Fatal(err)
	}
	var skip string
	if err := w.pool.QueryRow(ctx, `SELECT coalesce(skip_reason, status) FROM notification_messages WHERE id = $1`, cm[0]).Scan(&skip); err != nil {
		t.Fatal(err)
	}
	if skip != string(notifdomain.SkipOfferGone) {
		t.Errorf("Carla's notice: %s", skip)
	}
	m, err := w.wl.Metrics(ctx, w.owner, w.biz)
	if err != nil || m.Entries != 2 || m.Active != 1 || m.Notified != 2 || m.Booked != 1 || m.BookedAfterNotice != 1 {
		t.Errorf("metrics %+v %v", m, err)
	}

	// The end of the window expires Carla's entry; 30 days later both go with their offers and notices.
	w.clk.Advance(w.at(12, 0).Sub(w.clk.Now()))
	if expired, purged, err := w.wl.Expire(ctx); err != nil || expired != 1 || purged != 0 {
		t.Errorf("expire: %d %d %v", expired, purged, err)
	}
	w.clk.Advance(waitdomain.Retention + time.Hour)
	if expired, purged, err := w.wl.Expire(ctx); err != nil || expired != 0 || purged != 2 {
		t.Errorf("purge: %d %d %v", expired, purged, err)
	}
	if n := count(t, w.pool, `SELECT count(*) FROM notification_messages WHERE business_id = $1 AND waitlist_offer_id IS NOT NULL`, w.biz); n != 0 {
		t.Errorf("notices left %d", n)
	}
}

// TestWaitlistLimitsOnPostgres (D2): three active entries per customer and business; leaving the
// list frees one; a customer cannot leave another's entry.
func TestWaitlistLimitsOnPostgres(t *testing.T) {
	ctx := t.Context()
	w := newWaitWorld(t)
	ana, beto := w.customer(t), w.customer(t)
	for i, h := range [][2]int{{9, 0}, {9, 40}, {10, 20}, {11, 0}} {
		if _, err := w.sched.Book(ctx, ana, w.in(w.at(h[0], h[1]), "limite-ana-000"+string(rune('1'+i)))); err != nil {
			t.Fatal(err)
		}
	}
	var ids []uuid.UUID
	for _, win := range []string{"MORNING", "AFTERNOON", "EVENING"} {
		in := w.join(w.pro)
		in.Window = win
		v, err := w.wl.Join(ctx, beto, in)
		if err != nil {
			t.Fatalf("%s: %v", win, err)
		}
		ids = append(ids, v.ID)
	}
	in := w.join(uuid.Nil)
	in.Window = "ALL_DAY"
	if _, err := w.wl.Join(ctx, beto, in); !errors.Is(err, waitapp.ErrLimit) {
		t.Fatalf("fourth: %v", err)
	}
	if err := w.wl.CancelMine(ctx, ana, ids[0]); !errors.Is(err, waitapp.ErrNotFound) {
		t.Errorf("another's entry: %v", err)
	}
	if err := w.wl.CancelMine(ctx, beto, ids[0]); err != nil {
		t.Fatal(err)
	}
	if err := w.wl.CancelMine(ctx, beto, ids[0]); !errors.Is(err, waitapp.ErrNotActive) {
		t.Errorf("twice: %v", err)
	}
	if _, err := w.wl.Join(ctx, beto, in); err != nil {
		t.Errorf("after leaving: %v", err)
	}
	mine, err := w.wl.MyEntries(ctx, beto)
	if err != nil || len(mine) != 3 {
		t.Errorf("mine %d %v", len(mine), err)
	}
	over := waitapp.JoinInput{BusinessID: w.biz, ServiceID: w.svc, Date: "2030-03-01", Window: "MORNING"}
	var verr *waitapp.ValidationError
	if _, err := w.wl.Join(ctx, beto, over); !errors.As(err, &verr) {
		t.Errorf("window already over: %v", err)
	}

	// A deleted account (ADR-0029): its own entries go (Beto has no record in the business).
	if err := waitpg.NewStore(w.pool, nil).AnonymizeAccount(ctx, beto.UserID); err != nil {
		t.Fatal(err)
	}
	if n := count(t, w.pool, `SELECT count(*) FROM waitlist_entries WHERE business_id = $1`, w.biz); n != 0 {
		t.Errorf("entries left %d", n)
	}
}

// TestWaitlistWavesOnPostgres (D1): a freed time is offered to three waiting customers at most;
// the fourth waits for the next wave, queued 30 minutes later.
func TestWaitlistWavesOnPostgres(t *testing.T) {
	ctx := t.Context()
	w := newWaitWorld(t)
	ana := w.customer(t)
	var appts []uuid.UUID
	for i, h := range [][2]int{{9, 0}, {9, 40}, {10, 20}, {11, 0}} {
		a, err := w.sched.Book(ctx, ana, w.in(w.at(h[0], h[1]), "olas-ana-000"+string(rune('1'+i))))
		if err != nil {
			t.Fatal(err)
		}
		appts = append(appts, a.ID)
	}
	for range 4 {
		if _, err := w.wl.Join(ctx, w.customer(t), w.join(w.pro)); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := w.sched.StaffChange(ctx, w.owner, w.biz, appts[2], schedapp.ActionCancel, "Imprevisto"); err != nil {
		t.Fatal(err)
	}
	if offered, err := w.wl.Match(ctx, w.biz); err != nil || offered != waitdomain.WaveSize {
		t.Fatalf("first wave: %d %v", offered, err)
	}
	var at time.Time
	if err := w.pool.QueryRow(ctx, `SELECT scheduled_at FROM river_job WHERE kind = 'waitlist.match' AND (args->>'rerun')::boolean`).Scan(&at); err != nil {
		t.Fatalf("next wave not queued: %v", err)
	}
	if want := w.clk.Now().Add(waitdomain.WaveWait); at.Sub(want).Abs() > time.Minute {
		t.Errorf("next wave at %s, want %s", at, want)
	}
	if offered, err := w.wl.Match(ctx, w.biz); err != nil || offered != 0 {
		t.Errorf("while the wave is open: %d %v", offered, err)
	}
	w.clk.Advance(waitdomain.WaveWait)
	if offered, err := w.wl.Match(ctx, w.biz); err != nil || offered != 1 {
		t.Errorf("second wave: %d %v", offered, err)
	}
}

// TestAssistantWaitlistOnPostgres (LE-5): the WhatsApp assistant's accepted proposal finds or
// creates the number's customer and joins with source ASSISTANT; the waitlist's refusals become
// the assistant's.
func TestAssistantWaitlistOnPostgres(t *testing.T) {
	ctx := t.Context()
	w := newWaitWorld(t)
	aw := AssistantWaitlist{Scheduling: w.sched, Waitlist: w.wl}
	req := assistantapp.WaitlistRequest{BusinessID: w.biz, ServiceID: w.svc, Phone: "+573005550101", Name: "Laura Gómez",
		Date: "2030-03-05", Window: "MORNING"}
	if err := aw.Join(ctx, req); !errors.Is(err, assistantapp.ErrWaitlistSlotsAvailable) {
		t.Fatalf("free day: %v", err)
	}
	ana := w.customer(t)
	for i, h := range [][2]int{{9, 0}, {9, 40}, {10, 20}, {11, 0}} {
		if _, err := w.sched.Book(ctx, ana, w.in(w.at(h[0], h[1]), "asis-ana-000"+string(rune('1'+i)))); err != nil {
			t.Fatal(err)
		}
	}
	noName := req
	noName.Phone, noName.Name = "+573005550102", ""
	if err := aw.Join(ctx, noName); !errors.Is(err, assistantapp.ErrInvalidName) {
		t.Errorf("new number without a name: %v", err)
	}
	if err := aw.Join(ctx, req); err != nil {
		t.Fatal(err)
	}
	if n := count(t, w.pool, `SELECT count(*) FROM waitlist_entries e JOIN customers c ON c.business_id = e.business_id AND c.id = e.customer_id
		WHERE e.business_id = $1 AND e.source = 'ASSISTANT' AND e.user_id IS NULL AND c.full_name = 'Laura Gómez'`, w.biz); n != 1 {
		t.Errorf("assistant entries %d", n)
	}
	if err := aw.Join(ctx, req); !errors.Is(err, assistantapp.ErrWaitlistDuplicate) {
		t.Errorf("duplicate: %v", err)
	}
	gone := req
	gone.ServiceID = uuid.Must(uuid.NewV7())
	if err := aw.Join(ctx, gone); !errors.Is(err, assistantapp.ErrNotBookable) {
		t.Errorf("unknown service: %v", err)
	}
}
