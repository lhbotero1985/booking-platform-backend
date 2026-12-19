package application_test

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/google/uuid"

	"github.com/lhbotero1985/booking-platform-backend/internal/modules/assistant/application"
	"github.com/lhbotero1985/booking-platform-backend/internal/modules/assistant/application/assistanttest"
	"github.com/lhbotero1985/booking-platform-backend/internal/modules/assistant/domain"
)

type fakeLoyalty struct {
	program *application.LoyaltyProgram
	cards   map[uuid.UUID]application.LoyaltyCard
}

func (f fakeLoyalty) Program(context.Context, uuid.UUID) (application.LoyaltyProgram, bool, error) {
	if f.program == nil {
		return application.LoyaltyProgram{}, false, nil
	}
	return *f.program, true, nil
}

func (f fakeLoyalty) Card(_ context.Context, _, customerID uuid.UUID) (application.LoyaltyCard, error) {
	return f.cards[customerID], nil
}

func toolNames(ts []application.ToolSpec) []string {
	var out []string
	for _, t := range ts {
		out = append(out, t.Name)
	}
	return out
}

// TestLoyaltyInTheChat (FID-6): with a program the model reads the business's rule, the card of
// the customer who writes, and proposes the free service of a reward; the button books it with
// the reward.
func TestLoyaltyInTheChat(t *testing.T) {
	e := newAIEnv(t, nil)
	ana := uuid.Must(uuid.NewV7())
	e.know.Customers[e.biz.String()+"|"+customer] = application.Customer{ID: ana, Name: "Laura Gómez"}

	// Without the loyalty port (or a program) the model knows nothing of it.
	e.model.Script = []assistanttest.Step{{Text: "¡Hola Laura!"}}
	e.say(t, "wa-0", customer, domain.KindText, "hola")
	if turn := e.model.LastTurn(); strings.Contains(turn.Context, "fidelización") || slices.Contains(toolNames(turn.Tools), application.ToolLoyaltyCard) {
		t.Fatal("loyalty without a program")
	}

	e.svc.SetLoyalty(fakeLoyalty{
		program: &application.LoyaltyProgram{StampsRequired: 3, RewardServiceIDs: []uuid.UUID{e.svcID}, Active: true},
		cards:   map[uuid.UUID]application.LoyaltyCard{ana: {Stamps: 1, TotalStamps: 4, Available: 1}},
	})
	e.model.Script = []assistanttest.Step{
		e.proposeCall(application.ToolLoyaltyCard, `{}`),
		e.proposeCall(application.ToolProposeBooking, e.bookInput(`,"usar_premio":true`)),
		{Text: "Te envío el resumen: toca *Agendar*."},
	}
	e.say(t, "wa-1", customer, domain.KindText, "¿tengo algún premio? quiero usarlo el viernes a las 2 con Ana")
	turn := e.model.LastTurn()
	for _, want := range []string{"## Programa de fidelización", "Cada 3 servicios atendidos de: cualquier servicio, el cliente gana 1 servicio gratis.",
		"Servicios que se pueden pedir gratis con un premio: Corte clásico.", "Los premios no vencen."} {
		if !strings.Contains(turn.Context, want) {
			t.Errorf("context without %q", want)
		}
	}
	if !slices.Contains(toolNames(turn.Tools), application.ToolLoyaltyCard) || !strings.Contains(turn.Instructions, "usar_premio=true") {
		t.Error("tools or instructions without the loyalty program")
	}
	res := e.model.Results
	if len(res) != 2 || res[0].IsError || !strings.Contains(res[0].Result, `"premios_disponibles":1`) ||
		!strings.Contains(res[0].Result, `"servicios_gratis":["Corte clásico"]`) || !strings.Contains(res[0].Result, `"sellos":1`) || res[1].IsError {
		t.Fatalf("results: %+v", res)
	}
	p := e.lastProposal(t)
	prop := e.lastSent(t)
	if !p.UseLoyaltyReward || !strings.Contains(prop.Text, "Precio: gratis con tu premio de fidelización") || strings.Contains(prop.Text, "$25.000") {
		t.Fatalf("proposal %+v, sent %+v", p, prop)
	}
	e.say(t, "wa-2", customer, domain.KindButton, prop.Buttons[0].ID)
	if calls := e.booking.CallsOf(); len(calls) != 1 || !calls[0].Request.UseLoyaltyReward {
		t.Fatalf("calls: %+v", calls)
	}

	// Paused: the rule says no stamps are added, the rewards still count.
	e.svc.SetLoyalty(fakeLoyalty{program: &application.LoyaltyProgram{StampsRequired: 5, EarnServiceIDs: []uuid.UUID{e.svcID}}})
	e.model.Script = []assistanttest.Step{{Text: "Claro."}}
	e.say(t, "wa-3", customer, domain.KindText, "¿cómo funciona la tarjeta?")
	if c := e.model.LastTurn().Context; !strings.Contains(c, "Cada 5 servicios atendidos de: Corte clásico") || !strings.Contains(c, "El programa está pausado") {
		t.Errorf("paused program: %s", c)
	}
}

// TestLoyaltyRewardChecks (FID-6): the model cannot promise a reward the customer does not have,
// for a service the program does not give, nor to a new customer; a reward gone at the button is
// explained.
func TestLoyaltyRewardChecks(t *testing.T) {
	e := newAIEnv(t, nil)
	ana := uuid.Must(uuid.NewV7())
	other := uuid.Must(uuid.NewV7())
	prog := &application.LoyaltyProgram{StampsRequired: 3, RewardServiceIDs: []uuid.UUID{other}, Active: true}
	e.svc.SetLoyalty(fakeLoyalty{program: prog, cards: map[uuid.UUID]application.LoyaltyCard{ana: {Available: 1}}})
	withReward := e.bookInput(`,"usar_premio":true,"nombre_cliente":"Laura Gómez"`)

	// New customer: no rewards.
	e.model.Script = []assistanttest.Step{e.proposeCall(application.ToolProposeBooking, withReward), {Text: "..."}}
	e.say(t, "wa-1", customer, domain.KindText, "quiero mi corte gratis")
	if r := e.model.Results; !r[len(r)-1].IsError {
		t.Error("service not given for free: proposal accepted")
	}
	prog.RewardServiceIDs = nil
	e.model.Script = []assistanttest.Step{e.proposeCall(application.ToolProposeBooking, withReward), {Text: "..."}}
	e.say(t, "wa-2", customer, domain.KindText, "quiero mi corte gratis")
	if r := e.model.Results; !r[len(r)-1].IsError || !strings.Contains(r[len(r)-1].Result, "cliente es nuevo") {
		t.Errorf("new customer: %+v", r[len(r)-1])
	}
	// Known customer without available rewards.
	e.know.Customers[e.biz.String()+"|"+customer] = application.Customer{ID: uuid.Must(uuid.NewV7()), Name: "Laura Gómez"}
	e.model.Script = []assistanttest.Step{e.proposeCall(application.ToolProposeBooking, withReward), {Text: "..."}}
	e.say(t, "wa-3", customer, domain.KindText, "quiero mi corte gratis")
	if r := e.model.Results; !r[len(r)-1].IsError || !strings.Contains(r[len(r)-1].Result, "no tiene premios disponibles") {
		t.Errorf("no rewards: %+v", r[len(r)-1])
	}
	// With a reward: proposed; scheduling refuses it at the button (spent meanwhile).
	e.know.Customers[e.biz.String()+"|"+customer] = application.Customer{ID: ana, Name: "Laura Gómez"}
	e.model.Script = []assistanttest.Step{e.proposeCall(application.ToolProposeBooking, withReward), {Text: "..."}}
	e.say(t, "wa-4", customer, domain.KindText, "quiero mi corte gratis")
	e.booking.Err = errors.Join(application.ErrRewardUnavailable, errors.New("spent"))
	e.say(t, "wa-5", customer, domain.KindButton, e.lastSent(t).Buttons[0].ID)
	if got := e.lastSent(t).Text; !strings.Contains(got, "Ya no tienes un premio disponible") {
		t.Errorf("refusal: %q", got)
	}
	if p := e.lastProposal(t); p.Result != domain.ResultFailed || p.ErrorCode != "REWARD_UNAVAILABLE" {
		t.Errorf("proposal: %+v", p)
	}
}
