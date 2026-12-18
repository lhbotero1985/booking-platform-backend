package application_test

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/lhbotero1985/booking-platform-backend/internal/modules/assistant/application"
	"github.com/lhbotero1985/booking-platform-backend/internal/modules/assistant/application/assistanttest"
	"github.com/lhbotero1985/booking-platform-backend/internal/modules/assistant/domain"
	identity "github.com/lhbotero1985/booking-platform-backend/internal/modules/identity/contract"
	"github.com/lhbotero1985/booking-platform-backend/internal/platform/clock"
)

type aiEnv struct {
	*env
	model         *assistanttest.Model
	know          *assistanttest.Knowledge
	booking       *assistanttest.Booking
	voice         *assistanttest.Transcriber
	svcID, p1, p2 uuid.UUID
	loc           *time.Location
	month         time.Time
}

// newAIEnv is newEnv with a scripted model and a business with one service (two professionals).
// Now: 2026-12-17 10:00 in Bogotá (UTC-5).
func newAIEnv(t *testing.T, mut func(*application.Config)) *aiEnv {
	t.Helper()
	loc, err := time.LoadLocation("America/Bogota")
	if err != nil {
		t.Fatal(err)
	}
	e := &aiEnv{
		env: &env{
			store: assistanttest.NewStore(), gw: assistanttest.NewGateway(),
			clock: clock.NewFixed(time.Date(2026, 12, 17, 15, 0, 0, 0, time.UTC)),
			biz:   uuid.Must(uuid.NewV7()), other: uuid.Must(uuid.NewV7()),
			owner: identity.Principal{UserID: uuid.Must(uuid.NewV7())}, notifier: &assistanttest.Notifier{},
		},
		model: &assistanttest.Model{Usage: application.ModelUsage{InputTokens: 1000, OutputTokens: 100, CacheReadTokens: 800}},
		know:  assistanttest.NewKnowledge(), booking: &assistanttest.Booking{}, voice: assistanttest.NewTranscriber(),
		svcID: uuid.Must(uuid.NewV7()), p1: uuid.Must(uuid.NewV7()), p2: uuid.Must(uuid.NewV7()),
		loc: loc, month: time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC),
	}
	e.know.Profiles[e.biz] = application.BusinessProfile{
		Name: "Barbería Don Pepe", Slug: "don-pepe", Address: "Calle 1 # 2-3", Currency: "COP", Location: loc,
		MinLeadMinutes: 60, MaxAdvanceDays: 30, CancellationCutoffHours: 4, RescheduleCutoffHours: 4,
	}
	e.know.Catalogs[e.biz] = application.Catalog{
		Services: []application.CatalogService{{
			ID: e.svcID, Name: "Corte clásico", Category: "Cortes", DurationMinutes: 30, PriceMinor: 2500000,
			ListPriceMinor: 2500000, Currency: "COP", ProfessionalIDs: []uuid.UUID{e.p1, e.p2},
		}},
		Professionals: []application.CatalogProfessional{{ID: e.p1, Name: "Ana"}, {ID: e.p2, Name: "Beto"}},
	}
	at := func(day, h, m int) time.Time { return time.Date(2026, 12, day, h, m, 0, 0, loc).UTC() }
	e.know.Slots[assistanttest.SlotKey(e.biz, e.svcID, e.p1, "2026-12-18")] = []time.Time{at(18, 14, 0), at(18, 16, 0)}
	e.know.Slots[assistanttest.SlotKey(e.biz, e.svcID, e.p2, "2026-12-18")] = []time.Time{at(18, 9, 0), at(18, 15, 0)}
	e.know.Slots[assistanttest.SlotKey(e.biz, e.svcID, e.p2, "2026-12-19")] = []time.Time{at(19, 13, 0)}
	e.know.Window[e.biz] = "2026-12-20"
	cfg := application.Config{Enabled: true, MaxInstances: 5, PublicAppURL: "https://app.example.test"}
	if mut != nil {
		mut(&cfg)
	}
	e.svc = application.NewService(application.Deps{
		Store: e.store, Gateway: e.gw, Clock: e.clock, Config: cfg, Model: e.model, Knowledge: e.know, Booking: e.booking,
		Notifier: e.notifier, Team: assistanttest.Team{e.biz: {e.owner.UserID: "Ana Dueña"}}, Transcriber: e.voice,
		Businesses: assistanttest.Businesses{e.biz: {Name: "Barbería Don Pepe", Slug: "don-pepe", Open: true}},
		Authz:      roles{e.owner.UserID: {e.biz: identity.RoleOwner}},
	})
	e.connect(t, e.biz)
	return e
}

func (e *aiEnv) conversation(t *testing.T) domain.Conversation {
	t.Helper()
	for _, c := range e.store.Conversations {
		if c.BusinessID == e.biz && c.CustomerPhone == customer {
			return c
		}
	}
	t.Fatal("no conversation")
	return domain.Conversation{}
}

func TestChatIsAnsweredByTheModel(t *testing.T) {
	e := newAIEnv(t, nil)
	e.model.Script = []assistanttest.Step{{Text: "¡Hola! Un corte clásico cuesta $25.000."}}
	e.receive(t, e.biz, "wa-1", customer, domain.KindText, "hola, qué precio tiene un corte?")
	sent := e.gw.Messages()
	if len(sent) != 2 || !strings.Contains(sent[0].Text, domain.PrivacyEmail) || sent[1].Text != "¡Hola! Un corte clásico cuesta $25.000." {
		t.Fatalf("sent: %+v", sent)
	}
	turn := e.model.LastTurn()
	for _, want := range []string{"Barbería Don Pepe", "Corte clásico", e.svcID.String(), "Ana", e.p2.String(), "https://app.example.test/don-pepe"} {
		if !strings.Contains(turn.Context, want) {
			t.Fatalf("context lacks %q:\n%s", want, turn.Context)
		}
	}
	if len(turn.History) != 1 || !turn.History[0].FromCustomer || !strings.Contains(turn.History[0].Text, "qué precio tiene") ||
		!strings.Contains(turn.History[0].Text, "17 de diciembre") {
		t.Fatalf("history: %+v", turn.History)
	}
	if len(turn.Tools) != 5 || turn.Instructions == "" {
		t.Fatalf("tools %d, instructions %d", len(turn.Tools), len(turn.Instructions))
	}
	if c := e.conversation(t); !c.BusyUntil.IsZero() || c.Status != domain.ConversationBot {
		t.Fatalf("conversation after the turn: %+v", c)
	}
	u := e.store.UsageOf(e.biz, e.month)
	if u.Replies != 1 || u.Failures != 0 || u.Tokens.InputTokens != 1000 || u.Tokens.CacheReadTokens != 800 {
		t.Fatalf("usage: %+v", u)
	}
	// Second turn: the history alternates (the notice is not in it) and ends with the customer.
	e.model.Script = []assistanttest.Step{{Text: "Con gusto."}}
	e.receive(t, e.biz, "wa-2", customer, domain.KindText, "gracias")
	h := e.model.LastTurn().History
	if len(h) != 3 || h[1].FromCustomer || h[1].Text != "¡Hola! Un corte clásico cuesta $25.000." || !h[2].FromCustomer {
		t.Fatalf("history: %+v", h)
	}
	if u := e.store.UsageOf(e.biz, e.month); u.Replies != 2 || u.Tokens.InputTokens != 2000 {
		t.Fatalf("usage: %+v", u)
	}
}

func TestButtonsStayDeterministicWithAI(t *testing.T) {
	e := newAIEnv(t, nil)
	e.receive(t, e.biz, "wa-1", customer, domain.KindText, "menu")
	e.receive(t, e.biz, "wa-2", customer, domain.KindButton, domain.ButtonServices)
	if len(e.model.Turns) != 0 {
		t.Fatalf("the model was asked %d times", len(e.model.Turns))
	}
	sent := e.gw.Messages()
	if len(sent) != 3 || len(sent[1].Buttons) != 3 || !strings.Contains(sent[2].Text, "don-pepe") {
		t.Fatalf("sent: %+v", sent)
	}
}

func TestSearchSlotsTool(t *testing.T) {
	e := newAIEnv(t, nil)
	call := func(in string) assistanttest.ToolCall {
		return assistanttest.ToolCall{Name: application.ToolSearchSlots, Input: in}
	}
	e.model.Script = []assistanttest.Step{
		{Calls: []assistanttest.ToolCall{
			call(`{"servicio_id":"` + e.svcID.String() + `"}`),
			call(`{"servicio_id":"` + e.svcID.String() + `","franja":"tarde","hora_maxima":"15:30"}`),
			call(`{"servicio_id":"` + e.svcID.String() + `","profesional_id":"` + e.p1.String() + `"}`),
			call(`{"servicio_id":"` + uuid.NewString() + `"}`),
			call(`{"servicio_id":"` + e.svcID.String() + `","profesional_id":"` + uuid.NewString() + `"}`),
			call(`{"servicio_id":"` + e.svcID.String() + `","franja":"madrugada"}`),
			call(`{"servicio_id":"` + e.svcID.String() + `","desde":"2026-12-21","hasta":"2026-12-24"}`),
			{Name: "borrar_todo", Input: `{}`},
		}},
		{Text: "Tengo estos horarios…"},
	}
	e.receive(t, e.biz, "wa-1", customer, domain.KindText, "quiero un corte mañana")
	res := e.model.Results
	if len(res) != 8 {
		t.Fatalf("results: %d", len(res))
	}
	type slot struct{ Fecha, Dia, Hora, Profesional string }
	slots := func(i int) []slot {
		t.Helper()
		if res[i].IsError {
			t.Fatalf("result %d is an error: %s", i, res[i].Result)
		}
		var out struct{ Horarios []slot }
		if err := json.Unmarshal([]byte(res[i].Result), &out); err != nil {
			t.Fatal(err)
		}
		return out.Horarios
	}
	all := slots(0) // both professionals, in order of time
	got := make([]string, 0, len(all))
	for _, s := range all {
		got = append(got, s.Fecha+" "+s.Hora+" "+s.Profesional)
	}
	want := "2026-12-18 09:00 Beto|2026-12-18 14:00 Ana|2026-12-18 15:00 Beto|2026-12-18 16:00 Ana|2026-12-19 13:00 Beto"
	if strings.Join(got, "|") != want || all[0].Dia != "viernes" {
		t.Fatalf("slots:\n%s\nwant\n%s", strings.Join(got, "|"), want)
	}
	if s := slots(1); len(s) != 3 || s[0].Hora != "14:00" || s[2].Hora != "13:00" { // 12:00–15:30 only
		t.Fatalf("afternoon until 15:30: %+v", s)
	}
	if s := slots(2); len(s) != 2 || s[0].Profesional != "Ana" || s[1].Profesional != "Ana" {
		t.Fatalf("only Ana: %+v", s)
	}
	for i, frag := range map[int]string{3: "servicio no existe", 4: "no hace este servicio", 5: "franja inválida", 7: "desconocida"} {
		if !res[i].IsError || !strings.Contains(res[i].Result, frag) {
			t.Fatalf("result %d: %+v", i, res[i])
		}
	}
	if s := slots(6); len(s) != 0 || !strings.Contains(res[6].Result, "nota") { // after the booking window
		t.Fatalf("outside the window: %s", res[6].Result)
	}
	if u := e.store.UsageOf(e.biz, e.month); u.ToolCalls != 8 || u.Replies != 1 {
		t.Fatalf("usage: %+v", u)
	}
	if last := e.gw.Messages(); last[len(last)-1].Text != "Tengo estos horarios…" {
		t.Fatalf("answer: %+v", last[len(last)-1])
	}
}

func TestHandOffTool(t *testing.T) {
	e := newAIEnv(t, nil)
	e.model.Script = []assistanttest.Step{
		{Calls: []assistanttest.ToolCall{{Name: application.ToolHandOff, Input: `{"motivo":"queja"}`}}},
		{Text: "Te comunico con el equipo; escribe INICIAR para volver conmigo."},
	}
	e.receive(t, e.biz, "wa-1", customer, domain.KindText, "tengo una queja")
	if c := e.conversation(t); c.Status != domain.ConversationHuman || c.HandedOffAt.IsZero() {
		t.Fatalf("conversation: %+v", c)
	}
	n := len(e.gw.Messages())
	e.receive(t, e.biz, "wa-2", customer, domain.KindText, "¿hola?")
	if len(e.gw.Messages()) != n || len(e.model.Turns) != 1 {
		t.Fatal("the assistant answered a conversation of the team")
	}
}

func TestModelFailureFallsBackToTheMenu(t *testing.T) {
	for name, step := range map[string]assistanttest.Step{
		"error":   {Err: application.ErrModelUnavailable},
		"refusal": {Refused: true},
	} {
		t.Run(name, func(t *testing.T) {
			e := newAIEnv(t, nil)
			e.model.Script = []assistanttest.Step{step}
			e.receive(t, e.biz, "wa-1", customer, domain.KindText, "hola")
			sent := e.gw.Messages()
			if len(sent) != 2 || len(sent[1].Buttons) != 3 {
				t.Fatalf("sent: %+v", sent)
			}
			if c := e.conversation(t); !c.BusyUntil.IsZero() {
				t.Fatalf("still busy: %+v", c)
			}
			if u := e.store.UsageOf(e.biz, e.month); u.Failures != 1 || u.Replies != 0 {
				t.Fatalf("usage: %+v", u)
			}
		})
	}
	// Without the business's data the model is not asked.
	e := newAIEnv(t, nil)
	e.know.Err = errors.New("db down")
	e.receive(t, e.biz, "wa-1", customer, domain.KindText, "hola")
	if len(e.model.Turns) != 0 || len(e.gw.Messages()) != 2 {
		t.Fatalf("turns %d, sent %d", len(e.model.Turns), len(e.gw.Messages()))
	}
}

func TestBusyConversationWaits(t *testing.T) {
	e := newAIEnv(t, nil)
	e.model.Script = []assistanttest.Step{{Text: "Hola"}}
	e.receive(t, e.biz, "wa-1", customer, domain.KindText, "hola")
	conv := e.conversation(t)
	conv.BusyUntil = e.clock.Now().Add(time.Minute)
	e.store.Conversations[conv.ID] = conv
	ctx := context.Background()
	if err := e.svc.ReceiveMessage(ctx, domain.Inbound{Instance: domain.InstanceName(e.biz), WAMessageID: "wa-2", From: customer, Kind: domain.KindText, Text: "otra"}); err != nil {
		t.Fatal(err)
	}
	e.store.TakeJobs()
	if err := e.svc.ProcessConversation(ctx, e.biz, conv.ID); !errors.Is(err, application.ErrBusy) {
		t.Fatalf("busy turn: %v", err)
	}
	// The message waits for the next try; once the lease is over it is answered.
	e.clock.Advance(2 * time.Minute)
	if err := e.svc.ProcessConversation(ctx, e.biz, conv.ID); err != nil {
		t.Fatal(err)
	}
	if len(e.model.Turns) != 2 {
		t.Fatalf("turns: %d", len(e.model.Turns))
	}
}

func TestTeamTakesOverWhileTheModelAnswers(t *testing.T) {
	e := newAIEnv(t, nil)
	e.model.Script = []assistanttest.Step{{Text: "respuesta tardía"}}
	e.model.Before = func() {
		_ = e.store.WithinTx(context.Background(), func(tx application.Tx) error {
			c := e.conversation(t)
			c.Status = domain.ConversationHuman
			return tx.SaveConversation(context.Background(), c)
		})
	}
	e.receive(t, e.biz, "wa-1", customer, domain.KindText, "hola")
	for _, m := range e.gw.Messages() {
		if m.Text == "respuesta tardía" {
			t.Fatal("the model answered a conversation of the team")
		}
	}
	if c := e.conversation(t); !c.BusyUntil.IsZero() {
		t.Fatalf("still busy: %+v", c)
	}
}

func TestHourlyCap(t *testing.T) {
	e := newAIEnv(t, func(c *application.Config) { c.MaxMessagesPerHour = 2 })
	e.model.Script = []assistanttest.Step{{Text: "ok"}}
	for i, text := range []string{"uno", "dos", "tres"} {
		e.receive(t, e.biz, "wa-"+text, customer, domain.KindText, text)
		e.clock.Advance(time.Minute)
		if want := min(i+1, 2); len(e.model.Turns) != want {
			t.Fatalf("after %q: %d turns", text, len(e.model.Turns))
		}
	}
	e.clock.Advance(time.Hour)
	e.receive(t, e.biz, "wa-cuatro", customer, domain.KindText, "cuatro")
	if len(e.model.Turns) != 3 {
		t.Fatalf("after an hour: %d turns", len(e.model.Turns))
	}
}
