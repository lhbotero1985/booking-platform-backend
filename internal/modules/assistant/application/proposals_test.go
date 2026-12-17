package application_test

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/lhbotero1985/booking-platform-backend/internal/modules/assistant/application"
	"github.com/lhbotero1985/booking-platform-backend/internal/modules/assistant/application/assistanttest"
	"github.com/lhbotero1985/booking-platform-backend/internal/modules/assistant/domain"
)

// say receives a message a minute after the previous one (the replies of a turn are stored at
// its time; a fixed clock would mix them with the next message).
func (e *aiEnv) say(t *testing.T, id, from string, kind domain.MessageKind, text string) {
	t.Helper()
	e.clock.Advance(time.Minute)
	e.receive(t, e.biz, id, from, kind, text)
}

func (e *aiEnv) proposeCall(tool, input string) assistanttest.Step {
	return assistanttest.Step{Calls: []assistanttest.ToolCall{{Name: tool, Input: input}}}
}

// bookInput proposes Corte clásico with Ana on Friday 18 at 14:00 (a free slot).
func (e *aiEnv) bookInput(extra string) string {
	return `{"servicio_id":"` + e.svcID.String() + `","profesional_id":"` + e.p1.String() + `","fecha":"2026-12-18","hora":"14:00"` + extra + `}`
}

func (e *aiEnv) lastProposal(t *testing.T) domain.Proposal {
	t.Helper()
	ps := e.store.ProposalsOf(e.conversation(t).ID)
	if len(ps) == 0 {
		t.Fatal("no proposal")
	}
	return ps[len(ps)-1]
}

func (e *aiEnv) lastSent(t *testing.T) assistanttest.Sent {
	t.Helper()
	sent := e.gw.Messages()
	if len(sent) == 0 {
		t.Fatal("nothing sent")
	}
	return sent[len(sent)-1]
}

// The model proposes; nothing is booked until the customer presses Agendar, and the button is
// answered by the server (no model), once.
func TestProposeBookingAndAccept(t *testing.T) {
	e := newAIEnv(t, nil)
	e.model.Script = []assistanttest.Step{
		e.proposeCall(application.ToolProposeBooking, e.bookInput("")), // new customer without a name
		e.proposeCall(application.ToolProposeBooking, e.bookInput(`,"nombre_cliente":"  Laura   Gómez "`)),
		{Text: "Te envío el resumen: toca *Agendar* para confirmar."},
	}
	e.say(t, "wa-1", customer, domain.KindText, "sí, el viernes a las 2 con Ana, soy Laura Gómez")
	res := e.model.Results
	if len(res) != 2 || !res[0].IsError || !strings.Contains(res[0].Result, "nombre") || res[1].IsError {
		t.Fatalf("results: %+v", res)
	}
	sent := e.gw.Messages()
	prop := sent[len(sent)-1]
	if len(sent) != 3 || sent[1].Text != "Te envío el resumen: toca *Agendar* para confirmar." || prop.Title != "📅 Confirma tu cita" ||
		prop.Footer != domain.ProposalFooter || len(prop.Buttons) != 2 || prop.Buttons[0].Label != "✅ Agendar" ||
		!strings.Contains(prop.Text, "*Corte clásico* con Ana") || !strings.Contains(prop.Text, "viernes 18 de diciembre, 2:00 p. m.") ||
		!strings.Contains(prop.Text, "$25.000 COP") || !strings.Contains(prop.Text, "A nombre de: Laura Gómez") {
		t.Fatalf("sent: %+v", sent)
	}
	p := e.lastProposal(t)
	if p.Kind != domain.ProposalBook || !p.UsedAt.IsZero() || p.CustomerPhone != customer || p.CustomerName != "Laura Gómez" ||
		!p.ExpiresAt.Equal(e.clock.Now().Add(domain.ProposalTTL)) || prop.Buttons[0].ID != domain.ProposalButtonID(p.ID, true) {
		t.Fatalf("proposal: %+v", p)
	}
	if n := len(e.booking.CallsOf()); n != 0 {
		t.Fatalf("%d bookings before the button", n)
	}
	// Writing "sí" is not the button: the model answers, nothing is booked.
	e.model.Script = []assistanttest.Step{{Text: "Toca el botón *Agendar* del resumen."}}
	e.say(t, "wa-2", customer, domain.KindText, "sí")
	if n := len(e.booking.CallsOf()); n != 0 || len(e.model.Turns) != 2 {
		t.Fatalf("bookings %d, turns %d, sent %+v", n, len(e.model.Turns), e.gw.Messages())
	}

	e.say(t, "wa-3", customer, domain.KindButton, prop.Buttons[0].ID)
	calls := e.booking.CallsOf()
	want := application.BookingRequest{BusinessID: e.biz, ServiceID: e.svcID, ProfessionalID: e.p1, Phone: customer, Name: "Laura Gómez",
		Start: time.Date(2026, 12, 18, 19, 0, 0, 0, time.UTC)}
	if len(calls) != 1 || calls[0].Kind != "book" || calls[0].Request != want {
		t.Fatalf("calls: %+v", calls)
	}
	if got := e.lastSent(t).Text; !strings.HasPrefix(got, "✅ ¡Listo! Tu cita quedó agendada:\n*Corte clásico* con Ana") {
		t.Fatalf("confirmation: %q", got)
	}
	if p := e.lastProposal(t); p.Result != domain.ResultAccepted || p.AppointmentID == uuid.Nil || p.UsedAt.IsZero() {
		t.Fatalf("proposal after: %+v", p)
	}
	if len(e.model.Turns) != 2 {
		t.Fatal("the button went to the model")
	}
	// The model's next turn sees the button as a confirmation, not its id.
	e.model.Script = []assistanttest.Step{{Text: "¡Te esperamos!"}}
	e.say(t, "wa-4", customer, domain.KindText, "gracias")
	if h := e.model.LastTurn().History; !strings.Contains(h[len(h)-2].Text, "quedó agendada") ||
		!strings.Contains(h[len(h)-3].Text, "Sí, confirmar la propuesta") || strings.Contains(h[len(h)-3].Text, "prop:") {
		t.Fatalf("history: %+v", h)
	}
	// Pressing it again does nothing.
	e.say(t, "wa-5", customer, domain.KindButton, prop.Buttons[0].ID)
	if n := len(e.booking.CallsOf()); n != 1 || e.lastSent(t).Text != "Eso ya quedó listo 👍" {
		t.Fatalf("second press: %d calls, %q", n, e.lastSent(t).Text)
	}
}

// What the model proposes is checked against the catalog, the engine and the customer's
// appointments; a known customer needs no name.
func TestProposalValidation(t *testing.T) {
	e := newAIEnv(t, nil)
	appt, done := uuid.Must(uuid.NewV7()), uuid.Must(uuid.NewV7())
	e.know.Customers[e.biz.String()+"|"+customer] = application.Customer{Name: "Laura Gómez", Upcoming: []application.Visit{
		{ID: appt, ServiceID: e.svcID, ProfessionalID: e.p2, Start: time.Date(2026, 12, 18, 14, 0, 0, 0, time.UTC), Service: "Corte clásico", Professional: "Beto", Status: "CONFIRMED"},
		{ID: done, ServiceID: e.svcID, ProfessionalID: e.p2, Start: time.Date(2026, 12, 17, 16, 0, 0, 0, time.UTC), Service: "Corte clásico", Professional: "Beto", Status: "COMPLETED"},
	}}
	other := uuid.NewString()
	bad := map[string]assistanttest.ToolCall{
		"no está libre":        {Name: application.ToolProposeBooking, Input: `{"servicio_id":"` + e.svcID.String() + `","profesional_id":"` + e.p1.String() + `","fecha":"2026-12-18","hora":"15:00"}`},
		"no hace este":         {Name: application.ToolProposeBooking, Input: `{"servicio_id":"` + e.svcID.String() + `","profesional_id":"` + other + `","fecha":"2026-12-18","hora":"14:00"}`},
		"servicio no existe":   {Name: application.ToolProposeBooking, Input: `{"servicio_id":"` + other + `","profesional_id":"` + e.p1.String() + `","fecha":"2026-12-18","hora":"14:00"}`},
		"inválida":             {Name: application.ToolProposeBooking, Input: `{"servicio_id":"` + e.svcID.String() + `","profesional_id":"` + e.p1.String() + `","fecha":"18/12","hora":"14:00"}`},
		"ese día no":           {Name: application.ToolProposeBooking, Input: `{"servicio_id":"` + e.svcID.String() + `","profesional_id":"` + e.p1.String() + `","fecha":"2026-12-28","hora":"14:00"}`},
		"no es de este":        {Name: application.ToolProposeCancel, Input: `{"cita_id":"` + other + `"}`},
		"ya no se puede":       {Name: application.ToolProposeCancel, Input: `{"cita_id":"` + done.String() + `"}`},
		"no está libre (move)": {Name: application.ToolProposeReschedule, Input: `{"cita_id":"` + appt.String() + `","fecha":"2026-12-18","hora":"14:00"}`}, // Ana's slot, not Beto's
	}
	var calls []assistanttest.ToolCall
	var frags []string
	for frag, c := range bad {
		calls, frags = append(calls, c), append(frags, strings.TrimSuffix(frag, " (move)"))
	}
	calls = append(calls, assistanttest.ToolCall{Name: application.ToolProposeReschedule,
		Input: `{"cita_id":"` + appt.String() + `","fecha":"2026-12-18","hora":"15:00"}`})
	e.model.Script = []assistanttest.Step{{Calls: calls}, {Text: "Revisa el cambio."}}
	e.say(t, "wa-1", customer, domain.KindText, "muévela a las 3")
	res := e.model.Results
	for i, frag := range frags {
		if !res[i].IsError || !strings.Contains(res[i].Result, frag) {
			t.Errorf("%q: %+v", frag, res[i])
		}
	}
	if last := res[len(res)-1]; last.IsError {
		t.Fatalf("reschedule: %+v", last)
	}
	p := e.lastProposal(t)
	prop := e.lastSent(t)
	if p.Kind != domain.ProposalReschedule || p.AppointmentID != appt || p.CustomerName != "" ||
		prop.Title != "🔁 Confirma el cambio" || prop.Buttons[0].Label != "Confirmar cambio" ||
		!strings.Contains(prop.Text, "Antes: viernes 18 de diciembre, 9:00 a. m.") || !strings.Contains(prop.Text, "Ahora: viernes 18 de diciembre, 3:00 p. m.") {
		t.Fatalf("proposal %+v, sent %+v", p, prop)
	}
	if !strings.Contains(e.model.LastTurn().Context, appt.String()) {
		t.Fatal("the context lacks the appointment's id")
	}
	e.say(t, "wa-2", customer, domain.KindButton, prop.Buttons[0].ID)
	c := e.booking.CallsOf()
	if len(c) != 1 || c[0].Kind != "reschedule" || c[0].AppointmentID != appt || c[0].Phone != customer ||
		!c[0].Start.Equal(time.Date(2026, 12, 18, 20, 0, 0, 0, time.UTC)) {
		t.Fatalf("calls: %+v", c)
	}
	if !strings.HasPrefix(e.lastSent(t).Text, "✅ Listo, cambié tu cita") {
		t.Fatalf("reply: %q", e.lastSent(t).Text)
	}
}

// No, an expired proposal, a replaced one and another number's button carry nothing out.
func TestProposalDeclinedExpiredReplaced(t *testing.T) {
	e := newAIEnv(t, nil)
	appt := uuid.Must(uuid.NewV7())
	e.know.Customers[e.biz.String()+"|"+customer] = application.Customer{Name: "Laura", Upcoming: []application.Visit{
		{ID: appt, ServiceID: e.svcID, ProfessionalID: e.p2, Start: time.Date(2026, 12, 18, 14, 0, 0, 0, time.UTC), Service: "Corte clásico", Professional: "Beto", Status: "PENDING_CONFIRMATION"},
	}}
	propose := func(id, tool, input string) domain.Proposal {
		t.Helper()
		e.model.Script = []assistanttest.Step{e.proposeCall(tool, input), {Text: "Toca el botón."}}
		e.say(t, id, customer, domain.KindText, "listo")
		return e.lastProposal(t)
	}
	cancel := propose("wa-1", application.ToolProposeCancel, `{"cita_id":"`+appt.String()+`"}`)
	if s := e.lastSent(t); s.Title != "¿Cancelar esta cita?" || s.Buttons[1].Label != "No, mantenerla" {
		t.Fatalf("sent: %+v", s)
	}
	e.say(t, "wa-2", customer, domain.KindButton, domain.ProposalButtonID(cancel.ID, false))
	if p := e.lastProposal(t); p.Result != domain.ResultDeclined || e.lastSent(t).Text != "Perfecto, tu cita sigue en pie 👍" {
		t.Fatalf("declined: %+v %q", p, e.lastSent(t).Text)
	}
	// A newer proposal replaces the open one.
	first := propose("wa-3", application.ToolProposeBooking, e.bookInput(""))
	second := propose("wa-4", application.ToolProposeCancel, `{"cita_id":"`+appt.String()+`"}`)
	if ps := e.store.ProposalsOf(e.conversation(t).ID); ps[1].ID != first.ID || ps[1].Result != domain.ResultReplaced {
		t.Fatalf("first: %+v", ps[1])
	}
	e.say(t, "wa-5", customer, domain.KindButton, domain.ProposalButtonID(first.ID, true))
	if !strings.Contains(e.lastSent(t).Text, "ya no está vigente") {
		t.Fatalf("replaced: %q", e.lastSent(t).Text)
	}
	// Another number pressing a copy of the button.
	e.say(t, "wa-6", "+573009998877", domain.KindButton, domain.ProposalButtonID(second.ID, true))
	// Expired.
	e.clock.Advance(domain.ProposalTTL)
	e.say(t, "wa-7", customer, domain.KindButton, domain.ProposalButtonID(second.ID, true))
	if !strings.Contains(e.lastSent(t).Text, "ya no está vigente") {
		t.Fatalf("expired: %q", e.lastSent(t).Text)
	}
	if n := len(e.booking.CallsOf()); n != 0 {
		t.Fatalf("%d calls", n)
	}
	// A made-up proposal id.
	e.say(t, "wa-8", customer, domain.KindButton, domain.ProposalButtonID(uuid.Must(uuid.NewV7()), true))
	if n := len(e.booking.CallsOf()); n != 0 || !strings.Contains(e.lastSent(t).Text, "ya no está vigente") {
		t.Fatalf("unknown: %d calls, %q", n, e.lastSent(t).Text)
	}
}

// A rule that refuses the change is explained and closes the proposal; a technical failure
// leaves it open to press again; a busy agenda retries the turn.
func TestProposalRefusedOrFailed(t *testing.T) {
	e := newAIEnv(t, nil)
	propose := func(id string) domain.Proposal {
		t.Helper()
		e.model.Script = []assistanttest.Step{e.proposeCall(application.ToolProposeBooking, e.bookInput(`,"nombre_cliente":"Laura Gómez"`)), {Text: "Toca Agendar."}}
		e.say(t, id, customer, domain.KindText, "a las 2")
		return e.lastProposal(t)
	}
	p := propose("wa-1")
	e.booking.Errs = []error{application.ErrSlotTaken}
	e.say(t, "wa-2", customer, domain.KindButton, domain.ProposalButtonID(p.ID, true))
	if got := e.lastProposal(t); got.Result != domain.ResultFailed || got.ErrorCode != "SLOT_TAKEN" ||
		!strings.Contains(e.lastSent(t).Text, "se acaba de ocupar") {
		t.Fatalf("slot taken: %+v %q", got, e.lastSent(t).Text)
	}

	p = propose("wa-3")
	e.booking.Errs = []error{errors.New("connection reset")}
	e.say(t, "wa-4", customer, domain.KindButton, domain.ProposalButtonID(p.ID, true))
	if got := e.lastProposal(t); !got.UsedAt.IsZero() || !strings.Contains(e.lastSent(t).Text, "problema técnico") {
		t.Fatalf("technical: %+v %q", got, e.lastSent(t).Text)
	}
	e.say(t, "wa-5", customer, domain.KindButton, domain.ProposalButtonID(p.ID, true))
	if got := e.lastProposal(t); got.Result != domain.ResultAccepted {
		t.Fatalf("second press: %+v", got)
	}

	// Busy agenda: the turn fails with ErrBusy (River snoozes it) and nothing is stored.
	p = propose("wa-6")
	e.booking.Errs = []error{application.ErrBusy}
	ctx := context.Background()
	if err := e.svc.ReceiveMessage(ctx, domain.Inbound{Instance: domain.InstanceName(e.biz), WAMessageID: "wa-7", From: customer,
		Kind: domain.KindButton, Text: domain.ProposalButtonID(p.ID, true)}); err != nil {
		t.Fatal(err)
	}
	conv := e.conversation(t)
	if err := e.svc.ProcessConversation(ctx, e.biz, conv.ID); !errors.Is(err, application.ErrBusy) {
		t.Fatalf("busy: %v", err)
	}
	if got := e.lastProposal(t); !got.UsedAt.IsZero() {
		t.Fatalf("busy stored: %+v", got)
	}
	e.store.TakeJobs()
	if err := e.svc.ProcessConversation(ctx, e.biz, conv.ID); err != nil { // the retry
		t.Fatal(err)
	}
	if got := e.lastProposal(t); got.Result != domain.ResultAccepted {
		t.Fatalf("after the retry: %+v", got)
	}
}

// A proposal of a turn whose answer the team took over, or that handed off, is not stored.
func TestNoProposalWhenHandedOff(t *testing.T) {
	e := newAIEnv(t, nil)
	e.model.Script = []assistanttest.Step{
		{Calls: []assistanttest.ToolCall{
			{Name: application.ToolProposeBooking, Input: e.bookInput(`,"nombre_cliente":"Laura Gómez"`)},
			{Name: application.ToolHandOff, Input: `{"motivo":"pidió una persona"}`},
		}},
		{Text: "Te paso con el equipo."},
	}
	e.say(t, "wa-1", customer, domain.KindText, "agéndame y quiero hablar con alguien")
	if ps := e.store.ProposalsOf(e.conversation(t).ID); len(ps) != 0 {
		t.Fatalf("proposals: %+v", ps)
	}
	for _, s := range e.gw.Messages() {
		if len(s.Buttons) > 0 {
			t.Fatalf("buttons sent: %+v", s)
		}
	}
}
