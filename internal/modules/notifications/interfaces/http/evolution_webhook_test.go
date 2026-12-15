package httpapi

import (
	"errors"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/lhbotero1985/booking-platform-backend/internal/modules/notifications/domain"
	"github.com/lhbotero1985/booking-platform-backend/internal/platform/httpx"
)

var evoToken = strings.Repeat("e", 40)

// evolutionAnswer is the shape Evolution API 2.4.0-rc2 posted on QA for a pressed reply button
// (2026-12-15; numbers, ids and keys replaced).
const evolutionAnswer = `{
  "event": "messages.upsert",
  "instance": "booka-qa",
  "data": {
    "key": {"remoteJid": "573001234567@s.whatsapp.net", "remoteJidAlt": "192707381215377@lid", "fromMe": false,
            "id": "3A5B77EECA9B6753", "participant": "", "addressingMode": "pn"},
    "pushName": "Laura",
    "message": {"messageContextInfo": {"deviceListMetadataVersion": 2},
                "buttonsResponseMessage": {"selectedButtonId": "tok-confirm", "selectedDisplayText": "✅ Confirmar", "type": 1}},
    "messageType": "buttonsResponseMessage",
    "messageTimestamp": 1797337800,
    "instanceId": "0bcf2ce5-946b-412e-b0a1-012be20087b8",
    "source": "android"
  },
  "destination": "http://api:8080/webhooks/evolution",
  "date_time": "2026-12-15T09:50:00.000Z",
  "sender": "573117782174@s.whatsapp.net",
  "server_url": "http://evolution:8080",
  "apikey": "the-instance-key"
}`

func evolutionServer(t *testing.T, cfg EvolutionWebhookConfig) (*httptest.Server, *receiver, *strings.Builder) {
	t.Helper()
	r := &receiver{}
	logs := &strings.Builder{}
	rt := httpx.NewRouter()
	NewEvolutionWebhook(r, cfg, slog.New(slog.NewTextHandler(logs, nil))).Routes(rt)
	srv := httptest.NewServer(rt)
	t.Cleanup(srv.Close)
	return srv, r, logs
}

// The worker configures this header in Evolution (evolution.WebhookHeader, same value).
func TestEvolutionWebhookHeader(t *testing.T) {
	if EvolutionWebhookHeader != "X-Booka-Webhook-Token" {
		t.Fatal(EvolutionWebhookHeader)
	}
}

func TestEvolutionWebhook(t *testing.T) {
	srv, r, logs := evolutionServer(t, EvolutionWebhookConfig{Token: evoToken, Instance: "booka-qa"})
	u := srv.URL + "/webhooks/evolution"
	auth := map[string]string{EvolutionWebhookHeader: evoToken, "Content-Type": "application/json"}

	if code, _ := do(t, http.MethodPost, u, evolutionAnswer, auth); code != http.StatusOK {
		t.Fatalf("answer: %d", code)
	}
	want := domain.WebhookItem{Kind: domain.WebhookButton, EventID: "evolution:3A5B77EECA9B6753", From: "+573001234567", Payload: "tok-confirm"}
	if len(r.items) != 1 || len(r.items[0]) != 1 || r.items[0][0] != want {
		t.Fatalf("items %+v", r.items)
	}

	for _, h := range []map[string]string{{}, {EvolutionWebhookHeader: "wrong"}, {EvolutionWebhookHeader: evoToken + "x"}} {
		if code, _ := do(t, http.MethodPost, u, evolutionAnswer, h); code != http.StatusUnauthorized {
			t.Errorf("token %v: %d", h, code)
		}
	}
	if len(r.items) != 1 {
		t.Errorf("unauthenticated calls reached the service: %+v", r.items)
	}
	if code, _ := do(t, http.MethodPost, u, "{", auth); code != http.StatusBadRequest {
		t.Errorf("invalid json: %d", code)
	}
	// Too big to be an answer: acknowledged, ignored (Evolution would retry an error).
	big := `{"event":"messages.upsert","data":{"x":"` + strings.Repeat("a", maxEvolutionBody) + `"}}`
	if code, _ := do(t, http.MethodPost, u, big, auth); code != http.StatusOK || len(r.items) != 1 {
		t.Errorf("big body: %d", code)
	}
	// A failure is retried by Evolution.
	r.err = errors.New("db down")
	if code, _ := do(t, http.MethodPost, u, evolutionAnswer, auth); code != http.StatusInternalServerError {
		t.Errorf("failure: %d", code)
	}
	for _, secret := range []string{evoToken, "573001234567", "the-instance-key", "Laura", "tok-confirm"} {
		if strings.Contains(logs.String(), secret) {
			t.Errorf("logged %q", secret)
		}
	}

	off, _, _ := evolutionServer(t, EvolutionWebhookConfig{})
	if code, _ := do(t, http.MethodPost, off.URL+"/webhooks/evolution", evolutionAnswer, map[string]string{EvolutionWebhookHeader: ""}); code != http.StatusNotFound {
		t.Errorf("disabled: %d", code)
	}
}

func TestParseEvolutionWebhook(t *testing.T) {
	edit := func(old, repl string) string { return strings.Replace(evolutionAnswer, old, repl, 1) }
	cases := []struct {
		name, body, instance string
		want                 string // payload; "" for no item
		from                 string
	}{
		{"button", evolutionAnswer, "booka-qa", "tok-confirm", "+573001234567"},
		{"any instance", evolutionAnswer, "", "tok-confirm", "+573001234567"},
		{"addressed by lid", edit(`"remoteJid": "573001234567@s.whatsapp.net", "remoteJidAlt": "192707381215377@lid"`,
			`"remoteJid": "192707381215377@lid", "remoteJidAlt": "573001234567@s.whatsapp.net"`), "booka-qa", "tok-confirm", "+573001234567"},
		{"event in caps", edit(`"messages.upsert"`, `"MESSAGES_UPSERT"`), "booka-qa", "tok-confirm", "+573001234567"},
		{"native flow", edit(`"buttonsResponseMessage": {"selectedButtonId": "tok-confirm", "selectedDisplayText": "✅ Confirmar", "type": 1}`,
			`"interactiveResponseMessage": {"nativeFlowResponseMessage": {"name": "quick_reply", "paramsJson": "{\"id\":\"tok-cancel\"}"}}`), "booka-qa", "tok-cancel", "+573001234567"},
		{"template button", edit(`"buttonsResponseMessage": {"selectedButtonId": "tok-confirm", "selectedDisplayText": "✅ Confirmar", "type": 1}`,
			`"templateButtonReplyMessage": {"selectedId": "tok-move"}`), "booka-qa", "tok-move", "+573001234567"},
		{"another instance", evolutionAnswer, "booka", "", ""},
		{"our own message", edit(`"fromMe": false`, `"fromMe": true`), "booka-qa", "", ""},
		{"another event", edit(`"messages.upsert"`, `"messages.update"`), "booka-qa", "", ""},
		{"a text", edit(`"buttonsResponseMessage": {"selectedButtonId": "tok-confirm", "selectedDisplayText": "✅ Confirmar", "type": 1}`,
			`"conversation": "hola"`), "booka-qa", "", ""},
		{"a group", edit(`"remoteJid": "573001234567@s.whatsapp.net"`, `"remoteJid": "120363000000000000@g.us"`), "booka-qa", "", ""},
		{"no number", edit(`"remoteJid": "573001234567@s.whatsapp.net", "remoteJidAlt": "192707381215377@lid"`,
			`"remoteJid": "192707381215377@lid"`), "booka-qa", "", ""},
		{"no id", edit(`"id": "3A5B77EECA9B6753"`, `"id": ""`), "booka-qa", "", ""},
		{"payload too long", edit(`"tok-confirm"`, `"`+strings.Repeat("x", 257)+`"`), "booka-qa", "", ""},
	}
	for _, c := range cases {
		items, err := ParseEvolutionWebhook([]byte(c.body), c.instance)
		if err != nil {
			t.Fatalf("%s: %v", c.name, err)
		}
		switch {
		case c.want == "" && len(items) != 0:
			t.Errorf("%s: %+v", c.name, items)
		case c.want != "" && (len(items) != 1 || items[0].Payload != c.want || items[0].From != c.from || items[0].Kind != domain.WebhookButton):
			t.Errorf("%s: %+v", c.name, items)
		}
	}
}
