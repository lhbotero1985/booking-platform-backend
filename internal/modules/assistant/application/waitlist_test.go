package application_test

import (
	"context"
	"errors"
	"strings"
	"sync"
	"testing"

	"github.com/google/uuid"

	"github.com/lhbotero1985/booking-platform-backend/internal/modules/assistant/application"
	"github.com/lhbotero1985/booking-platform-backend/internal/modules/assistant/application/assistanttest"
	"github.com/lhbotero1985/booking-platform-backend/internal/modules/assistant/domain"
)

// fakeWaitlist records the accepted waitlist proposals and returns Err.
type fakeWaitlist struct {
	mu    sync.Mutex
	calls []application.WaitlistRequest
	Err   error
}

func (w *fakeWaitlist) Join(_ context.Context, r application.WaitlistRequest) error {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.calls = append(w.calls, r)
	return w.Err
}

func (w *fakeWaitlist) callsOf() []application.WaitlistRequest {
	w.mu.Lock()
	defer w.mu.Unlock()
	return append([]application.WaitlistRequest(nil), w.calls...)
}

func hasTool(ts []application.ToolSpec, name string) bool {
	for _, t := range ts {
		if t.Name == name {
			return true
		}
	}
	return false
}

func (e *aiEnv) waitInput(extra string) string {
	return `{"servicio_id":"` + e.svcID.String() + `","fecha":"2026-12-18","franja":"tarde"` + extra + `}`
}

// LE-5: the model offers the waitlist of a full day; only the customer's button joins it.
func TestProposeWaitlistAndAccept(t *testing.T) {
	e := newAIEnv(t, nil)
	// Without the waitlist wired the tool is not offered and is unknown.
	e.model.Script = []assistanttest.Step{e.proposeCall(application.ToolProposeWaitlist, e.waitInput(`,"nombre_cliente":"Laura Gómez"`)), {Text: "Hola"}}
	e.say(t, "wa-0", customer, domain.KindText, "hola")
	if hasTool(e.model.LastTurn().Tools, application.ToolProposeWaitlist) || !e.model.Results[0].IsError {
		t.Fatalf("tool without waitlist: %+v", e.model.Results)
	}

	w := &fakeWaitlist{}
	e.svc.SetWaitlist(w)
	e.model.Script = []assistanttest.Step{
		e.proposeCall(application.ToolProposeWaitlist, e.waitInput("")), // new customer without a name
		e.proposeCall(application.ToolProposeWaitlist, e.waitInput(`,"nombre_cliente":" Laura  Gómez "`)),
		{Text: "Te envío el resumen: toca *Anotarme* para confirmar."},
	}
	e.say(t, "wa-1", customer, domain.KindText, "anótame en la lista del viernes en la tarde")
	if !hasTool(e.model.LastTurn().Tools, application.ToolProposeWaitlist) {
		t.Fatal("tool not offered")
	}
	res := e.model.Results[len(e.model.Results)-2:]
	if !res[0].IsError || !strings.Contains(res[0].Result, "nombre") || res[1].IsError {
		t.Fatalf("results: %+v", res)
	}
	prop := e.lastSent(t)
	if prop.Title != "🕒 Lista de espera" || len(prop.Buttons) != 2 || prop.Buttons[0].Label != "✅ Anotarme" ||
		!strings.Contains(prop.Text, "*Corte clásico* con cualquier profesional") ||
		!strings.Contains(prop.Text, "viernes 18 de diciembre, en la tarde") || !strings.Contains(prop.Text, "A nombre de: Laura Gómez") ||
		!strings.Contains(prop.Text, "No es una cita") {
		t.Fatalf("proposal sent: %+v", prop)
	}
	p := e.lastProposal(t)
	if p.Kind != domain.ProposalWaitlist || p.WaitlistDate != "2026-12-18" || p.WaitlistWindow != "AFTERNOON" ||
		p.ProfessionalID != uuid.Nil || p.ServiceID != e.svcID || !p.ExpiresAt.Equal(e.clock.Now().Add(domain.ProposalTTL)) {
		t.Fatalf("proposal: %+v", p)
	}
	if len(w.callsOf()) != 0 {
		t.Fatal("joined before the button")
	}

	e.say(t, "wa-2", customer, domain.KindButton, prop.Buttons[0].ID)
	want := application.WaitlistRequest{BusinessID: e.biz, ServiceID: e.svcID, Phone: customer, Name: "Laura Gómez",
		Date: "2026-12-18", Window: "AFTERNOON"}
	if calls := w.callsOf(); len(calls) != 1 || calls[0] != want {
		t.Fatalf("calls: %+v", calls)
	}
	if got := e.lastSent(t).Text; !strings.HasPrefix(got, "✅ Listo, quedaste en la lista de espera:") || !strings.Contains(got, "salir de la lista") {
		t.Fatalf("accepted: %q", got)
	}
	if p := e.lastProposal(t); p.Result != domain.ResultAccepted || p.UsedAt.IsZero() {
		t.Fatalf("after: %+v", p)
	}
	if n := len(e.booking.CallsOf()); n != 0 {
		t.Fatalf("%d bookings", n)
	}
}

func TestWaitlistProposalValidationAndRefusals(t *testing.T) {
	e := newAIEnv(t, nil)
	w := &fakeWaitlist{}
	e.svc.SetWaitlist(w)
	e.know.Customers[e.biz.String()+"|"+customer] = application.Customer{ID: uuid.Must(uuid.NewV7()), Name: "Laura Gómez"}
	other := uuid.Must(uuid.NewV7()).String()
	cases := map[string]string{
		"ya pasó":            `{"servicio_id":"` + e.svcID.String() + `","fecha":"2026-12-16","franja":"tarde"}`,
		"franja inválida":    `{"servicio_id":"` + e.svcID.String() + `","fecha":"2026-12-18","franja":"madrugada"}`,
		"no hace este":       `{"servicio_id":"` + e.svcID.String() + `","profesional_id":"` + other + `","fecha":"2026-12-18","franja":"tarde"}`,
		"servicio no existe": `{"servicio_id":"` + other + `","fecha":"2026-12-18","franja":"tarde"}`,
		"fecha inválida":     `{"servicio_id":"` + e.svcID.String() + `","fecha":"18/12","franja":"tarde"}`,
	}
	for want, input := range cases {
		e.model.Script = []assistanttest.Step{e.proposeCall(application.ToolProposeWaitlist, input), {Text: "ok"}}
		e.say(t, "wv-"+want, customer, domain.KindText, "lista")
		r := e.model.Results[len(e.model.Results)-1]
		if !r.IsError || !strings.Contains(r.Result, want) {
			t.Fatalf("%s: %+v", want, r)
		}
	}
	if ps := e.store.ProposalsOf(e.conversation(t).ID); len(ps) != 0 {
		t.Fatalf("stored %d proposals", len(ps))
	}

	// A known customer with a professional: no name needed. The refusals are explained.
	refusals := []struct {
		err        error
		code, text string
	}{
		{application.ErrWaitlistSlotsAvailable, "WAITLIST_SLOTS_AVAILABLE", "Ya hay horarios libres"},
		{application.ErrWaitlistLimit, "WAITLIST_LIMIT", "máximo de listas de espera"},
		{application.ErrWaitlistDuplicate, "WAITLIST_DUPLICATE", "Ya estás en la lista de espera"},
		{application.ErrNotBookable, "NOT_BOOKABLE", "ya no se puede reservar"},
	}
	for _, r := range refusals {
		w.Err = errors.Join(r.err, errors.New("cause"))
		e.model.Script = []assistanttest.Step{e.proposeCall(application.ToolProposeWaitlist,
			`{"servicio_id":"`+e.svcID.String()+`","profesional_id":"`+e.p1.String()+`","fecha":"2026-12-19","franja":"todo_el_dia"}`), {Text: "Toca Anotarme."}}
		e.say(t, "wr-"+r.code, customer, domain.KindText, "lista")
		prop := e.lastSent(t)
		if !strings.Contains(prop.Text, "*Corte clásico* con Ana") || !strings.Contains(prop.Text, "a cualquier hora") ||
			strings.Contains(prop.Text, "A nombre de") {
			t.Fatalf("proposal: %+v", prop)
		}
		e.say(t, "wb-"+r.code, customer, domain.KindButton, prop.Buttons[0].ID)
		if got := e.lastSent(t).Text; !strings.Contains(got, r.text) {
			t.Fatalf("%s: %q", r.code, got)
		}
		if p := e.lastProposal(t); p.Result != domain.ResultFailed || p.ErrorCode != r.code {
			t.Fatalf("%s: %+v", r.code, p)
		}
	}
	if calls := w.callsOf(); len(calls) != len(refusals) || calls[0].ProfessionalID != e.p1 || calls[0].Window != "ALL_DAY" || calls[0].Name != "" {
		t.Fatalf("calls: %+v", calls)
	}

	// No: nothing joined.
	w.Err = nil
	e.model.Script = []assistanttest.Step{e.proposeCall(application.ToolProposeWaitlist, e.waitInput("")), {Text: "Toca un botón."}}
	e.say(t, "wn-1", customer, domain.KindText, "lista")
	prop := e.lastSent(t)
	e.say(t, "wn-2", customer, domain.KindButton, prop.Buttons[1].ID)
	if got := e.lastSent(t).Text; !strings.Contains(got, "no te anoto") || len(w.callsOf()) != len(refusals) {
		t.Fatalf("declined: %q", got)
	}
}
