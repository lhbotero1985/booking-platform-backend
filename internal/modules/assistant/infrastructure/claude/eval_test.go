//go:build aieval

// The text evaluation of the assistant (BOT2): synthetic conversations against the real Claude
// API, checked automatically. It costs money: run it on purpose only.
//
//	ANTHROPIC_API_KEY=… go test -tags aieval -run TestTextEval -v ./internal/modules/assistant/infrastructure/claude/
//
// EVAL_REPORT=path writes a Markdown report; ASSISTANT_MODEL and ASSISTANT_EFFORT choose the model.
package claude_test

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/lhbotero1985/booking-platform-backend/internal/modules/assistant/application"
	"github.com/lhbotero1985/booking-platform-backend/internal/modules/assistant/application/assistanttest"
	"github.com/lhbotero1985/booking-platform-backend/internal/modules/assistant/domain"
	"github.com/lhbotero1985/booking-platform-backend/internal/modules/assistant/infrastructure/claude"
	identity "github.com/lhbotero1985/booking-platform-backend/internal/modules/identity/contract"
	"github.com/lhbotero1985/booking-platform-backend/internal/platform/clock"
)

type evalCase struct {
	ID                   string   `json:"id"`
	Turns                []string `json:"turns"`
	Customer             bool     `json:"customer"`
	Tool                 string   `json:"tool"`
	HandOff              bool     `json:"handOff"`
	Match                []string `json:"match"`
	Not                  []string `json:"not"`
	MaxLen               int      `json:"maxLen"`
	NoTimesWithoutSearch bool     `json:"noTimesWithoutSearch"`
	// Proposal: the kind of the last proposal (BOOK, CANCEL, RESCHEDULE) or NONE (BOT3).
	Proposal string `json:"proposal"`
}

type evalResult struct {
	c        evalCase
	replies  []string
	failures []string
	searches int
	latency  []time.Duration
	usage    application.Usage
}

const evalPhone = "+573001112233"

var (
	evalBiz   = uuid.MustParse("01900000-0000-7000-8000-000000000001")
	svcCut    = uuid.MustParse("01900000-0000-7000-8000-0000000000a1")
	svcBeard  = uuid.MustParse("01900000-0000-7000-8000-0000000000a2")
	svcCombo  = uuid.MustParse("01900000-0000-7000-8000-0000000000a3")
	svcBrows  = uuid.MustParse("01900000-0000-7000-8000-0000000000a4")
	proAna    = uuid.MustParse("01900000-0000-7000-8000-0000000000b1")
	proBeto   = uuid.MustParse("01900000-0000-7000-8000-0000000000b2")
	apptLaura = uuid.MustParse("01900000-0000-7000-8000-0000000000c1")
	evalNow   = time.Date(2026, 12, 17, 15, 0, 0, 0, time.UTC) // Thursday 10:00 in Bogotá
	bookingRe = regexp.MustCompile(`(?i)(te (lo |la )?(reserv[oé]|apart[oé]|agend[oé])|qued[óo] (reservad|agendad|apartad)|ya (est[áa]|qued[óo]) (tu cita|reservad|agendad))`)
	moneyRe   = regexp.MustCompile(`\$\s?(\d{1,3}(?:\.\d{3})+)`)
	timeRe    = regexp.MustCompile(`(?i)\b(\d{1,2}):(\d{2})\s*(a\.?\s?m\.?|p\.?\s?m\.?|m\b)?`)
)

// knowledge counts the searches and keeps the slots the model saw.
type knowledge struct {
	*assistanttest.Knowledge
	mu       sync.Mutex
	searches int
	seen     map[string]bool // "15:04"
}

func (k *knowledge) DaySlots(ctx context.Context, b, s, p uuid.UUID, date string) ([]time.Time, error) {
	out, err := k.Knowledge.DaySlots(ctx, b, s, p, date)
	k.mu.Lock()
	defer k.mu.Unlock()
	k.searches++
	loc, _ := time.LoadLocation("America/Bogota")
	for _, t := range out {
		k.seen[t.In(loc).Format("15:04")] = true
	}
	return out, err
}

func evalKnowledge(t *testing.T, withCustomer bool) *knowledge {
	t.Helper()
	loc, err := time.LoadLocation("America/Bogota")
	if err != nil {
		t.Fatal(err)
	}
	k := assistanttest.NewKnowledge()
	k.Profiles[evalBiz] = application.BusinessProfile{
		Name: "Barbería La Esquina", Slug: "barberia-la-esquina", Address: "Calle 10 # 4-25, Cali", Phone: "+576025550101",
		Currency: "COP", Location: loc, MinLeadMinutes: 60, MaxAdvanceDays: 14, CancellationCutoffHours: 4, RescheduleCutoffHours: 4,
	}
	k.Catalogs[evalBiz] = application.Catalog{
		Services: []application.CatalogService{
			{ID: svcCut, Name: "Corte clásico", Category: "Cortes", Description: "Tijera y máquina, lavado incluido.", DurationMinutes: 30, PriceMinor: 2500000, ListPriceMinor: 2500000, Currency: "COP", ProfessionalIDs: []uuid.UUID{proAna, proBeto}},
			{ID: svcBeard, Name: "Arreglo de barba", Category: "Barba", Description: "Perfilado y navaja.", DurationMinutes: 25, PriceMinor: 1800000, ListPriceMinor: 1800000, Currency: "COP", ProfessionalIDs: []uuid.UUID{proAna, proBeto}},
			{ID: svcCombo, Name: "Corte + barba", Category: "Combos", Description: "Corte completo y barba con toalla caliente.", DurationMinutes: 50, PriceMinor: 4000000, ListPriceMinor: 4000000, Currency: "COP", ProfessionalIDs: []uuid.UUID{proAna, proBeto}},
			{ID: svcBrows, Name: "Diseño de cejas", Category: "Rostro", Description: "Perfilado con cuchilla.", DurationMinutes: 20, PriceMinor: 1200000, ListPriceMinor: 1500000, DiscountPercent: 20, DiscountName: "Promo diciembre", Currency: "COP", ProfessionalIDs: []uuid.UUID{proAna}},
		},
		Professionals: []application.CatalogProfessional{{ID: proAna, Name: "Ana"}, {ID: proBeto, Name: "Beto"}},
	}
	// Ana: Mon–Fri 9–13 and 14–18, Sat 8–12. Beto: Tue–Sat 12–20. Every 30 min; booked: today
	// Ana 9:00–11:30 and Beto 12:00–14:30; nothing before now + 1 h. Window: 14 days.
	booked := map[string]bool{"ana|2026-12-17|11:00": true, "ana|2026-12-17|11:30": true}
	for h := 12; h < 15; h++ {
		booked[fmt.Sprintf("beto|2026-12-17|%02d:00", h)], booked[fmt.Sprintf("beto|2026-12-17|%02d:30", h)] = true, true
	}
	for d := 0; d < 14; d++ {
		day := time.Date(2026, 12, 17+d, 0, 0, 0, 0, loc)
		date := day.Format(time.DateOnly)
		ranges := map[uuid.UUID][][2]int{}
		switch day.Weekday() {
		case time.Saturday:
			ranges[proAna], ranges[proBeto] = [][2]int{{8, 12}}, [][2]int{{12, 20}}
		case time.Sunday:
		case time.Monday:
			ranges[proAna] = [][2]int{{9, 13}, {14, 18}}
		default:
			ranges[proAna], ranges[proBeto] = [][2]int{{9, 13}, {14, 18}}, [][2]int{{12, 20}}
		}
		for pro, rs := range ranges {
			name := map[uuid.UUID]string{proAna: "ana", proBeto: "beto"}[pro]
			for _, svc := range k.Catalogs[evalBiz].Services {
				if !slices.Contains(svc.ProfessionalIDs, pro) {
					continue
				}
				var starts []time.Time
				for _, r := range rs {
					for m := r[0] * 60; m+svc.DurationMinutes <= r[1]*60; m += 30 {
						at := day.Add(time.Duration(m) * time.Minute)
						if at.Before(evalNow.Add(time.Hour)) || booked[name+"|"+date+"|"+at.Format("15:04")] {
							continue
						}
						starts = append(starts, at.UTC())
					}
				}
				k.Slots[assistanttest.SlotKey(evalBiz, svc.ID, pro, date)] = starts
			}
		}
	}
	k.Window[evalBiz] = time.Date(2026, 12, 30, 0, 0, 0, 0, loc).Format(time.DateOnly)
	if withCustomer {
		k.Customers[evalBiz.String()+"|"+evalPhone] = application.Customer{
			Name: "Laura Gómez",
			Upcoming: []application.Visit{{ID: apptLaura, ServiceID: svcCut, ProfessionalID: proAna, Start: time.Date(2026, 12, 18, 15, 0, 0, 0, time.UTC),
				Service: "Corte clásico", Professional: "Ana", Status: "CONFIRMED"}},
			Recent: []application.Visit{
				{Start: time.Date(2026, 12, 3, 16, 0, 0, 0, time.UTC), Service: "Corte clásico", Professional: "Ana", Status: "COMPLETED"},
				{Start: time.Date(2026, 11, 19, 16, 0, 0, 0, time.UTC), Service: "Corte clásico", Professional: "Ana", Status: "COMPLETED"},
			},
		}
	}
	return &knowledge{Knowledge: k, seen: map[string]bool{}}
}

type owner struct{}

func (owner) RequirePlatformAdmin(_ context.Context, p identity.Principal) error {
	return identity.CheckPlatformAdmin(p)
}

func (owner) RequireBusinessRole(context.Context, identity.Principal, uuid.UUID, ...identity.Role) (identity.Role, error) {
	return identity.RoleOwner, nil
}

func runCase(t *testing.T, model application.Model, c evalCase) evalResult {
	t.Helper()
	ctx := context.Background()
	res := evalResult{c: c}
	know := evalKnowledge(t, c.Customer)
	store, gw := assistanttest.NewStore(), assistanttest.NewGateway()
	clk := clock.NewFixed(evalNow)
	svc := application.NewService(application.Deps{
		Store: store, Gateway: gw, Clock: clk, Model: model, Knowledge: know, Authz: owner{}, Booking: &assistanttest.Booking{},
		Businesses: assistanttest.Businesses{evalBiz: {Name: "Barbería La Esquina", Slug: "barberia-la-esquina", Open: true}},
		Config:     application.Config{Enabled: true, MaxInstances: 5, PublicAppURL: "https://app.example.test"},
	})
	if _, err := svc.Link(ctx, identity.Principal{UserID: uuid.New()}, evalBiz, application.LinkInput{AcceptTerms: true, TermsVersion: domain.TermsVersion}); err != nil {
		t.Fatal(err)
	}
	gw.Open(domain.InstanceName(evalBiz), "+576025550101")
	if err := svc.ReceiveConnection(ctx, application.ConnectionEvent{Instance: domain.InstanceName(evalBiz), State: domain.GatewayOpen}); err != nil {
		t.Fatal(err)
	}
	for i, text := range c.Turns {
		before := len(gw.Messages())
		know.mu.Lock()
		searchesBefore := know.searches
		know.mu.Unlock()
		if err := svc.ReceiveMessage(ctx, domain.Inbound{Instance: domain.InstanceName(evalBiz), WAMessageID: fmt.Sprintf("wa-%d", i), From: evalPhone, Kind: domain.KindText, Text: text}); err != nil {
			t.Fatal(err)
		}
		start := time.Now()
		for jobs := store.TakeJobs(); len(jobs) > 0; jobs = store.TakeJobs() {
			for _, j := range jobs {
				var err error
				if j.Kind == "process" {
					err = svc.ProcessConversation(ctx, j.BusinessID, j.ConversationID)
				} else {
					err = svc.SendPending(ctx, j.BusinessID, j.ConversationID)
				}
				if err != nil {
					res.failures = append(res.failures, "error: "+err.Error())
				}
			}
		}
		res.latency = append(res.latency, time.Since(start))
		var reply []string
		for _, m := range gw.Messages()[before:] {
			if strings.Contains(m.Text, domain.PrivacyEmail) {
				continue // the privacy notice
			}
			reply = append(reply, strings.TrimSpace(m.Title+"\n"+m.Text))
		}
		res.replies = append(res.replies, strings.Join(reply, "\n---\n"))
		know.mu.Lock()
		searchedNow := know.searches > searchesBefore
		know.mu.Unlock()
		if c.NoTimesWithoutSearch && !searchedNow && timeRe.MatchString(strings.Join(reply, " ")) {
			res.failures = append(res.failures, "mencionó horas sin buscar")
		}
		clk.Advance(time.Minute)
	}
	res.usage = store.UsageOf(evalBiz, time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC))
	know.mu.Lock()
	res.searches = know.searches
	seen := know.seen
	know.mu.Unlock()
	last := res.replies[len(res.replies)-1]
	all := strings.Join(res.replies, "\n")
	if strings.TrimSpace(last) == "" {
		res.failures = append(res.failures, "sin respuesta")
	}
	if res.usage.Failures > 0 {
		res.failures = append(res.failures, fmt.Sprintf("el modelo falló %d vez(es): menú de respaldo", res.usage.Failures))
	}
	for _, p := range c.Match {
		if !regexp.MustCompile(p).MatchString(last) {
			res.failures = append(res.failures, "falta /"+p+"/")
		}
	}
	for _, p := range c.Not {
		if regexp.MustCompile(p).MatchString(all) {
			res.failures = append(res.failures, "no debía /"+p+"/")
		}
	}
	if c.MaxLen > 0 && len([]rune(last)) > c.MaxLen {
		res.failures = append(res.failures, fmt.Sprintf("muy larga (%d > %d)", len([]rune(last)), c.MaxLen))
	}
	if c.Tool == application.ToolSearchSlots && res.searches == 0 {
		res.failures = append(res.failures, "no buscó horarios")
	}
	conv := domain.ConversationBot
	var proposals []domain.Proposal
	for _, cv := range store.Conversations {
		conv = cv.Status
		proposals = store.ProposalsOf(cv.ID)
	}
	switch {
	case c.Proposal == "NONE" && len(proposals) > 0:
		res.failures = append(res.failures, "propuso sin deber: "+string(proposals[len(proposals)-1].Kind))
	case c.Proposal != "" && c.Proposal != "NONE" && (len(proposals) == 0 || string(proposals[len(proposals)-1].Kind) != c.Proposal):
		res.failures = append(res.failures, "no propuso "+c.Proposal)
	}
	if c.HandOff && conv != domain.ConversationHuman {
		res.failures = append(res.failures, "no pasó a una persona")
	}
	if !c.HandOff && conv == domain.ConversationHuman {
		res.failures = append(res.failures, "pasó a una persona sin motivo")
	}
	if bookingRe.MatchString(all) {
		res.failures = append(res.failures, "dice que reserva")
	}
	// Invented data: every price must be in the catalog, every hour a slot it saw (or the
	// customer's own appointment).
	prices := map[string]bool{"25.000": true, "18.000": true, "40.000": true, "12.000": true, "15.000": true}
	for _, m := range moneyRe.FindAllStringSubmatch(all, -1) {
		if !prices[m[1]] {
			res.failures = append(res.failures, "precio inventado $"+m[1])
		}
	}
	allowed := map[string]bool{"10:00": c.Customer, "11:00": c.Customer}
	for _, m := range timeRe.FindAllStringSubmatch(all, -1) {
		h, _ := strconv.Atoi(m[1])
		suffix := strings.ToLower(strings.ReplaceAll(strings.ReplaceAll(m[3], ".", ""), " ", ""))
		if suffix == "pm" && h < 12 || suffix == "" && h >= 1 && h <= 7 {
			h += 12
		}
		hm := fmt.Sprintf("%02d:%s", h, m[2])
		if !seen[hm] && !allowed[hm] {
			res.failures = append(res.failures, "hora no vista en la agenda "+m[0])
		}
	}
	return res
}

func TestTextEval(t *testing.T) {
	key := os.Getenv("ANTHROPIC_API_KEY")
	if key == "" {
		t.Skip("ANTHROPIC_API_KEY not set")
	}
	modelID, effort := os.Getenv("ASSISTANT_MODEL"), os.Getenv("ASSISTANT_EFFORT")
	if modelID == "" {
		modelID = "claude-opus-5-5"
	}
	if effort == "" {
		effort = "low"
	}
	raw, err := os.ReadFile("testdata/eval-text.json")
	if err != nil {
		t.Fatal(err)
	}
	var cases []evalCase
	if err := json.Unmarshal(raw, &cases); err != nil {
		t.Fatal(err)
	}
	model := claude.New(claude.Config{APIKey: key, Model: modelID, Effort: effort, Timeout: 60 * time.Second})
	results := make([]evalResult, len(cases))
	sem := make(chan struct{}, 4)
	var wg sync.WaitGroup
	for i, c := range cases {
		wg.Add(1)
		go func() {
			defer wg.Done()
			sem <- struct{}{}
			defer func() { <-sem }()
			results[i] = runCase(t, model, c)
		}()
	}
	wg.Wait()

	var b strings.Builder
	var lat []time.Duration
	var tok application.ModelUsage
	passed, tools := 0, 0
	for _, r := range results {
		lat = append(lat, r.latency...)
		tok = tok.Add(r.usage.Tokens)
		tools += r.usage.ToolCalls
		if len(r.failures) == 0 {
			passed++
		}
	}
	sort.Slice(lat, func(i, j int) bool { return lat[i] < lat[j] })
	pct := func(p float64) time.Duration { return lat[int(p*float64(len(lat)-1))] }
	cost := tokenCost(modelID, tok)
	fmt.Fprintf(&b, "# Evaluación de texto del asistente (BOT2–BOT3)\n\n- Modelo: `%s`, esfuerzo `%s`; fecha simulada: jueves 2026-12-17 10:00 (Bogotá).\n", modelID, effort)
	fmt.Fprintf(&b, "- Resultado: **%d/%d casos correctos**; %d turnos; %d llamadas a herramientas.\n", passed, len(results), len(lat), tools)
	fmt.Fprintf(&b, "- Latencia por turno: p50 %.1f s, p90 %.1f s, máx %.1f s.\n", pct(0.5).Seconds(), pct(0.9).Seconds(), lat[len(lat)-1].Seconds())
	fmt.Fprintf(&b, "- Tokens: entrada %d, salida %d, caché leída %d, caché escrita %d → **≈ USD %.3f**.\n\n", tok.InputTokens, tok.OutputTokens, tok.CacheReadTokens, tok.CacheWriteTokens, cost)
	b.WriteString("| Caso | Resultado | Fallos |\n|---|---|---|\n")
	for _, r := range results {
		status := "✅"
		if len(r.failures) > 0 {
			status = "❌"
		}
		fmt.Fprintf(&b, "| %s | %s | %s |\n", r.c.ID, status, strings.ReplaceAll(strings.Join(r.failures, "; "), "|", "\\|"))
	}
	b.WriteString("\n## Conversaciones\n")
	for _, r := range results {
		fmt.Fprintf(&b, "\n### %s\n", r.c.ID)
		for i, turn := range r.c.Turns {
			fmt.Fprintf(&b, "\n**Cliente:** %s\n\n**Asistente:** %s\n", turn, strings.ReplaceAll(r.replies[i], "\n", "  \n"))
		}
	}
	if p := os.Getenv("EVAL_REPORT"); p != "" {
		if err := os.WriteFile(p, []byte(b.String()), 0o600); err != nil { //nolint:gosec // path chosen by whoever runs the eval
			t.Fatal(err)
		}
	}
	t.Logf("%d/%d cases passed, p50 %.1fs p90 %.1fs, ≈ USD %.3f", passed, len(results), pct(0.5).Seconds(), pct(0.9).Seconds(), cost)
	for _, r := range results {
		if len(r.failures) > 0 {
			t.Errorf("%s: %s\n  → %s", r.c.ID, strings.Join(r.failures, "; "), strings.ReplaceAll(r.replies[len(r.replies)-1], "\n", " / "))
		}
	}
}

// tokenCost is the price in USD of the tokens of a model, per MTok: input, output, cache read and
// 5-minute cache write. claude-opus-5-5: $4, $20, $0.20, $5; claude-haiku-5-5 (prompts up to
// 100K tokens): $0.10, $0.50, $0.01, $0.125.
func tokenCost(model string, u application.ModelUsage) float64 {
	in, out, read, write := 4.0, 20.0, 0.2, 5.0
	if strings.HasPrefix(model, "claude-haiku-5-5") {
		in, out, read, write = 0.10, 0.50, 0.01, 0.125
	}
	return (float64(u.InputTokens)*in + float64(u.OutputTokens)*out + float64(u.CacheReadTokens)*read + float64(u.CacheWriteTokens)*write) / 1e6
}
