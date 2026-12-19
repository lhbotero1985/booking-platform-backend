//go:build integration

package app

import (
	"errors"
	"testing"

	"github.com/google/uuid"

	loyaltyapp "github.com/lhbotero1985/booking-platform-backend/internal/modules/loyalty/application"
	schedapp "github.com/lhbotero1985/booking-platform-backend/internal/modules/scheduling/application"
)

// TestLoyaltyCardsOnPostgres (FID-4, ADR-0043): the customer sees its card, the staff the card in
// the customer's file with its history, the OWNER adjusts it, and the public page shows the
// program.
func TestLoyaltyCardsOnPostgres(t *testing.T) {
	ctx := t.Context()
	w := newBookingWorld(t)
	loyalty := NewLoyaltyService(w.pool, w.identity, w.catalog, w.sched, w.bizSvc)
	LinkLoyalty(w.sched, loyalty)
	ana := w.customer(t)
	if cards, err := loyalty.MyCards(ctx, ana); err != nil || len(cards) != 0 {
		t.Fatalf("before: %+v %v", cards, err)
	}
	in := loyaltyapp.ProgramInput{StampsRequired: ptrTo(3), Active: ptrTo(true), Earn: loyaltyapp.ServiceSet{Set: true}, Reward: loyaltyapp.ServiceSet{Set: true}}
	if _, err := loyalty.PutProgram(ctx, w.owner, w.biz, in); err != nil {
		t.Fatal(err)
	}
	var ids []uuid.UUID
	for i, h := range []int{9, 10} {
		a, err := w.sched.Book(ctx, ana, w.in(w.at(h, 0), "tarjeta-ana-000"+string(rune('1'+i))))
		if err != nil {
			t.Fatal(err)
		}
		ids = append(ids, a.ID)
	}
	w.clk.Advance(w.at(11, 5).Sub(w.clk.Now()))
	for _, id := range ids {
		for _, act := range []schedapp.Action{schedapp.ActionStart, schedapp.ActionComplete} {
			if _, err := w.sched.StaffChange(ctx, w.owner, w.biz, id, act, ""); err != nil {
				t.Fatal(err)
			}
		}
	}
	cards, err := loyalty.MyCards(ctx, ana)
	if err != nil || len(cards) != 1 {
		t.Fatalf("my cards: %+v %v", cards, err)
	}
	c := cards[0]
	if c.Business.ID != w.biz || c.Business.Slug != w.slug || c.Card.Stamps != 2 || c.Card.TotalStamps != 2 || c.Card.Available != 0 {
		t.Errorf("card: %+v", c)
	}
	if len(c.RewardServices) != 1 || c.RewardServices[0].ID != w.svc || c.RewardServices[0].Name != "Corte" {
		t.Errorf("reward services: %+v", c.RewardServices)
	}

	// The staff: the card with its history; the OWNER adds the third stamp by hand.
	customer := c.Card.CustomerID
	card, err := loyalty.CustomerCard(ctx, w.barber, w.biz, customer)
	if err != nil || card.Program == nil || card.Card.Stamps != 2 || len(card.History) != 2 || card.History[0].AppointmentID != ids[1] {
		t.Fatalf("customer card: %+v %v", card, err)
	}
	if _, err := loyalty.CustomerCard(ctx, w.barber, w.biz, uuid.Must(uuid.NewV7())); !errors.Is(err, loyaltyapp.ErrCustomerNotFound) {
		t.Errorf("unknown customer: %v", err)
	}
	card, err = loyalty.AdjustStamps(ctx, w.owner, w.biz, customer, loyaltyapp.Adjustment{Delta: ptrTo(1), Reason: "Cita del lunes sin cerrar"})
	if err != nil || card.Card.Stamps != 0 || card.Card.TotalStamps != 3 || card.Card.Available != 1 {
		t.Fatalf("adjust: %+v %v", card, err)
	}
	if h := card.History[0]; h.Delta != 1 || h.Reason != "Cita del lunes sin cerrar" || h.By != w.owner.UserID {
		t.Errorf("manual movement: %+v", h)
	}
	if n := count(t, w.pool, `SELECT count(*) FROM audit_log WHERE action = 'loyalty.stamps_adjusted' AND business_id = $1`, w.biz); n != 1 {
		t.Errorf("audit rows = %d", n)
	}
	if _, err := loyalty.AdjustStamps(ctx, w.owner, w.biz, customer, loyaltyapp.Adjustment{Delta: ptrTo(-1), Reason: "Sello de más"}); !errors.Is(err, loyaltyapp.ErrNoStamps) {
		t.Errorf("a reward is not undone: %v", err)
	}

	// The public page.
	p, ok, err := loyalty.PublicProgram(ctx, w.slug)
	if err != nil || !ok || p.StampsRequired != 3 || len(p.EarnServices) != 1 || len(p.RewardServices) != 1 {
		t.Errorf("public: %+v %v %v", p, ok, err)
	}
	if _, _, err := loyalty.PublicProgram(ctx, "no-existe"); !errors.Is(err, loyaltyapp.ErrBusinessNotFound) {
		t.Errorf("unknown slug: %v", err)
	}
}
