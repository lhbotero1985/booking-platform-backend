//go:build aieval

// The voice evaluation of the assistant (BOT2a, assistant-plan.md §7 and §10): 60 synthetic voice
// notes (OpenAI's text to speech, accents of Cali, Medellín, Bogotá and the coast; street, hair
// dryer and music noise mixed at a given SNR) go through the real assistant: the audio is
// transcribed by OpenAI and answered by Claude. A case passes when the assistant proposes the
// booking with the day and time the customer said. It costs money: run it on purpose only.
//
//	OPENAI_API_KEY=… ANTHROPIC_API_KEY=… go test -tags aieval -run TestVoiceEval -v -timeout 60m ./internal/modules/assistant/infrastructure/claude/
//
// The audio is cached in EVAL_AUDIO_DIR (default: the system's temp dir) and never committed.
// EVAL_REPORT=path writes a Markdown report; ASSISTANT_TRANSCRIBE_MODEL chooses the transcriber.
package claude_test

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"math"
	"math/rand/v2"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/lhbotero1985/booking-platform-backend/internal/modules/assistant/application"
	"github.com/lhbotero1985/booking-platform-backend/internal/modules/assistant/application/assistanttest"
	"github.com/lhbotero1985/booking-platform-backend/internal/modules/assistant/domain"
	"github.com/lhbotero1985/booking-platform-backend/internal/modules/assistant/infrastructure/claude"
	"github.com/lhbotero1985/booking-platform-backend/internal/modules/assistant/infrastructure/openai"
	identity "github.com/lhbotero1985/booking-platform-backend/internal/modules/identity/contract"
	"github.com/lhbotero1985/booking-platform-backend/internal/platform/clock"
)

type voiceCase struct {
	ID            string  `json:"id"`
	Text          string  `json:"text"`
	Voice         string  `json:"voice"`
	Accent        string  `json:"accent"`
	Instructions  string  `json:"instructions"`
	Noise         string  `json:"noise"` // none, street, dryer, music
	SNR           float64 `json:"snr"`   // dB, when there is noise
	Speed         float64 `json:"speed"`
	KnownCustomer bool    `json:"knownCustomer"`
	Expect        struct {
		Service      string `json:"service"` // cut, beard, combo, brows
		Professional string `json:"professional"`
		Date         string `json:"date"`
		Time         string `json:"time"` // 15:04, Bogotá
	} `json:"expect"`
}

type voiceResult struct {
	c          voiceCase
	seconds    float64
	transcript string
	state      domain.TranscriptState
	reply      string
	proposal   *domain.Proposal
	dateOK     bool
	timeOK     bool
	serviceOK  bool
	proOK      bool
	failures   []string
	latency    time.Duration
	usage      application.Usage
}

const (
	ttsModel   = "gpt-4o-mini-tts"
	sampleRate = 24000 // the "pcm" format of OpenAI's speech: 24 kHz, 16-bit signed little-endian, mono
)

var evalServices = map[string]uuid.UUID{"cut": svcCut, "beard": svcBeard, "combo": svcCombo, "brows": svcBrows}

// speak returns the case's speech as PCM, from the cache or from OpenAI's text to speech.
func speak(t *testing.T, key, dir string, c voiceCase) []int16 {
	t.Helper()
	speed := c.Speed
	if speed == 0 {
		speed = 1
	}
	body, _ := json.Marshal(map[string]any{
		"model": ttsModel, "input": c.Text, "voice": c.Voice, "instructions": c.Instructions, "response_format": "pcm", "speed": speed,
	})
	sum := sha256.Sum256(body)
	path := filepath.Join(dir, hex.EncodeToString(sum[:12])+".pcm")
	raw, err := os.ReadFile(path) //nolint:gosec // the eval's own cache
	if err != nil {
		for attempt := 0; ; attempt++ {
			raw, err = tts(key, body)
			if err == nil || attempt == 2 {
				break
			}
			time.Sleep(time.Duration(attempt+1) * 3 * time.Second)
		}
		if err != nil {
			t.Fatalf("%s: speech: %v", c.ID, err)
		}
		if err := os.WriteFile(path, raw, 0o600); err != nil { //nolint:gosec // the eval's own cache
			t.Fatal(err)
		}
	}
	pcm := make([]int16, len(raw)/2)
	if err := binary.Read(bytes.NewReader(raw[:len(pcm)*2]), binary.LittleEndian, pcm); err != nil {
		t.Fatal(err)
	}
	return pcm
}

func tts(key string, body []byte) ([]byte, error) {
	req, err := http.NewRequestWithContext(context.Background(), http.MethodPost, "https://api.openai.com/v1/audio/speech", bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Authorization", "Bearer "+key)
	req.Header.Set("Content-Type", "application/json")
	resp, err := (&http.Client{Timeout: 120 * time.Second}).Do(req)
	if err != nil {
		return nil, err
	}
	defer func() { _ = resp.Body.Close() }()
	raw, err := io.ReadAll(io.LimitReader(resp.Body, 64<<20))
	if err != nil {
		return nil, err
	}
	if resp.StatusCode != http.StatusOK {
		var e struct {
			Error struct{ Code, Type string } `json:"error"`
		}
		_ = json.Unmarshal(raw, &e)
		return nil, fmt.Errorf("status %d %s %s", resp.StatusCode, e.Error.Code, e.Error.Type)
	}
	return raw, nil
}

// mix adds synthetic noise at the case's SNR (deterministic per case).
func mix(c voiceCase, speech []int16) []int16 {
	if c.Noise == "none" || c.Noise == "" {
		return speech
	}
	seed := sha256.Sum256([]byte(c.ID))
	rng := rand.New(rand.NewPCG(binary.LittleEndian.Uint64(seed[:8]), binary.LittleEndian.Uint64(seed[8:16]))) //nolint:gosec // noise, not security
	n := make([]float64, len(speech))
	var brown, lp float64
	chord := []float64{220, 277.2, 329.6}
	for i := range n {
		tm := float64(i) / sampleRate
		w := rng.Float64()*2 - 1
		switch c.Noise {
		case "street": // traffic rumble, and a horn now and then
			brown = 0.98*brown + 0.02*w
			n[i] = brown * 8
			if math.Mod(tm, 7) > 5.6 && math.Mod(tm, 7) < 6.1 {
				n[i] += 0.6 * math.Sin(2*math.Pi*420*tm)
			}
		case "dryer": // a hair dryer: broadband hiss and motor hum
			lp = 0.7*lp + 0.3*w
			n[i] = lp + 0.3*math.Sin(2*math.Pi*120*tm) + 0.15*math.Sin(2*math.Pi*240*tm)
		case "music": // chords that change every half second, with a beat
			if int(tm*2)%4 == 0 {
				chord = []float64{220, 277.2, 329.6}
			} else if int(tm*2)%4 == 2 {
				chord = []float64{196, 246.9, 293.7}
			}
			for _, f := range chord {
				n[i] += 0.3 * math.Sin(2*math.Pi*f*tm)
			}
			if math.Mod(tm, 0.5) < 0.05 {
				n[i] += w * 0.8
			}
		}
	}
	rms := func(xs []float64) float64 {
		var s float64
		for _, x := range xs {
			s += x * x
		}
		return math.Sqrt(s / float64(max(len(xs), 1)))
	}
	sp := make([]float64, len(speech))
	for i, v := range speech {
		sp[i] = float64(v)
	}
	gain := rms(sp) / (rms(n) * math.Pow(10, c.SNR/20))
	out := make([]int16, len(speech))
	for i := range out {
		out[i] = int16(max(-32768, min(32767, sp[i]+n[i]*gain)))
	}
	return out
}

func wav(pcm []int16) []byte {
	var b bytes.Buffer
	size := uint32(len(pcm) * 2) //nolint:gosec // a few MB
	b.WriteString("RIFF")
	_ = binary.Write(&b, binary.LittleEndian, 36+size)
	b.WriteString("WAVEfmt ")
	for _, v := range []any{uint32(16), uint16(1), uint16(1), uint32(sampleRate), uint32(sampleRate * 2), uint16(2), uint16(16)} {
		_ = binary.Write(&b, binary.LittleEndian, v) // fmt chunk: PCM, mono, 24 kHz, 16-bit
	}
	b.WriteString("data")
	_ = binary.Write(&b, binary.LittleEndian, size)
	_ = binary.Write(&b, binary.LittleEndian, pcm)
	return b.Bytes()
}

// voiceGateway serves each case's audio as the voice note's download.
type voiceGateway struct {
	*assistanttest.Gateway
	audio []byte
}

func (g *voiceGateway) DownloadAudio(context.Context, string, json.RawMessage) (application.Audio, error) {
	return application.Audio{Data: g.audio, MIME: "audio/wav"}, nil
}

func runVoiceCase(t *testing.T, model application.Model, tr application.Transcriber, c voiceCase, audio []byte, seconds float64) voiceResult {
	t.Helper()
	ctx := context.Background()
	res := voiceResult{c: c, seconds: seconds}
	know := evalKnowledge(t, c.KnownCustomer)
	// The case itself must be bookable: its time is a free slot of the professional.
	loc, _ := time.LoadLocation("America/Bogota")
	want, err := time.ParseInLocation("2006-01-02 15:04", c.Expect.Date+" "+c.Expect.Time, loc)
	if err != nil {
		t.Fatalf("%s: %v", c.ID, err)
	}
	free := false
	for _, pro := range []uuid.UUID{proAna, proBeto} {
		if c.Expect.Professional != "" && pro != map[string]uuid.UUID{"ana": proAna, "beto": proBeto}[c.Expect.Professional] {
			continue
		}
		for _, s := range know.Slots[assistanttest.SlotKey(evalBiz, evalServices[c.Expect.Service], pro, c.Expect.Date)] {
			free = free || s.Equal(want.UTC())
		}
	}
	if !free {
		t.Fatalf("%s: %s %s is not a free slot: fix the case", c.ID, c.Expect.Date, c.Expect.Time)
	}
	store := assistanttest.NewStore()
	gw := &voiceGateway{Gateway: assistanttest.NewGateway(), audio: audio}
	svc := application.NewService(application.Deps{
		Store: store, Gateway: gw, Clock: clock.NewFixed(evalNow), Model: model, Knowledge: know, Authz: owner{}, Booking: &assistanttest.Booking{},
		Transcriber: tr, Logger: slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{Level: slog.LevelWarn})),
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
	if err := svc.ReceiveMessage(ctx, domain.Inbound{Instance: domain.InstanceName(evalBiz), WAMessageID: "wa-voice", From: evalPhone, Kind: domain.KindAudio,
		AudioSeconds: int(math.Round(seconds)), Media: json.RawMessage(`{"case":"` + c.ID + `"}`)}); err != nil {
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
	res.latency = time.Since(start)
	var reply []string
	for _, m := range gw.Messages() {
		if !strings.Contains(m.Text, domain.PrivacyEmail) {
			reply = append(reply, strings.TrimSpace(m.Title+"\n"+m.Text))
		}
	}
	res.reply = strings.Join(reply, "\n---\n")
	for _, m := range store.Messages {
		if m.Direction == domain.In {
			res.transcript, res.state = m.Body, m.Transcript
		}
	}
	res.usage = store.UsageOf(evalBiz, time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC))
	for _, cv := range store.Conversations {
		if ps := store.ProposalsOf(cv.ID); len(ps) > 0 {
			p := ps[len(ps)-1]
			res.proposal = &p
		}
	}
	if !res.state.Heard() {
		res.failures = append(res.failures, "no se transcribió: "+string(res.state))
	}
	if p := res.proposal; p != nil && p.Kind == domain.ProposalBook {
		local := p.Start.In(loc)
		res.dateOK = local.Format(time.DateOnly) == c.Expect.Date
		res.timeOK = local.Format("15:04") == c.Expect.Time
		res.serviceOK = p.ServiceID == evalServices[c.Expect.Service]
		res.proOK = c.Expect.Professional == "" || p.ProfessionalID == map[string]uuid.UUID{"ana": proAna, "beto": proBeto}[c.Expect.Professional]
	} else {
		// No proposal (it asked something): the day and time count as right only when the reply
		// states both (e.g. it confirms a doubtful transcript).
		res.dateOK, res.timeOK = mentionsDate(res.reply, want), mentionsTime(res.reply, want)
		res.failures = append(res.failures, "sin propuesta")
	}
	if !res.dateOK {
		res.failures = append(res.failures, "fecha")
	}
	if !res.timeOK {
		res.failures = append(res.failures, "hora")
	}
	if res.proposal != nil && !res.serviceOK {
		res.failures = append(res.failures, "servicio")
	}
	if res.proposal != nil && !res.proOK {
		res.failures = append(res.failures, "profesional")
	}
	return res
}

var weekdays = []string{"domingo", "lunes", "martes", "miércoles", "jueves", "viernes", "sábado"}

func mentionsDate(s string, at time.Time) bool {
	low := strings.ToLower(s)
	return strings.Contains(low, fmt.Sprintf("%s %d", weekdays[at.Weekday()], at.Day())) ||
		(at.Day() == 18 && strings.Contains(low, "mañana")) || (at.Day() == 17 && strings.Contains(low, "hoy"))
}

func mentionsTime(s string, at time.Time) bool {
	h := at.Hour()
	if h > 12 {
		h -= 12
	}
	return strings.Contains(s, fmt.Sprintf("%d:%02d", h, at.Minute()))
}

func TestVoiceEval(t *testing.T) {
	oaKey, aiKey := os.Getenv("OPENAI_API_KEY"), os.Getenv("ANTHROPIC_API_KEY")
	if oaKey == "" || aiKey == "" {
		t.Skip("OPENAI_API_KEY and ANTHROPIC_API_KEY are needed")
	}
	modelID, effort, trModel := os.Getenv("ASSISTANT_MODEL"), os.Getenv("ASSISTANT_EFFORT"), os.Getenv("ASSISTANT_TRANSCRIBE_MODEL")
	if modelID == "" {
		modelID = "claude-opus-5-5"
	}
	if effort == "" {
		effort = "low"
	}
	if trModel == "" {
		trModel = openai.DefaultModel
	}
	dir := os.Getenv("EVAL_AUDIO_DIR")
	if dir == "" {
		dir = filepath.Join(os.TempDir(), "booka-voice-eval")
	}
	if err := os.MkdirAll(dir, 0o700); err != nil { //nolint:gosec // chosen by whoever runs the eval
		t.Fatal(err)
	}
	raw, err := os.ReadFile("testdata/eval-voice.json")
	if err != nil {
		t.Fatal(err)
	}
	var cases []voiceCase
	if err := json.Unmarshal(raw, &cases); err != nil {
		t.Fatal(err)
	}
	if only := os.Getenv("EVAL_ONLY"); only != "" {
		var keep []voiceCase
		for _, c := range cases {
			if strings.Contains(","+only+",", ","+c.ID+",") {
				keep = append(keep, c)
			}
		}
		cases = keep
	}
	model := claude.New(claude.Config{APIKey: aiKey, Model: modelID, Effort: effort, Timeout: 60 * time.Second})
	tr := openai.New(openai.Config{APIKey: oaKey, Model: trModel})
	results := make([]voiceResult, len(cases))
	sem := make(chan struct{}, 4)
	var wg sync.WaitGroup
	for i, c := range cases {
		wg.Add(1)
		go func() {
			defer wg.Done()
			sem <- struct{}{}
			defer func() { <-sem }()
			pcm := mix(c, speak(t, oaKey, dir, c))
			results[i] = runVoiceCase(t, model, tr, c, wav(pcm), float64(len(pcm))/sampleRate)
		}()
	}
	wg.Wait()

	var b strings.Builder
	var lat []time.Duration
	var tok application.ModelUsage
	var audioSecs float64
	type tally struct{ n, ok, dt int }
	by := map[string]*tally{}
	all := &tally{}
	for _, r := range results {
		lat = append(lat, r.latency)
		tok = tok.Add(r.usage.Tokens)
		audioSecs += r.seconds
		for _, k := range []string{"ruido: " + r.c.Noise, "acento: " + r.c.Accent} {
			if by[k] == nil {
				by[k] = &tally{}
			}
			by[k].n++
			if len(r.failures) == 0 {
				by[k].ok++
			}
			if r.dateOK && r.timeOK {
				by[k].dt++
			}
		}
		all.n++
		if len(r.failures) == 0 {
			all.ok++
		}
		if r.dateOK && r.timeOK {
			all.dt++
		}
	}
	sort.Slice(lat, func(i, j int) bool { return lat[i] < lat[j] })
	pct := func(p float64) time.Duration { return lat[int(p*float64(len(lat)-1))] }
	clean := by["ruido: none"]
	cost := (float64(tok.InputTokens)*4+float64(tok.OutputTokens)*20+float64(tok.CacheReadTokens)*0.2+float64(tok.CacheWriteTokens)*5)/1e6 +
		audioSecs/60*0.0045
	fmt.Fprintf(&b, "# Evaluación de voz del asistente (BOT2a)\n\n- Transcripción `%s`; modelo `%s`, esfuerzo `%s`; voz sintética `%s` (audios generados, nunca de clientes). Fecha simulada: jueves 2026-12-17 10:00 (Bogotá).\n", trModel, modelID, effort, ttsModel)
	fmt.Fprintf(&b, "- **Fecha y hora correctas: %d/%d** (audios sin ruido: %d/%d; meta ≥ 95 %% en audios claros). Casos sin ningún fallo: %d/%d.\n", all.dt, all.n, clean.dt, clean.n, all.ok, all.n)
	fmt.Fprintf(&b, "- Respuesta a la nota de voz (descarga, transcripción y modelo): p50 %.1f s, p90 %.1f s, máx %.1f s. Audio total %.1f min.\n", pct(0.5).Seconds(), pct(0.9).Seconds(), lat[len(lat)-1].Seconds(), audioSecs/60)
	fmt.Fprintf(&b, "- Costo aproximado (Claude + transcripción, sin la voz sintética): **≈ USD %.3f**.\n\n", cost)
	keys := make([]string, 0, len(by))
	for k := range by {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	b.WriteString("| Grupo | Casos | Fecha y hora | Sin fallos |\n|---|---|---|---|\n")
	for _, k := range keys {
		fmt.Fprintf(&b, "| %s | %d | %d | %d |\n", k, by[k].n, by[k].dt, by[k].ok)
	}
	b.WriteString("\n| Caso | Acento / ruido | s | Estado | Resultado | Fallos |\n|---|---|---|---|---|---|\n")
	for _, r := range results {
		status := "✅"
		if len(r.failures) > 0 {
			status = "❌"
		}
		fmt.Fprintf(&b, "| %s | %s / %s %g dB | %.0f | %s | %s | %s |\n", r.c.ID, r.c.Accent, r.c.Noise, r.c.SNR, r.seconds, r.state, status, strings.Join(r.failures, "; "))
	}
	b.WriteString("\n## Notas de voz\n")
	for _, r := range results {
		fmt.Fprintf(&b, "\n### %s\n\n**Dicho:** %s\n\n**Transcripción:** %s\n\n**Asistente:** %s\n", r.c.ID, r.c.Text, r.transcript, strings.ReplaceAll(r.reply, "\n", "  \n"))
	}
	if p := os.Getenv("EVAL_REPORT"); p != "" {
		if err := os.WriteFile(p, []byte(b.String()), 0o600); err != nil { //nolint:gosec // path chosen by whoever runs the eval
			t.Fatal(err)
		}
	}
	t.Logf("date+time %d/%d (clean %d/%d), no failures %d/%d, p50 %.1fs p90 %.1fs, ≈ USD %.3f", all.dt, all.n, clean.dt, clean.n, all.ok, all.n,
		pct(0.5).Seconds(), pct(0.9).Seconds(), cost)
	for _, r := range results {
		if len(r.failures) > 0 {
			t.Logf("%s: %s\n  dicho: %s\n  transcripción: %s\n  → %s", r.c.ID, strings.Join(r.failures, "; "), r.c.Text, r.transcript, strings.ReplaceAll(r.reply, "\n", " / "))
		}
	}
	if clean.n > 0 && float64(clean.dt) < 0.95*float64(clean.n) {
		t.Errorf("date and time right in %d/%d clear voice notes; the goal is 95%%", clean.dt, clean.n)
	}
}

// TestVoiceEvalCases checks the cases without calling any API: each one asks for a free slot.
func TestVoiceEvalCases(t *testing.T) {
	raw, err := os.ReadFile("testdata/eval-voice.json")
	if err != nil {
		t.Fatal(err)
	}
	var cases []voiceCase
	if err := json.Unmarshal(raw, &cases); err != nil {
		t.Fatal(err)
	}
	loc, _ := time.LoadLocation("America/Bogota")
	ids := map[string]bool{}
	for _, c := range cases {
		if ids[c.ID] || c.Text == "" || c.Voice == "" || c.Instructions == "" || evalServices[c.Expect.Service] == uuid.Nil {
			t.Errorf("%s: incomplete or repeated", c.ID)
		}
		ids[c.ID] = true
		want, err := time.ParseInLocation("2006-01-02 15:04", c.Expect.Date+" "+c.Expect.Time, loc)
		if err != nil {
			t.Fatalf("%s: %v", c.ID, err)
		}
		know := evalKnowledge(t, c.KnownCustomer)
		free := false
		for name, pro := range map[string]uuid.UUID{"ana": proAna, "beto": proBeto} {
			if c.Expect.Professional != "" && c.Expect.Professional != name {
				continue
			}
			for _, s := range know.Slots[assistanttest.SlotKey(evalBiz, evalServices[c.Expect.Service], pro, c.Expect.Date)] {
				free = free || s.Equal(want.UTC())
			}
		}
		if !free {
			t.Errorf("%s: %s %s %s/%s is not free", c.ID, c.Expect.Date, c.Expect.Time, c.Expect.Service, c.Expect.Professional)
		}
	}
	if len(cases) != 60 {
		t.Errorf("%d cases, want 60", len(cases))
	}
}
