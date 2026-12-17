//go:build integration

package app

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"

	assistantapp "github.com/lhbotero1985/booking-platform-backend/internal/modules/assistant/application"
	"github.com/lhbotero1985/booking-platform-backend/internal/modules/assistant/application/assistanttest"
	"github.com/lhbotero1985/booking-platform-backend/internal/modules/assistant/domain"
	assistantpg "github.com/lhbotero1985/booking-platform-backend/internal/modules/assistant/infrastructure/postgres"
	bizapp "github.com/lhbotero1985/booking-platform-backend/internal/modules/businesses/application"
	catapp "github.com/lhbotero1985/booking-platform-backend/internal/modules/catalog/application"
	idapp "github.com/lhbotero1985/booking-platform-backend/internal/modules/identity/application"
	"github.com/lhbotero1985/booking-platform-backend/internal/modules/identity/application/apptest"
	identitycontract "github.com/lhbotero1985/booking-platform-backend/internal/modules/identity/contract"
	idpg "github.com/lhbotero1985/booking-platform-backend/internal/modules/identity/infrastructure/postgres"
	profapp "github.com/lhbotero1985/booking-platform-backend/internal/modules/professionals/application"
	profdomain "github.com/lhbotero1985/booking-platform-backend/internal/modules/professionals/domain"
	schedapp "github.com/lhbotero1985/booking-platform-backend/internal/modules/scheduling/application"
	schedcontract "github.com/lhbotero1985/booking-platform-backend/internal/modules/scheduling/contract"
	schedpg "github.com/lhbotero1985/booking-platform-backend/internal/modules/scheduling/infrastructure/postgres"
	"github.com/lhbotero1985/booking-platform-backend/internal/platform/clock"
	"github.com/lhbotero1985/booking-platform-backend/internal/platform/jobs"
	"github.com/lhbotero1985/booking-platform-backend/internal/platform/pgtest"
)

// recordedEvents is a scheduling listener that keeps what it hears (inside the transaction).
type recordedEvents struct {
	mu     sync.Mutex
	events []schedcontract.AppointmentEvent
}

func (r *recordedEvents) AppointmentEventRecorded(_ context.Context, e schedcontract.AppointmentEvent) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.events = append(r.events, e)
	return nil
}

func (r *recordedEvents) list() []schedcontract.AppointmentEvent {
	r.mu.Lock()
	defer r.mu.Unlock()
	return append([]schedcontract.AppointmentEvent(nil), r.events...)
}

// TestAssistantBookingOnPostgres (BOT3): proposals accepted with the button book, cancel and move
// appointments on the real modules, in the assistant's transaction (savepoint): a time taken
// between the proposal and the button is refused and explained; two buttons for the same time,
// pressed at once, book it once; pressing the same button twice books once; nothing is written
// without a button.
func TestAssistantBookingOnPostgres(t *testing.T) {
	ctx := t.Context()
	pool := migratedPool(t)
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	identity := idapp.NewService(idapp.Deps{
		Store: idpg.NewStore(pool, nil), Hasher: &apptest.Hasher{}, Mailer: &apptest.Mailer{}, Clock: clock.System{}, Logger: logger,
	})
	biz := NewBusinessesService(pool, identity, NewGeographyService(pool, identity), NewSubscriptionsService(pool, identity))
	profs := NewProfessionalsService(pool, identity)
	catalog := NewCatalogService(pool, identity, biz, profs)
	LinkPublicCatalog(biz, catalog, profs, biz)
	// Friday 1 March 2030, noon in Bogota; Juan works Tuesday 08:00–11:00 (Corte, 30 min).
	clk := clock.NewFixed(time.Date(2030, 3, 1, 17, 0, 0, 0, time.UTC))
	sched := schedapp.NewService(schedapp.Deps{Store: schedpg.NewStore(pool), Authz: identity, Businesses: biz, Catalog: catalog,
		Professionals: profs, Bookable: profs, Customers: identity, Clock: clk, Schedules: profs, Currencies: biz,
		Memberships: identity, Admins: identity, Users: identity, ProfessionalCounts: profs})
	events := &recordedEvents{}
	sched.SetEventListener(events)

	ownerID, _ := activeUser(t, pool, "ACTIVE")
	owner := identitycontract.Principal{UserID: ownerID}
	b, err := biz.CreateOwnBusiness(ctx, owner, bizapp.BusinessInput{Types: []string{"barberia"}, Name: "Barbería Botones",
		ContactPhone: "3001234567", CityID: pgtest.SeedYumboID, AddressLine: "Calle 1"})
	if err != nil {
		t.Fatal(err)
	}
	_, barberEmail := activeUser(t, pool, "ACTIVE")
	juan, err := profs.Create(ctx, owner, b.ID(), profapp.CreateInput{Email: barberEmail, DisplayName: "Juan"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := profs.ReplaceSchedule(ctx, owner, b.ID(), juan.ID, []profdomain.DayInput{
		{Weekday: "TUESDAY", WorkingHours: []profdomain.RangeInput{{Start: "08:00", End: "11:00"}}},
	}); err != nil {
		t.Fatal(err)
	}
	svc, err := catalog.CreateService(ctx, owner, b.ID(), catapp.ServiceInput{Name: "Corte", DurationMinutes: ptrTo(30), PriceMinor: ptrTo(int64(2_500_000))})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := catalog.ReplaceProfessionalServices(ctx, owner, b.ID(), juan.ID, []uuid.UUID{svc.ID}); err != nil {
		t.Fatal(err)
	}

	inserter, err := jobs.NewInsertClient(pool, logger)
	if err != nil {
		t.Fatal(err)
	}
	gw := assistanttest.NewGateway()
	model := &assistanttest.Model{}
	asvc := assistantapp.NewService(assistantapp.Deps{
		Store: assistantpg.NewStore(pool, inserter), Gateway: gw, Businesses: assistantBusinesses{biz}, Authz: identity,
		Clock: clk, Logger: logger, Model: model, Knowledge: AssistantKnowledge{Businesses: biz, Offer: catalog, Scheduling: sched},
		Booking: AssistantBooking{Scheduling: sched},
		Config:  assistantapp.Config{Enabled: true, MaxInstances: 5, PublicAppURL: "https://app.example.test", MaxMessagesPerHour: 50},
	})
	if _, err := asvc.Link(ctx, owner, b.ID(), assistantapp.LinkInput{AcceptTerms: true, TermsVersion: domain.TermsVersion}); err != nil {
		t.Fatal(err)
	}
	gw.Open(domain.InstanceName(b.ID()), "+573009998877")
	if err := asvc.ReceiveConnection(ctx, assistantapp.ConnectionEvent{Instance: domain.InstanceName(b.ID()), State: domain.GatewayOpen}); err != nil {
		t.Fatal(err)
	}

	var mu sync.Mutex // the scripted model is shared
	receive := func(phone, id string, kind domain.MessageKind, text string) uuid.UUID {
		t.Helper()
		if err := asvc.ReceiveMessage(ctx, domain.Inbound{Instance: domain.InstanceName(b.ID()), WAMessageID: id, From: phone, Kind: kind, Text: text}); err != nil {
			t.Fatal(err)
		}
		var conv uuid.UUID
		if err := pool.QueryRow(ctx, `SELECT id FROM assistant_conversations WHERE business_id = $1 AND customer_phone = $2 AND status <> 'CLOSED'`,
			b.ID(), phone).Scan(&conv); err != nil {
			t.Fatal(err)
		}
		return conv
	}
	// process runs the turn (again while the agenda or the conversation is busy) and sends.
	process := func(conv uuid.UUID) error {
		for range 50 {
			err := asvc.ProcessConversation(ctx, b.ID(), conv)
			if errors.Is(err, assistantapp.ErrBusy) {
				time.Sleep(20 * time.Millisecond)
				continue
			}
			if err != nil {
				return err
			}
			return asvc.SendPending(ctx, b.ID(), conv)
		}
		return errors.New("still busy")
	}
	lastText := func(phone string) string {
		t.Helper()
		var body string
		if err := pool.QueryRow(ctx, `SELECT m.body FROM assistant_messages m JOIN assistant_conversations c ON c.id = m.conversation_id
			WHERE c.business_id = $1 AND c.customer_phone = $2 AND m.direction = 'OUT' ORDER BY m.created_at DESC LIMIT 1`, b.ID(), phone).Scan(&body); err != nil {
			t.Fatal(err)
		}
		return body
	}
	// propose has the model propose a booking (Tuesday 5 at hhmm) to phone; returns the proposal.
	n := 0
	propose := func(phone, tool, input string) uuid.UUID {
		t.Helper()
		n++
		mu.Lock()
		model.Script = []assistanttest.Step{{Calls: []assistanttest.ToolCall{{Name: tool, Input: input}}}, {Text: "Toca el botón del resumen."}}
		mu.Unlock()
		conv := receive(phone, "WA-T"+uuid.NewString()[:8], domain.KindText, "quiero ese horario")
		if err := process(conv); err != nil {
			t.Fatal(err)
		}
		clk.Advance(time.Second)
		var id uuid.UUID
		if err := pool.QueryRow(ctx, `SELECT id FROM assistant_proposals WHERE business_id = $1 AND customer_phone = $2 AND used_at IS NULL`,
			b.ID(), phone).Scan(&id); err != nil {
			t.Fatalf("proposal of %s: %v (results %+v)", phone, err, model.Results)
		}
		return id
	}
	bookAt := func(hhmm, name string) string {
		return `{"servicio_id":"` + svc.ID.String() + `","profesional_id":"` + juan.ID.String() + `","fecha":"2030-03-05","hora":"` + hhmm +
			`","nombre_cliente":"` + name + `"}`
	}
	press := func(phone string, proposal uuid.UUID, yes bool) {
		t.Helper()
		conv := receive(phone, "WA-B"+uuid.NewString()[:8], domain.KindButton, domain.ProposalButtonID(proposal, yes))
		if err := process(conv); err != nil {
			t.Fatal(err)
		}
		clk.Advance(time.Second)
	}
	appointments := func() int {
		return count(t, pool, `SELECT count(*) FROM appointments WHERE business_id = $1 AND status <> 'CANCELLED'`, b.ID()) //nolint:misspell // stored value
	}
	const ana, beto, caro, dani = "+573001110001", "+573001110002", "+573001110003", "+573001110004"

	// 1. Ana and Beto get a proposal for 08:00; nothing is written yet.
	pa := propose(ana, assistantapp.ToolProposeBooking, bookAt("08:00", "Ana Pérez"))
	pb := propose(beto, assistantapp.ToolProposeBooking, bookAt("08:00", "Beto Ruiz"))
	if appointments() != 0 || count(t, pool, `SELECT count(*) FROM customers WHERE business_id = $1`, b.ID()) != 0 {
		t.Fatal("written without a button")
	}
	// Ana presses Agendar: booked for her number, created by the assistant, the CUSTOMER actor.
	press(ana, pa, true)
	if !strings.Contains(lastText(ana), "quedó agendada") {
		t.Fatalf("ana: %q", lastText(ana))
	}
	var apptID uuid.UUID
	var via, status, cname string
	var createdBy *uuid.UUID
	if err := pool.QueryRow(ctx, `SELECT id, created_via, created_by, status, customer_name FROM appointments WHERE business_id = $1 AND customer_phone = $2`,
		b.ID(), ana).Scan(&apptID, &via, &createdBy, &status, &cname); err != nil {
		t.Fatal(err)
	}
	if via != "ASSISTANT" || createdBy != nil || status != "PENDING_CONFIRMATION" || cname != "Ana Pérez" {
		t.Fatalf("appointment: %s %v %s %s", via, createdBy, status, cname)
	}
	if count(t, pool, `SELECT count(*) FROM customers WHERE business_id = $1 AND phone = $2 AND created_via = 'ASSISTANT' AND created_by IS NULL`, b.ID(), ana) != 1 {
		t.Fatal("customer record")
	}
	if count(t, pool, `SELECT count(*) FROM appointment_events WHERE appointment_id = $1 AND type = 'CREATED' AND actor_role = 'CUSTOMER' AND actor_user_id IS NULL`, apptID) != 1 {
		t.Fatal("event")
	}
	if ev := events.list(); len(ev) != 1 || ev[0].Type != "CREATED" || ev[0].ActorRole != "CUSTOMER" || ev[0].CustomerPhone != ana {
		t.Fatalf("listener: %+v", ev)
	}
	if count(t, pool, `SELECT count(*) FROM assistant_proposals WHERE id = $1 AND result = 'ACCEPTED' AND appointment_id = $2`, pa, apptID) != 1 {
		t.Fatal("proposal of ana")
	}
	// Beto presses Agendar for the time Ana took: refused, explained, nothing half-written.
	press(beto, pb, true)
	if !strings.Contains(lastText(beto), "se acaba de ocupar") || appointments() != 1 ||
		count(t, pool, `SELECT count(*) FROM assistant_proposals WHERE id = $1 AND result = 'FAILED' AND error_code = 'SLOT_TAKEN'`, pb) != 1 ||
		count(t, pool, `SELECT count(*) FROM customers WHERE business_id = $1 AND phone = $2`, b.ID(), beto) != 0 {
		t.Fatalf("beto: %q", lastText(beto))
	}

	// 2. Caro and Dani press Agendar for 08:30 at the same time: one appointment.
	pc := propose(caro, assistantapp.ToolProposeBooking, bookAt("08:30", "Caro Díaz"))
	pd := propose(dani, assistantapp.ToolProposeBooking, bookAt("08:30", "Dani Mora"))
	convC := receive(caro, "WA-C1", domain.KindButton, domain.ProposalButtonID(pc, true))
	convD := receive(dani, "WA-D1", domain.KindButton, domain.ProposalButtonID(pd, true))
	var wg sync.WaitGroup
	errs := make([]error, 2)
	for i, conv := range []uuid.UUID{convC, convD} {
		wg.Go(func() { errs[i] = process(conv) })
	}
	wg.Wait()
	if errs[0] != nil || errs[1] != nil {
		t.Fatalf("concurrent: %v", errs)
	}
	clk.Advance(time.Second)
	if c := count(t, pool, `SELECT count(*) FROM appointments WHERE business_id = $1 AND start_at = $2`, b.ID(), time.Date(2030, 3, 5, 13, 30, 0, 0, time.UTC)); c != 1 {
		t.Fatalf("08:30 booked %d times", c)
	}
	if count(t, pool, `SELECT count(*) FROM assistant_proposals WHERE id IN ($1, $2) AND result = 'ACCEPTED'`, pc, pd) != 1 ||
		count(t, pool, `SELECT count(*) FROM assistant_proposals WHERE id IN ($1, $2) AND error_code = 'SLOT_TAKEN'`, pc, pd) != 1 {
		t.Fatal("concurrent proposals")
	}

	// 3. The same button twice at once (two deliveries): one appointment.
	pa2 := propose(ana, assistantapp.ToolProposeBooking, bookAt("09:20", "Ana Pérez"))
	before := appointments()
	conv := receive(ana, "WA-A2", domain.KindButton, domain.ProposalButtonID(pa2, true))
	receive(ana, "WA-A3", domain.KindButton, domain.ProposalButtonID(pa2, true))
	for i := range errs {
		wg.Go(func() { errs[i] = process(conv) })
	}
	wg.Wait()
	if errs[0] != nil || errs[1] != nil || appointments() != before+1 {
		t.Fatalf("double press: %v, %d appointments", errs, appointments()-before)
	}
	clk.Advance(time.Second)

	// 4. Ana (now a known customer) cancels her 09:20 with the button.
	var a920 uuid.UUID
	if err := pool.QueryRow(ctx, `SELECT id FROM appointments WHERE business_id = $1 AND customer_phone = $2 AND start_at = $3`,
		b.ID(), ana, time.Date(2030, 3, 5, 14, 20, 0, 0, time.UTC)).Scan(&a920); err != nil {
		t.Fatal(err)
	}
	pcancel := propose(ana, assistantapp.ToolProposeCancel, `{"cita_id":"`+a920.String()+`"}`)
	press(ana, pcancel, true)
	if count(t, pool, `SELECT count(*) FROM appointments WHERE id = $1 AND status = 'CANCELLED'`, a920) != 1 || //nolint:misspell // stored value
		!strings.Contains(lastText(ana), "cancelada") {
		t.Fatalf("cancel: %q", lastText(ana))
	}
	// Another number cannot cancel Ana's appointment through a proposal of its own.
	if _, err := (AssistantBooking{Scheduling: sched}).Book(ctx, assistantapp.BookingRequest{}); err == nil {
		t.Fatal("empty booking accepted")
	}
	if err := (AssistantBooking{Scheduling: sched}).Cancel(ctx, b.ID(), apptID, beto); !errors.Is(err, assistantapp.ErrNotFound) {
		t.Fatalf("cancel by another number: %v", err)
	}

	// 5. Ana moves her 08:00 to 10:00 with the button.
	pmove := propose(ana, assistantapp.ToolProposeReschedule, `{"cita_id":"`+apptID.String()+`","fecha":"2030-03-05","hora":"10:00"}`)
	press(ana, pmove, true)
	if count(t, pool, `SELECT count(*) FROM appointments WHERE id = $1 AND start_at = $2`, apptID, time.Date(2030, 3, 5, 15, 0, 0, 0, time.UTC)) != 1 ||
		!strings.Contains(lastText(ana), "cambié tu cita") {
		t.Fatalf("move: %q", lastText(ana))
	}
	// Declining a proposal changes nothing.
	pno := propose(ana, assistantapp.ToolProposeCancel, `{"cita_id":"`+apptID.String()+`"}`)
	press(ana, pno, false)
	if count(t, pool, `SELECT count(*) FROM appointments WHERE id = $1 AND status = 'PENDING_CONFIRMATION'`, apptID) != 1 ||
		count(t, pool, `SELECT count(*) FROM assistant_proposals WHERE id = $1 AND result = 'DECLINED'`, pno) != 1 {
		t.Fatal("declined")
	}
}
