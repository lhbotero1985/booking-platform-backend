package evolution

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/lhbotero1985/booking-platform-backend/internal/modules/notifications/application"
	"github.com/lhbotero1985/booking-platform-backend/internal/modules/notifications/domain"
	scheduling "github.com/lhbotero1985/booking-platform-backend/internal/modules/scheduling/contract"
)

const apiKey = "kkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkkk"

// fakeEvolution answers like Evolution API 2.3.8 (sendMessage.controller.ts, main.ts).
type fakeEvolution struct {
	mu       sync.Mutex
	requests []*http.Request
	bodies   []sendRequest
	status   int
	answer   string
}

func (f *fakeEvolution) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.requests = append(f.requests, r)
	if r.Method == http.MethodPost {
		raw, _ := io.ReadAll(r.Body)
		var b sendRequest
		_ = json.Unmarshal(raw, &b)
		f.bodies = append(f.bodies, b)
	}
	w.Header().Set("Content-Type", "application/json")
	status := f.status
	if status == 0 {
		status = http.StatusCreated
	}
	w.WriteHeader(status)
	answer := f.answer
	if answer == "" {
		answer = `{"key":{"remoteJid":"573001234567@s.whatsapp.net","fromMe":true,"id":"3EB0ABC123"},"status":"PENDING","messageType":"conversation"}`
	}
	_, _ = io.WriteString(w, answer)
}

func newClient(t *testing.T, f http.Handler) *Client {
	t.Helper()
	srv := httptest.NewServer(f)
	t.Cleanup(srv.Close)
	return New(Config{BaseURL: srv.URL + "/", APIKey: apiKey, Instance: "booka qa", LinksBaseURL: "https://api.booka.example"})
}

func bogota() *time.Location {
	loc, err := time.LoadLocation("America/Bogota")
	if err != nil {
		panic(err)
	}
	return loc
}

func outgoing(kind domain.Kind) application.Outgoing {
	return application.Outgoing{
		MessageID: uuid.Must(uuid.NewV7()), Kind: kind, Channel: domain.ChannelWhatsApp, Role: domain.RecipientCustomer, To: "+573001234567",
		Content: domain.Content{
			CustomerName: "Laura", BusinessName: "Barbería El Paisa", ServiceName: "Corte", ProfessionalName: "Andrés",
			Start: time.Date(2026, 12, 2, 15, 0, 0, 0, time.UTC), Location: bogota(), Status: scheduling.StatusPendingConfirmation,
			CancelCutoffHours: 2,
		},
	}
}

func TestSendText(t *testing.T) {
	f := &fakeEvolution{}
	c := newClient(t, f)
	id, err := c.Send(context.Background(), outgoing(domain.KindCreated))
	if err != nil || id != "3EB0ABC123" {
		t.Fatalf("%q %v", id, err)
	}
	r, b := f.requests[0], f.bodies[0]
	if r.Method != http.MethodPost || r.URL.EscapedPath() != "/message/sendText/booka%20qa" || r.Header.Get("apikey") != apiKey ||
		r.Header.Get("Content-Type") != "application/json" {
		t.Errorf("request %s %s %v", r.Method, r.URL.EscapedPath(), r.Header)
	}
	if b.Number != "573001234567" || b.LinkPreview || !strings.Contains(b.Text, "tu cita en *Barbería El Paisa* quedó agendada") ||
		!strings.Contains(b.Text, "Fecha: miércoles 2 de diciembre, 10:00 a. m.") {
		t.Errorf("body %+v", b)
	}
	// 200 is accepted too; an unreadable id is still a delivery (never resent).
	f.status, f.answer = http.StatusOK, `{"unexpected":true}`
	if id, err := c.SendText(context.Background(), "+573001234567", "hola"); err != nil || id != "evolution-unknown" {
		t.Errorf("unknown id: %q %v", id, err)
	}
	if _, err := c.Send(context.Background(), outgoing(domain.KindReviewRequest)); !permanent(err, "TEMPLATE_MISSING") {
		t.Errorf("no text: %v", err)
	}
}

func permanent(err error, code string) bool {
	var de *application.DeliveryError
	return errors.As(err, &de) && de.Permanent && de.Code == code
}

func TestSendFailures(t *testing.T) {
	for _, tc := range []struct {
		name      string
		status    int
		answer    string
		code      string
		permanent bool
	}{
		{"no WhatsApp", 400, `{"status":400,"error":"Bad Request","response":{"message":[{"jid":"573001234567@s.whatsapp.net","exists":false,"number":"573001234567"}]}}`, "RECIPIENT_UNAVAILABLE", true},
		{"send failed", 400, `{"status":400,"error":"Bad Request","response":{"message":["Error: Connection Closed"]}}`, "INSTANCE_DISCONNECTED", false},
		{"other 400", 400, `{"status":400,"error":"Bad Request","response":{"message":["Text is required"]}}`, "EVOLUTION_400", false},
		{"wrong key", 401, `{"status":401,"error":"Unauthorized","response":{"message":"Unauthorized"}}`, "AUTH_FAILED", false},
		{"no instance", 404, `{"status":404,"error":"Not Found","response":{"message":["The \"x\" instance does not exist"]}}`, "INSTANCE_NOT_FOUND", false},
		{"closed socket", 500, `{"status":500,"error":"Internal Server Error","response":{"message":"Connection Closed"}}`, "PROVIDER_ERROR", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			c := newClient(t, &fakeEvolution{status: tc.status, answer: tc.answer})
			_, err := c.SendText(context.Background(), "+573001234567", "hola")
			var de *application.DeliveryError
			if !errors.As(err, &de) || de.Code != tc.code || de.Permanent != tc.permanent {
				t.Fatalf("%v", err)
			}
			// Neither the number nor Evolution's text nor the key are part of the error.
			if s := err.Error(); strings.Contains(s, "3001234567") || strings.Contains(s, "Closed") || strings.Contains(s, apiKey) {
				t.Errorf("error leaks: %s", s)
			}
		})
	}
}

func TestSendUnreachable(t *testing.T) {
	srv := httptest.NewServer(http.NotFoundHandler())
	srv.Close()
	c := New(Config{BaseURL: srv.URL, APIKey: apiKey, Instance: "booka"})
	_, err := c.SendText(context.Background(), "+573001234567", "hola")
	var de *application.DeliveryError
	if !errors.As(err, &de) || de.Code != "PROVIDER_UNREACHABLE" || de.Permanent || strings.Contains(err.Error(), apiKey) {
		t.Fatalf("%v", err)
	}
}

// TestPacing: one message at a time, at least Interval (plus the random part) after the previous.
func TestPacing(t *testing.T) {
	f := &fakeEvolution{}
	c := newClient(t, f)
	c.cfg.Interval = 4 * time.Second
	clock := time.Date(2026, 12, 15, 12, 0, 0, 0, time.UTC)
	var slept []time.Duration
	c.now = func() time.Time { return clock }
	c.jitter = func(maxD time.Duration) time.Duration {
		if maxD != 2*time.Second {
			t.Errorf("jitter bound %s", maxD)
		}
		return time.Second
	}
	c.sleep = func(_ context.Context, d time.Duration) error {
		slept = append(slept, d)
		clock = clock.Add(d)
		return nil
	}

	for range 2 {
		if _, err := c.SendText(context.Background(), "+573001234567", "hola"); err != nil {
			t.Fatal(err)
		}
	}
	if len(slept) != 1 || slept[0] != 5*time.Second {
		t.Fatalf("slept %v", slept)
	}
	clock = clock.Add(time.Minute) // long after: no wait
	if _, err := c.SendText(context.Background(), "+573001234567", "hola"); err != nil || len(slept) != 1 {
		t.Fatalf("slept %v %v", slept, err)
	}

	// A job canceled while waiting for its turn gives up without sending.
	c.turn <- struct{}{}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := c.SendText(ctx, "+573001234567", "hola"); !errors.Is(err, context.Canceled) || len(f.bodies) != 3 {
		t.Errorf("canceled: %v, sent %d", err, len(f.bodies))
	}
	<-c.turn
}

func TestState(t *testing.T) {
	f := &fakeEvolution{status: http.StatusOK, answer: `{"instance":{"instanceName":"booka","state":"open"}}`}
	c := newClient(t, f)
	if s, err := c.State(context.Background()); err != nil || s != "open" {
		t.Fatalf("%q %v", s, err)
	}
	if r := f.requests[0]; r.Method != http.MethodGet || r.URL.EscapedPath() != "/instance/connectionState/booka%20qa" || r.Header.Get("apikey") != apiKey {
		t.Errorf("%s %s", r.Method, r.URL.EscapedPath())
	}
	f.status, f.answer = http.StatusNotFound, `{"status":404}`
	if _, err := c.State(context.Background()); err == nil {
		t.Error("404 must fail")
	}
}
