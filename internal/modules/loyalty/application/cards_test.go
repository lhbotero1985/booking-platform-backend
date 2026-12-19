package application_test

import (
	"context"
	"errors"
	"testing"

	"github.com/google/uuid"

	identity "github.com/lhbotero1985/booking-platform-backend/internal/modules/identity/contract"
	"github.com/lhbotero1985/booking-platform-backend/internal/modules/loyalty/application"
)

func TestMyCards(t *testing.T) {
	e := newEnv(t)
	ctx := context.Background()
	ana := identity.Principal{UserID: uuid.Must(uuid.NewV7())}
	inBiz, inOther := uuid.Must(uuid.NewV7()), uuid.Must(uuid.NewV7())

	if cards, err := e.svc.MyCards(ctx, ana); err != nil || len(cards) != 0 {
		t.Fatalf("no customer records: %+v %v", cards, err)
	}
	e.customers.Add(e.biz, inBiz, ana.UserID)
	e.customers.Add(e.other, inOther, ana.UserID)
	e.customers.Add(e.biz, uuid.Must(uuid.NewV7()), uuid.Nil) // someone else
	if cards, err := e.svc.MyCards(ctx, ana); err != nil || len(cards) != 0 {
		t.Fatalf("no programs: %+v %v", cards, err)
	}

	// Barbería Centro: active, Corte free; Arte Uñas: paused and the card is empty (hidden).
	if _, err := e.svc.PutProgram(ctx, e.owner, e.biz, application.ProgramInput{StampsRequired: ptr(2), Active: ptr(true), Earn: all(), Reward: only(e.corte)}); err != nil {
		t.Fatal(err)
	}
	if _, err := e.svc.PutProgram(ctx, e.ninja, e.other, application.ProgramInput{StampsRequired: ptr(5), Active: ptr(false), Earn: all(), Reward: all()}); err != nil {
		t.Fatal(err)
	}
	for range 3 {
		if err := e.svc.AppointmentEventRecorded(ctx, e.completed(inBiz, e.corte)); err != nil {
			t.Fatal(err)
		}
	}
	cards, err := e.svc.MyCards(ctx, ana)
	if err != nil || len(cards) != 1 {
		t.Fatalf("cards: %+v %v", cards, err)
	}
	c := cards[0]
	if c.Business.Name != "Barbería Centro" || c.Program.StampsRequired != 2 || c.Card.Stamps != 1 || c.Card.TotalStamps != 3 || c.Card.Available != 1 {
		t.Errorf("card: %+v", c)
	}
	if len(c.RewardServices) != 1 || c.RewardServices[0].ID != e.corte {
		t.Errorf("reward services: %+v", c.RewardServices)
	}

	// A paused program still shows a card with stamps.
	ev := e.completed(inOther, e.ajeno)
	if _, err := e.svc.PutProgram(ctx, e.ninja, e.other, application.ProgramInput{StampsRequired: ptr(5), Active: ptr(true), Earn: all(), Reward: all()}); err != nil {
		t.Fatal(err)
	}
	if err := e.svc.AppointmentEventRecorded(ctx, ev); err != nil {
		t.Fatal(err)
	}
	if _, err := e.svc.PutProgram(ctx, e.ninja, e.other, application.ProgramInput{StampsRequired: ptr(5), Active: ptr(false), Earn: all(), Reward: all()}); err != nil {
		t.Fatal(err)
	}
	cards, err = e.svc.MyCards(ctx, ana)
	if err != nil || len(cards) != 2 || cards[0].Business.Name != "Arte Uñas" || cards[0].Card.Stamps != 1 || cards[0].Program.Active {
		t.Fatalf("paused with stamps, by name: %+v %v", cards, err)
	}
}

func TestCustomerCardAndAdjustments(t *testing.T) {
	e := newEnv(t)
	ctx := context.Background()
	carlos := uuid.Must(uuid.NewV7())
	e.customers.Add(e.biz, carlos, uuid.Nil)
	one, minus := ptr(1), ptr(-1)
	adj := func(p identity.Principal, delta *int, reason string) (application.CustomerCard, error) {
		return e.svc.AdjustStamps(ctx, p, e.biz, carlos, application.Adjustment{Delta: delta, Reason: reason})
	}

	// Authorization and the customer of another business.
	if _, err := e.svc.CustomerCard(ctx, e.ninja, e.biz, carlos); !errors.Is(err, identity.ErrNotFound) {
		t.Errorf("another business: %v", err)
	}
	if _, err := e.svc.CustomerCard(ctx, e.barber, e.biz, uuid.Must(uuid.NewV7())); !errors.Is(err, application.ErrCustomerNotFound) {
		t.Errorf("unknown customer: %v", err)
	}
	card, err := e.svc.CustomerCard(ctx, e.barber, e.biz, carlos)
	if err != nil || card.Program != nil || card.Card.Stamps != 0 || len(card.History) != 0 {
		t.Fatalf("empty card: %+v %v", card, err)
	}
	if _, err := adj(e.barber, one, "Se olvidó el sello"); !errors.Is(err, identity.ErrForbidden) {
		t.Errorf("the professional cannot adjust: %v", err)
	}
	var verr *application.ValidationError
	if _, err := adj(e.owner, ptr(2), " no "); !errors.As(err, &verr) || len(verr.Fields) != 2 {
		t.Errorf("validation: %v", err)
	}
	if _, err := adj(e.owner, one, "Se olvidó el sello"); !errors.Is(err, application.ErrNoProgram) {
		t.Errorf("no program: %v", err)
	}
	if _, err := e.svc.PutProgram(ctx, e.owner, e.biz, application.ProgramInput{StampsRequired: ptr(2), Active: ptr(true), Earn: all(), Reward: all()}); err != nil {
		t.Fatal(err)
	}
	if _, err := adj(e.owner, minus, "Sello de más"); !errors.Is(err, application.ErrNoStamps) {
		t.Errorf("nothing to remove: %v", err)
	}

	// An appointment stamp, then one by hand completes the reward; one more and it is removed.
	stamp := e.completed(carlos, e.corte)
	if err := e.svc.AppointmentEventRecorded(ctx, stamp); err != nil {
		t.Fatal(err)
	}
	card, err = adj(e.owner, one, "  Cita de ayer   sin cerrar ")
	if err != nil || card.Card.Stamps != 0 || card.Card.TotalStamps != 2 || card.Card.Available != 1 {
		t.Fatalf("+1 completes the reward: %+v %v", card, err)
	}
	if _, err := adj(e.owner, minus, "Sello de más"); !errors.Is(err, application.ErrNoStamps) {
		t.Errorf("a reward already earned is not undone: %v", err)
	}
	if _, err := adj(e.owner, one, "Promoción"); err != nil {
		t.Fatal(err)
	}
	card, err = adj(e.owner, minus, "Sello de más")
	if err != nil || card.Card.Stamps != 0 || card.Card.TotalStamps != 2 {
		t.Fatalf("-1: %+v %v", card, err)
	}
	h := card.History
	if len(h) != 4 || h[0].Delta != -1 || h[0].By != e.owner.UserID || h[2].Reason != "Cita de ayer sin cerrar" || h[3].AppointmentID != stamp.AppointmentID {
		t.Errorf("history: %+v", h)
	}
	n := 0
	for _, a := range e.store.Audit {
		if a.Action == application.AuditStampsAdjusted {
			n++
		}
	}
	if n != 3 {
		t.Errorf("audited adjustments = %d, want 3", n)
	}
}

func TestPublicProgram(t *testing.T) {
	e := newEnv(t)
	ctx := context.Background()
	if _, _, err := e.svc.PublicProgram(ctx, "no-existe"); !errors.Is(err, application.ErrBusinessNotFound) {
		t.Errorf("unknown slug: %v", err)
	}
	if _, ok, err := e.svc.PublicProgram(ctx, "barberia-centro"); ok || err != nil {
		t.Errorf("no program: %v %v", ok, err)
	}
	if _, err := e.svc.PutProgram(ctx, e.owner, e.biz, application.ProgramInput{StampsRequired: ptr(5), Active: ptr(false), Earn: all(), Reward: only(e.corte)}); err != nil {
		t.Fatal(err)
	}
	if _, ok, err := e.svc.PublicProgram(ctx, "barberia-centro"); ok || err != nil {
		t.Errorf("paused: %v %v", ok, err)
	}
	if _, err := e.svc.PutProgram(ctx, e.owner, e.biz, application.ProgramInput{StampsRequired: ptr(5), Active: ptr(true), Earn: all(), Reward: only(e.corte)}); err != nil {
		t.Fatal(err)
	}
	p, ok, err := e.svc.PublicProgram(ctx, "barberia-centro")
	if err != nil || !ok || p.StampsRequired != 5 || len(p.EarnServices) != 2 || len(p.RewardServices) != 1 || p.RewardServices[0].ID != e.corte {
		t.Errorf("active: %+v %v %v", p, ok, err)
	}
}
