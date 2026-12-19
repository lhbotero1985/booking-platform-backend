//go:build integration

package app

import (
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"

	assistantapp "github.com/lhbotero1985/booking-platform-backend/internal/modules/assistant/application"
	loyaltyapp "github.com/lhbotero1985/booking-platform-backend/internal/modules/loyalty/application"
	schedapp "github.com/lhbotero1985/booking-platform-backend/internal/modules/scheduling/application"
)

// TestAssistantLoyaltyOnPostgres (FID-6, ADR-0043): the assistant reads the program and the card
// of the number's customer, and its accepted proposal books the free service with the reward;
// a second one, without rewards left, is refused as ErrRewardUnavailable and writes nothing.
func TestAssistantLoyaltyOnPostgres(t *testing.T) {
	ctx := t.Context()
	w := newBookingWorld(t)
	loyalty := NewLoyaltyService(w.pool, w.identity, w.catalog, w.sched, w.bizSvc)
	LinkLoyalty(w.sched, loyalty)
	read := AssistantLoyalty{Loyalty: loyalty}
	if _, ok, err := read.Program(ctx, w.biz); err != nil || ok {
		t.Fatalf("no program yet: %v %v", ok, err)
	}
	in := loyaltyapp.ProgramInput{StampsRequired: ptrTo(2), Active: ptrTo(true), Earn: loyaltyapp.ServiceSet{Set: true}, Reward: loyaltyapp.ServiceSet{Set: true}}
	if _, err := loyalty.PutProgram(ctx, w.owner, w.biz, in); err != nil {
		t.Fatal(err)
	}
	ana := w.customer(t)
	var ids []uuid.UUID
	for i, h := range []int{9, 10} {
		a, err := w.sched.Book(ctx, ana, w.in(w.at(h, 0), "asistente-premio-"+string(rune('1'+i))))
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
	var (
		customerID uuid.UUID
		phone      string
	)
	if err := w.pool.QueryRow(ctx, `SELECT c.id, c.phone FROM appointments a JOIN customers c ON c.id = a.customer_id WHERE a.id = $1`, ids[0]).
		Scan(&customerID, &phone); err != nil {
		t.Fatal(err)
	}
	prog, ok, err := read.Program(ctx, w.biz)
	if err != nil || !ok || prog.StampsRequired != 2 || prog.RewardServiceIDs != nil || !prog.Active {
		t.Fatalf("program %+v %v %v", prog, ok, err)
	}
	know := AssistantKnowledge{Businesses: w.bizSvc, Offer: w.catalog, Scheduling: w.sched}
	c, err := know.Customer(ctx, w.biz, phone)
	if err != nil || c.ID != customerID {
		t.Fatalf("customer %+v %v", c, err)
	}
	if card, err := read.Card(ctx, w.biz, c.ID); err != nil || card.Available != 1 || card.Stamps != 0 || card.TotalStamps != 2 {
		t.Fatalf("card %+v %v", card, err)
	}

	book := AssistantBooking{Scheduling: w.sched}
	next := func(h int) time.Time { return time.Date(2030, 3, 12, h, 0, 0, 0, w.bogota) }
	req := assistantapp.BookingRequest{BusinessID: w.biz, ServiceID: w.svc, ProfessionalID: w.pro, Phone: phone, Start: next(9), UseLoyaltyReward: true}
	id, err := book.Book(ctx, req)
	if err != nil {
		t.Fatal(err)
	}
	var (
		price int64
		free  bool
	)
	if err := w.pool.QueryRow(ctx, `SELECT price_minor, loyalty_reward FROM appointments WHERE id = $1`, id).Scan(&price, &free); err != nil {
		t.Fatal(err)
	}
	if price != 0 || !free {
		t.Errorf("free appointment: price %d, reward %v", price, free)
	}
	if card, _ := read.Card(ctx, w.biz, c.ID); card.Available != 0 || card.Reserved != 1 {
		t.Errorf("card after booking %+v", card)
	}
	before := count(t, w.pool, `SELECT count(*) FROM appointments WHERE business_id = $1`, w.biz)
	req.Start = next(10)
	if _, err := book.Book(ctx, req); !errors.Is(err, assistantapp.ErrRewardUnavailable) {
		t.Fatalf("second reward: %v", err)
	}
	if after := count(t, w.pool, `SELECT count(*) FROM appointments WHERE business_id = $1`, w.biz); after != before {
		t.Errorf("a refused reward wrote %d appointments", after-before)
	}
}
