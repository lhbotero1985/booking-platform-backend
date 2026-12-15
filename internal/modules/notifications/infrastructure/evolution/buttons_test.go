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

	"github.com/lhbotero1985/booking-platform-backend/internal/modules/notifications/application"
	"github.com/lhbotero1985/booking-platform-backend/internal/modules/notifications/domain"
)

func deliveryErr(err error) *application.DeliveryError {
	var de *application.DeliveryError
	if errors.As(err, &de) {
		return de
	}
	return nil
}

// recorder answers every path with its status (201 by default) and keeps the raw requests.
type recorder struct {
	mu     sync.Mutex
	paths  []string
	bodies []map[string]any
	keys   []string
	status map[string]int // by path prefix
	answer map[string]string
}

func (f *recorder) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	f.mu.Lock()
	defer f.mu.Unlock()
	raw, _ := io.ReadAll(r.Body)
	var b map[string]any
	_ = json.Unmarshal(raw, &b)
	f.paths, f.bodies, f.keys = append(f.paths, r.URL.EscapedPath()), append(f.bodies, b), append(f.keys, r.Header.Get("apikey"))
	status, answer := http.StatusCreated, `{"key":{"id":"3EB0BTN"}}`
	for p, s := range f.status {
		if strings.HasPrefix(r.URL.Path, p) {
			status = s
			if a, ok := f.answer[p]; ok {
				answer = a
			}
		}
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_, _ = io.WriteString(w, answer)
}

func buttonsClient(t *testing.T, f http.Handler) *Client {
	t.Helper()
	srv := httptest.NewServer(f)
	t.Cleanup(srv.Close)
	return New(Config{BaseURL: srv.URL, APIKey: apiKey, Instance: "booka-qa", LinksBaseURL: "https://api.booka.example", Buttons: true})
}

func withActions(kind domain.Kind) application.Outgoing {
	m := outgoing(kind)
	m.Links = map[domain.Action]string{domain.ActionConfirm: "tok-confirm", domain.ActionReschedule: "tok-move", domain.ActionCancel: "tok-cancel"}
	return m
}

func TestSendButtons(t *testing.T) {
	f := &recorder{}
	id, err := buttonsClient(t, f).Send(context.Background(), withActions(domain.KindReminder))
	if err != nil || id != "3EB0BTN" {
		t.Fatalf("send: %q %v", id, err)
	}
	if len(f.paths) != 1 || f.paths[0] != "/message/sendButtons/booka-qa" || f.keys[0] != apiKey {
		t.Fatalf("requests %v", f.paths)
	}
	b := f.bodies[0]
	if b["number"] != "573001234567" || b["title"] != "Recordatorio de cita" || b["footer"] != ButtonsFooter {
		t.Errorf("body %v", b)
	}
	desc, _ := b["description"].(string)
	if !strings.Contains(desc, "te recordamos tu cita de Corte en *Barbería El Paisa*") ||
		!strings.Contains(desc, "Puedes cancelar hasta 2 horas antes.") || strings.Contains(desc, "http") || strings.Contains(desc, "tok-") {
		t.Errorf("description %q", desc)
	}
	btns, _ := b["buttons"].([]any)
	want := [][2]string{{"✅ Confirmar", "tok-confirm"}, {"🔄 Cambiar hora", "tok-move"}, {"❌ Cancelar", "tok-cancel"}}
	if len(btns) != len(want) {
		t.Fatalf("buttons %v", btns)
	}
	for i, w := range want {
		bt, _ := btns[i].(map[string]any)
		if bt["type"] != "reply" || bt["displayText"] != w[0] || bt["id"] != w[1] {
			t.Errorf("button %d: %v", i, bt)
		}
		if l, _ := bt["displayText"].(string); len([]rune(l)) > 20 {
			t.Errorf("label %q longer than WhatsApp's 20 characters", l)
		}
	}
}

// TestButtonsOnlyActions: a confirmed appointment has no confirm button; a cancellation or the
// professional's message goes as text.
func TestButtonsOnlyActions(t *testing.T) {
	f := &recorder{}
	c := buttonsClient(t, f)
	m := withActions(domain.KindRescheduled)
	delete(m.Links, domain.ActionConfirm)
	if _, err := c.Send(context.Background(), m); err != nil {
		t.Fatal(err)
	}
	if btns, _ := f.bodies[0]["buttons"].([]any); len(btns) != 2 {
		t.Errorf("buttons %v", btns)
	}
	if _, err := c.Send(context.Background(), outgoing(domain.KindCancelled)); err != nil {
		t.Fatal(err)
	}
	if f.paths[1] != "/message/sendText/booka-qa" {
		t.Errorf("cancellation went to %s", f.paths[1])
	}
	// Without Buttons the links stay in the text.
	f2 := &recorder{}
	if _, err := newClient(t, f2).Send(context.Background(), withActions(domain.KindReminder)); err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(f2.paths[0], "/message/sendText/") || !strings.Contains(f2.bodies[0]["text"].(string), "citas/confirmar?token=tok-confirm") {
		t.Errorf("links mode: %v %v", f2.paths, f2.bodies)
	}
}

// TestButtonsFallback: refused buttons go as text with the links; a number without WhatsApp, a
// wrong key or an outage do not (the text would fail the same way).
func TestButtonsFallback(t *testing.T) {
	f := &recorder{status: map[string]int{"/message/sendButtons/": http.StatusBadRequest}, answer: map[string]string{"/message/sendButtons/": `{"status":400,"response":{"message":["Reply buttons cannot be mixed"]}}`}}
	id, err := buttonsClient(t, f).Send(context.Background(), withActions(domain.KindCreatedByBusiness))
	if err != nil || id != "3EB0BTN" || len(f.paths) != 2 || !strings.HasPrefix(f.paths[1], "/message/sendText/") {
		t.Fatalf("fallback: %q %v %v", id, err, f.paths)
	}
	if text, _ := f.bodies[1]["text"].(string); !strings.Contains(text, "🔄 Cambiar la hora: https://api.booka.example/citas/reagendar?token=tok-move") {
		t.Errorf("fallback text %q", text)
	}
	for _, c := range []struct {
		status int
		answer string
		code   string
	}{
		{http.StatusBadRequest, `{"response":{"message":[{"exists":false,"jid":"x","number":"x"}]}}`, "RECIPIENT_UNAVAILABLE"},
		{http.StatusUnauthorized, `{}`, "AUTH_FAILED"},
		{http.StatusInternalServerError, `{}`, "PROVIDER_ERROR"},
	} {
		f := &recorder{status: map[string]int{"/message/sendButtons/": c.status}, answer: map[string]string{"/message/sendButtons/": c.answer}}
		_, err := buttonsClient(t, f).Send(context.Background(), withActions(domain.KindReminder))
		var code string
		if de := deliveryErr(err); de != nil {
			code = de.Code
		}
		if code != c.code || len(f.paths) != 1 {
			t.Errorf("HTTP %d: %v (%d requests)", c.status, err, len(f.paths))
		}
	}
}

func TestButtonsText(t *testing.T) {
	m := withActions(domain.KindCreatedByBusiness)
	title, text, ok := ButtonsText(m, Config{LinksBaseURL: "https://api.booka.example"})
	if !ok || title != "Nueva cita" || !strings.Contains(text, "*Barbería El Paisa* te agendó una cita.") ||
		!strings.Contains(text, "Descarga la app: https://api.booka.example/app") || strings.HasSuffix(text, "\n") ||
		strings.Contains(text, "no lee respuestas") {
		t.Errorf("%q %q", title, text)
	}
	for _, k := range []domain.Kind{domain.KindCreated, domain.KindRescheduled, domain.KindReassigned, domain.KindReminder, domain.KindCancelled} {
		if title, _, ok := ButtonsText(withActions(k), Config{}); !ok || title == "" || len([]rune(title)) > 60 {
			t.Errorf("%s: %q", k, title)
		}
	}
	if _, _, ok := ButtonsText(withActions(domain.KindReviewRequest), Config{}); ok {
		t.Error("a kind without a WhatsApp message")
	}
}

func TestRescheduleLink(t *testing.T) {
	if got := RescheduleLink(Config{LinksBaseURL: "https://api.booka.example/"}, "a b"); got != "https://api.booka.example/citas/reagendar?token=a+b" {
		t.Errorf("api page: %q", got)
	}
	if got := RescheduleLink(Config{LinksBaseURL: "https://api.booka.example", RescheduleURL: "https://app.booka.example/reagendar?"}, "x"); got != "https://app.booka.example/reagendar?token=x" {
		t.Errorf("frontend page: %q", got)
	}
}

func TestSetWebhook(t *testing.T) {
	if WebhookHeader != "X-Booka-Webhook-Token" { // the API checks this header (httpapi.EvolutionWebhookHeader)
		t.Fatal(WebhookHeader)
	}
	f := &recorder{}
	c := buttonsClient(t, f)
	if err := c.SetWebhook(context.Background(), "http://api:8080/webhooks/evolution", "secret-token"); err != nil {
		t.Fatal(err)
	}
	if f.paths[0] != "/webhook/set/booka-qa" || f.keys[0] != apiKey {
		t.Fatalf("request %v", f.paths)
	}
	wh, _ := f.bodies[0]["webhook"].(map[string]any)
	headers, _ := wh["headers"].(map[string]any)
	events, _ := wh["events"].([]any)
	if wh["enabled"] != true || wh["url"] != "http://api:8080/webhooks/evolution" || headers[WebhookHeader] != "secret-token" ||
		wh["byEvents"] != false || wh["base64"] != false || len(events) != 1 || events[0] != "MESSAGES_UPSERT" {
		t.Errorf("webhook %v", wh)
	}
	f.status = map[string]int{"/webhook/": http.StatusUnauthorized}
	if err := c.SetWebhook(context.Background(), "http://api:8080/webhooks/evolution", "secret-token"); err == nil ||
		strings.Contains(err.Error(), "secret-token") || strings.Contains(err.Error(), apiKey) {
		t.Errorf("failure: %v", err)
	}
}
