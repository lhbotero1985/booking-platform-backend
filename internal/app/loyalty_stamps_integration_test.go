//go:build integration

package app

import (
	"errors"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgconn"

	loyaltyapp "github.com/lhbotero1985/booking-platform-backend/internal/modules/loyalty/application"
	schedapp "github.com/lhbotero1985/booking-platform-backend/internal/modules/scheduling/application"
)

// TestLoyaltyStampsOnPostgres (FID-2, ADR-0043): completing appointments through scheduling adds
// the stamps in the same transaction; two stamps make a reward and the card starts again; a
// no-show adds nothing; an appointment never stamps twice; lowering the stamps settles the cards.
func TestLoyaltyStampsOnPostgres(t *testing.T) {
	ctx := t.Context()
	w := newBookingWorld(t)
	loyalty := NewLoyaltyService(w.pool, w.identity, w.catalog, w.sched, w.bizSvc)
	LinkLoyalty(w.sched, loyalty)
	in := loyaltyapp.ProgramInput{StampsRequired: ptrTo(2), Active: ptrTo(true), Earn: loyaltyapp.ServiceSet{Set: true}, Reward: loyaltyapp.ServiceSet{Set: true}}
	if _, err := loyalty.PutProgram(ctx, w.owner, w.biz, in); err != nil {
		t.Fatal(err)
	}
	ana := w.customer(t)
	var ids []uuid.UUID
	for i, h := range []int{9, 10, 11} {
		a, err := w.sched.Book(ctx, ana, w.in(w.at(h, 0), "sellos-ana-000"+string(rune('1'+i))))
		if err != nil {
			t.Fatal(err)
		}
		ids = append(ids, a.ID)
	}
	w.clk.Advance(w.at(11, 5).Sub(w.clk.Now()))
	// The first two are completed, the third is a no-show.
	for i, id := range ids {
		acts := []schedapp.Action{schedapp.ActionStart, schedapp.ActionComplete}
		if i == 2 {
			acts = []schedapp.Action{schedapp.ActionNoShow}
		}
		for _, act := range acts {
			if _, err := w.sched.StaffChange(ctx, w.owner, w.biz, id, act, ""); err != nil {
				t.Fatal(err)
			}
		}
	}
	var customer uuid.UUID
	if err := w.pool.QueryRow(ctx, `SELECT customer_id FROM appointments WHERE id = $1`, ids[0]).Scan(&customer); err != nil {
		t.Fatal(err)
	}
	var stamps, total int
	if err := w.pool.QueryRow(ctx, `SELECT stamps, total_stamps FROM loyalty_cards WHERE business_id = $1 AND customer_id = $2`, w.biz, customer).Scan(&stamps, &total); err != nil {
		t.Fatal(err)
	}
	if stamps != 0 || total != 2 {
		t.Errorf("card = %d in progress, %d total; want 0 and 2", stamps, total)
	}
	if n := count(t, w.pool, `SELECT count(*) FROM loyalty_stamps WHERE business_id = $1 AND customer_id = $2`, w.biz, customer); n != 2 {
		t.Errorf("stamps rows = %d, want 2", n)
	}
	if n := count(t, w.pool, `SELECT count(*) FROM loyalty_rewards WHERE business_id = $1 AND customer_id = $2 AND status = 'AVAILABLE'`, w.biz, customer); n != 1 {
		t.Errorf("rewards = %d, want 1", n)
	}

	// The ledger refuses a second stamp for the same appointment.
	_, err := w.pool.Exec(ctx, `INSERT INTO loyalty_stamps (id, business_id, customer_id, appointment_id, delta, created_at) VALUES ($1, $2, $3, $4, 1, now())`,
		uuid.Must(uuid.NewV7()), w.biz, customer, ids[0])
	var pgErr *pgconn.PgError
	if !errors.As(err, &pgErr) || pgErr.ConstraintName != "loyalty_stamps_appointment_unique" {
		t.Errorf("second stamp of an appointment: %v", err)
	}

	// Ana gets one more stamp by hand in the database (a card at 3 with N=5), then N goes to 3.
	if _, err := w.pool.Exec(ctx, `UPDATE loyalty_cards SET stamps = 3, total_stamps = 5 WHERE business_id = $1 AND customer_id = $2`, w.biz, customer); err != nil {
		t.Fatal(err)
	}
	in.StampsRequired = ptrTo(5)
	if _, err := loyalty.PutProgram(ctx, w.owner, w.biz, in); err != nil {
		t.Fatal(err)
	}
	in.StampsRequired = ptrTo(3)
	if _, err := loyalty.PutProgram(ctx, w.owner, w.biz, in); err != nil {
		t.Fatal(err)
	}
	if n := count(t, w.pool, `SELECT count(*) FROM loyalty_rewards WHERE business_id = $1 AND customer_id = $2`, w.biz, customer); n != 2 {
		t.Errorf("rewards after lowering to 3 = %d, want 2", n)
	}
	if n := count(t, w.pool, `SELECT stamps FROM loyalty_cards WHERE business_id = $1 AND customer_id = $2`, w.biz, customer); n != 0 {
		t.Errorf("card after settling = %d, want 0", n)
	}
}
