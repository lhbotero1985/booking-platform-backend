package app

import (
	"bytes"
	"context"
	"errors"
	"log/slog"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/lhbotero1985/booking-platform-backend/internal/modules/notifications/infrastructure/evolution"
	"github.com/lhbotero1985/booking-platform-backend/internal/modules/notifications/infrastructure/simulated"
	"github.com/lhbotero1985/booking-platform-backend/internal/modules/notifications/infrastructure/whatsapp"
	"github.com/lhbotero1985/booking-platform-backend/internal/platform/config"
)

func TestWhatsAppSenderChoice(t *testing.T) {
	var buf bytes.Buffer
	logger := slog.New(slog.NewJSONHandler(&buf, nil))
	if _, ok := WhatsAppSender(config.Config{Notifications: config.Notifications{WhatsAppEnabled: true}}, logger).(*simulated.Sender); !ok {
		t.Error("without credentials: simulated")
	}
	const token = "EAAsecretTOKEN1234567890"
	cfg := config.Notifications{
		WhatsAppEnabled: true, WhatsAppAccessToken: token, WhatsAppPhoneNumberID: "106540352242922",
		WhatsAppAPIBaseURL: "https://graph.facebook.com", WhatsAppGraphVersion: "v23.0", WhatsAppAllowlist: []string{"+573001234567"},
	}
	if _, ok := WhatsAppSender(config.Config{Notifications: cfg}, logger).(*whatsapp.Client); !ok {
		t.Error("with credentials: Meta")
	}
	key := strings.Repeat("k", 40)
	evo := config.Notifications{
		WhatsAppEnabled: true, WhatsAppProvider: config.WhatsAppProviderEvolution, EvolutionAPIURL: "http://evolution:8080",
		EvolutionAPIKey: key, EvolutionInstance: "booka-qa", WhatsAppAllowlist: []string{"+573001234567"},
		WhatsAppAccessToken: token, // Evolution wins over Meta when chosen
	}
	if _, ok := WhatsAppSender(config.Config{Notifications: evo}, logger).(*evolution.Client); !ok {
		t.Error("evolution chosen")
	}
	log := buf.String()
	if !strings.Contains(log, `"provider":"evolution"`) || strings.Contains(log, key) {
		t.Errorf("evolution log = %s", log)
	}
	if !strings.Contains(log, `"provider":"meta"`) || !strings.Contains(log, `"provider":"simulated"`) || strings.Contains(log, token) ||
		strings.Contains(log, "3001234567") {
		t.Errorf("log = %s", log)
	}
}

type fakeState struct {
	states chan string
	err    error
}

func (f *fakeState) State(ctx context.Context) (string, error) {
	if f.err != nil {
		return "", f.err
	}
	select {
	case s := <-f.states:
		return s, nil
	case <-ctx.Done():
		return "", ctx.Err()
	}
}

func TestMonitorWhatsApp(t *testing.T) {
	var buf syncBuffer
	logger := slog.New(slog.NewJSONHandler(&buf, nil))
	f := &fakeState{states: make(chan string, 2)}
	f.states <- "open"
	f.states <- "close"
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() { MonitorWhatsApp(ctx, f, time.Millisecond, nil, logger); close(done) }()
	for !strings.Contains(buf.String(), "scan the QR again") {
		time.Sleep(time.Millisecond)
	}
	cancel()
	<-done
	if log := buf.String(); !strings.Contains(log, "whatsapp phone linked") || !strings.Contains(log, `"state":"close"`) {
		t.Errorf("log = %s", log)
	}

	var buf2 bytes.Buffer
	checkWhatsApp(context.Background(), &fakeState{err: errors.New("down")}, slog.New(slog.NewJSONHandler(&buf2, nil)))
	if !strings.Contains(buf2.String(), "whatsapp gateway unreachable") {
		t.Errorf("log = %s", buf2.String())
	}
}

type alertMail struct{ to, subject, body string }

type fakeMailer struct {
	sent []alertMail
	err  error
}

func (m *fakeMailer) Send(_ context.Context, to, subject, body string) error {
	if m.err != nil {
		return m.err
	}
	m.sent = append(m.sent, alertMail{to, subject, body})
	return nil
}

// TestWhatsAppAlarm: one email after two failed checks in a row (not one per check), one when the
// phone works again, a failed email is tried at the next check, and a single bad check is quiet.
func TestWhatsAppAlarm(t *testing.T) {
	var buf bytes.Buffer
	logger := slog.New(slog.NewJSONHandler(&buf, nil))
	m := &fakeMailer{}
	now := time.Date(2026, 12, 17, 15, 58, 0, 0, time.UTC)
	a := &whatsAppAlarm{mailer: m, to: "ops@example.com", env: "production", now: func() time.Time { return now }}
	ctx := context.Background()
	linked := whatsAppCheck{result: waLinked}
	closed := whatsAppCheck{result: waNotLinked, state: "close"}

	a.observe(ctx, linked, logger)
	a.observe(ctx, closed, logger) // one bad check: maybe the reconnection after a link
	a.observe(ctx, linked, logger)
	if len(m.sent) != 0 {
		t.Fatalf("alert after one bad check: %+v", m.sent)
	}

	a.observe(ctx, closed, logger)
	now = now.Add(5 * time.Minute)
	a.observe(ctx, closed, logger)
	a.observe(ctx, closed, logger) // already told
	if len(m.sent) != 1 {
		t.Fatalf("sent = %+v", m.sent)
	}
	down := m.sent[0]
	if down.to != "ops@example.com" || down.subject != "[Booka production] WhatsApp desconectado" ||
		!strings.Contains(down.body, "desde las 2026-12-17 15:58 UTC") || !strings.Contains(down.body, `"close"`) ||
		!strings.Contains(down.body, "paso 4") {
		t.Errorf("down alert = %+v", down)
	}

	m.err = errors.New("smtp down")
	now = now.Add(25 * time.Minute)
	a.observe(ctx, linked, logger) // recovery email fails: tried again at the next check
	m.err = nil
	a.observe(ctx, linked, logger)
	if len(m.sent) != 2 || m.sent[1].subject != "[Booka production] WhatsApp volvió a funcionar" ||
		!strings.Contains(m.sent[1].body, "unos 30m0s") {
		t.Fatalf("sent = %+v", m.sent)
	}
	a.observe(ctx, linked, logger)
	if len(m.sent) != 2 {
		t.Errorf("recovery sent twice: %+v", m.sent)
	}

	// Evolution unreachable: a different cause, same rule; the address is never logged.
	a.observe(ctx, whatsAppCheck{result: waUnreachable}, logger)
	a.observe(ctx, whatsAppCheck{result: waUnreachable}, logger)
	if len(m.sent) != 3 || !strings.Contains(m.sent[2].body, "no logra comunicarse con Evolution") {
		t.Errorf("sent = %+v", m.sent)
	}
	if log := buf.String(); !strings.Contains(log, "whatsapp alert email not sent") || strings.Contains(log, "ops@example.com") {
		t.Errorf("log = %s", log)
	}

	// Without a mailer, or a check cut short by shutdown, nothing happens.
	var off *whatsAppAlarm
	off.observe(ctx, closed, logger)
	(&whatsAppAlarm{}).observe(ctx, closed, logger)
	a.observe(ctx, whatsAppCheck{}, logger)
}

func TestCheckWhatsAppResult(t *testing.T) {
	logger := slog.New(slog.NewJSONHandler(&bytes.Buffer{}, nil))
	f := &fakeState{states: make(chan string, 2)}
	f.states <- "open"
	f.states <- "connecting"
	if got := checkWhatsApp(context.Background(), f, logger); got.result != waLinked {
		t.Errorf("open -> %+v", got)
	}
	if got := checkWhatsApp(context.Background(), f, logger); got != (whatsAppCheck{result: waNotLinked, state: "connecting"}) {
		t.Errorf("connecting -> %+v", got)
	}
	if got := checkWhatsApp(context.Background(), &fakeState{err: errors.New("down")}, logger); got.result != waUnreachable {
		t.Errorf("down -> %+v", got)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if got := checkWhatsApp(ctx, &fakeState{err: context.Canceled}, logger); got.result != "" {
		t.Errorf("shutdown -> %+v", got)
	}
}

type fakeGateway struct {
	fakeState
	hooks   int
	hookErr error
}

func (f *fakeGateway) EnsureWebhook(context.Context) error {
	f.hooks++
	return f.hookErr
}

// TestMonitorKeepsTheWebhook (W2): every check that reaches Evolution points its webhook at the
// API, and a failure is logged.
func TestMonitorKeepsTheWebhook(t *testing.T) {
	var buf bytes.Buffer
	logger := slog.New(slog.NewJSONHandler(&buf, nil))
	f := &fakeGateway{fakeState: fakeState{states: make(chan string, 2)}}
	f.states <- "open"
	f.states <- "close"
	checkWhatsApp(context.Background(), f, logger)
	checkWhatsApp(context.Background(), f, logger)
	if f.hooks != 2 {
		t.Errorf("webhook set %d times", f.hooks)
	}
	f.hookErr = errors.New("evolution: HTTP 401")
	f.states <- "open"
	checkWhatsApp(context.Background(), f, logger)
	if !strings.Contains(buf.String(), "whatsapp webhook not configured") {
		t.Errorf("log = %s", buf.String())
	}
	down := &fakeGateway{fakeState: fakeState{err: errors.New("down")}}
	checkWhatsApp(context.Background(), down, logger)
	if down.hooks != 0 {
		t.Error("webhook set while unreachable")
	}
}

// syncBuffer is a bytes.Buffer safe for the monitor's goroutine.
type syncBuffer struct {
	mu sync.Mutex
	b  bytes.Buffer
}

func (s *syncBuffer) Write(p []byte) (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.b.Write(p)
}
func (s *syncBuffer) String() string { s.mu.Lock(); defer s.mu.Unlock(); return s.b.String() }
