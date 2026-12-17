//go:build integration

package app

import (
	"errors"
	"io"
	"log/slog"
	"strings"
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
	schedpg "github.com/lhbotero1985/booking-platform-backend/internal/modules/scheduling/infrastructure/postgres"
	"github.com/lhbotero1985/booking-platform-backend/internal/platform/clock"
	"github.com/lhbotero1985/booking-platform-backend/internal/platform/jobs"
	"github.com/lhbotero1985/booking-platform-backend/internal/platform/pgtest"
)

// TestAssistantAIOnPostgres (BOT2): the model's turn on the real store and the real modules: the
// knowledge reads the public profile, catalog and availability of the business; the slot tool
// returns the engine's slots; the answer, the usage and the hourly cap use the new queries.
func TestAssistantAIOnPostgres(t *testing.T) {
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
	// Friday 1 March 2030, noon in Bogota.
	clk := clock.NewFixed(time.Date(2030, 3, 1, 17, 0, 0, 0, time.UTC))
	sched := schedapp.NewService(schedapp.Deps{Store: schedpg.NewStore(pool), Authz: identity, Businesses: biz, Catalog: catalog,
		Professionals: profs, Bookable: profs, Customers: identity, Clock: clk})

	ownerID, _ := activeUser(t, pool, "ACTIVE")
	owner := identitycontract.Principal{UserID: ownerID}
	b, err := biz.CreateOwnBusiness(ctx, owner, bizapp.BusinessInput{Types: []string{"barberia"}, Name: "Barbería IA Yumbo",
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
		{Weekday: "TUESDAY", WorkingHours: []profdomain.RangeInput{{Start: "08:00", End: "09:00"}}},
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

	know := AssistantKnowledge{Businesses: biz, Offer: catalog, Scheduling: sched}
	prof, err := know.Profile(ctx, b.ID())
	if err != nil || prof.Name != "Barbería IA Yumbo" || prof.Location.String() != "America/Bogota" || prof.Currency != "COP" {
		t.Fatalf("profile: %+v %v", prof, err)
	}
	cat, err := know.Catalog(ctx, b.ID())
	if err != nil || len(cat.Services) != 1 || cat.Services[0].PriceMinor != 2_500_000 || len(cat.Services[0].ProfessionalIDs) != 1 ||
		len(cat.Professionals) != 1 || cat.Professionals[0].Name != "Juan" {
		t.Fatalf("catalog: %+v %v", cat, err)
	}
	if _, err := know.Catalog(ctx, uuid.Must(uuid.NewV7())); !errors.Is(err, assistantapp.ErrNotFound) {
		t.Fatalf("catalog of an unknown business: %v", err)
	}
	if _, err := know.DaySlots(ctx, b.ID(), svc.ID, juan.ID, "2031-01-07"); !errors.Is(err, assistantapp.ErrOutsideWindow) {
		t.Fatalf("outside the window: %v", err)
	}
	if _, err := know.Customer(ctx, b.ID(), "+573001112233"); !errors.Is(err, assistantapp.ErrNotFound) {
		t.Fatalf("unknown customer: %v", err)
	}

	inserter, err := jobs.NewInsertClient(pool, logger)
	if err != nil {
		t.Fatal(err)
	}
	gw := assistanttest.NewGateway()
	model := &assistanttest.Model{
		Usage: assistantapp.ModelUsage{InputTokens: 900, OutputTokens: 60, CacheReadTokens: 700, CacheWriteTokens: 50},
		Script: []assistanttest.Step{
			{Calls: []assistanttest.ToolCall{{Name: assistantapp.ToolSearchSlots, Input: `{"servicio_id":"` + svc.ID.String() + `","desde":"2030-03-05"}`}}},
			{Text: "El martes 5 tengo 8:00, 8:10…"},
		},
	}
	asvc := assistantapp.NewService(assistantapp.Deps{
		Store: assistantpg.NewStore(pool, inserter), Gateway: gw, Businesses: assistantBusinesses{biz}, Authz: identity,
		Clock: clk, Logger: logger, Model: model, Knowledge: know, Booking: AssistantBooking{Scheduling: sched},
		Config: assistantapp.Config{Enabled: true, MaxInstances: 5, PublicAppURL: "https://app.example.test", MaxMessagesPerHour: 2},
	})
	if _, err := asvc.Link(ctx, owner, b.ID(), assistantapp.LinkInput{AcceptTerms: true, TermsVersion: domain.TermsVersion}); err != nil {
		t.Fatal(err)
	}
	gw.Open(domain.InstanceName(b.ID()), "+573009998877")
	if err := asvc.ReceiveConnection(ctx, assistantapp.ConnectionEvent{Instance: domain.InstanceName(b.ID()), State: domain.GatewayOpen}); err != nil {
		t.Fatal(err)
	}
	const phone = "+573001112233"
	turn := func(id, text string) {
		t.Helper()
		if err := asvc.ReceiveMessage(ctx, domain.Inbound{Instance: domain.InstanceName(b.ID()), WAMessageID: id, From: phone, Kind: domain.KindText, Text: text}); err != nil {
			t.Fatal(err)
		}
		var conv uuid.UUID
		if err := pool.QueryRow(ctx, `SELECT id FROM assistant_conversations WHERE business_id = $1 AND customer_phone = $2`, b.ID(), phone).Scan(&conv); err != nil {
			t.Fatal(err)
		}
		if err := asvc.ProcessConversation(ctx, b.ID(), conv); err != nil {
			t.Fatal(err)
		}
		if err := asvc.SendPending(ctx, b.ID(), conv); err != nil {
			t.Fatal(err)
		}
		clk.Advance(time.Minute)
	}
	turn("WA-1", "¿tienes cupo el martes?")
	if len(model.Results) != 1 || model.Results[0].IsError || !strings.Contains(model.Results[0].Result, `"hora":"08:00"`) ||
		!strings.Contains(model.Results[0].Result, `"profesional":"Juan"`) || !strings.Contains(model.Results[0].Result, `"dia":"martes"`) {
		t.Fatalf("slot tool: %+v", model.Results)
	}
	sent := gw.Messages()
	if len(sent) != 2 || sent[1].Text != "El martes 5 tengo 8:00, 8:10…" {
		t.Fatalf("sent: %+v", sent)
	}
	if n := count(t, pool, `SELECT count(*) FROM assistant_conversations WHERE business_id = $1 AND busy_until IS NULL`, b.ID()); n != 1 {
		t.Fatalf("conversation still busy")
	}
	if n := count(t, pool, `SELECT count(*) FROM assistant_usage WHERE business_id = $1 AND month = '2030-03-01'
		AND replies = 1 AND failures = 0 AND tool_calls = 1 AND input_tokens = 900 AND cache_read_tokens = 700`, b.ID()); n != 1 {
		t.Fatalf("usage row")
	}

	// Second turn: the history comes back in order (oldest first, without the notice).
	model.Script = []assistanttest.Step{{Text: "¡Listo!"}}
	turn("WA-2", "gracias")
	h := model.LastTurn().History
	if len(h) != 3 || !strings.HasPrefix(h[0].Text, "¿tienes cupo") || h[1].Text != "El martes 5 tengo 8:00, 8:10…" || !strings.HasPrefix(h[2].Text, "gracias") {
		t.Fatalf("history: %+v", h)
	}
	if n := count(t, pool, `SELECT count(*) FROM assistant_usage WHERE business_id = $1 AND replies = 2 AND input_tokens = 1800`, b.ID()); n != 1 {
		t.Fatalf("usage not added up")
	}
	// Third message in the hour: over the cap (2), the model is not asked.
	turn("WA-3", "otra cosa")
	if len(model.Turns) != 2 {
		t.Fatalf("model turns = %d", len(model.Turns))
	}
}
