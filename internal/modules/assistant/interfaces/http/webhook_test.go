package httpapi_test

import (
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/lhbotero1985/booking-platform-backend/internal/modules/assistant/application"
	"github.com/lhbotero1985/booking-platform-backend/internal/modules/assistant/domain"
	httpapi "github.com/lhbotero1985/booking-platform-backend/internal/modules/assistant/interfaces/http"
	"github.com/lhbotero1985/booking-platform-backend/internal/platform/httpx"
)

const instance = "biz-0193f3a4-7d2e-7c4b-9a51-2f0e8b6c1d10"

func msg(inst, key, message string) string {
	return `{"event":"messages.upsert","instance":"` + inst + `","data":{"key":` + key + `,"pushName":"Ana","messageTimestamp":1765983600,"message":` + message + `}}`
}

const fromCustomer = `{"id":"WA1","fromMe":false,"remoteJid":"573001112233@s.whatsapp.net"}`

func TestParseEvent(t *testing.T) {
	cases := []struct {
		name string
		body string
		kind domain.MessageKind
		text string
		none bool
	}{
		{"text", msg(instance, fromCustomer, `{"conversation":"hola"}`), domain.KindText, "hola", false},
		{"extended text", msg(instance, fromCustomer, `{"extendedTextMessage":{"text":"quiero cita"}}`), domain.KindText, "quiero cita", false},
		{"button", msg(instance, fromCustomer, `{"buttonsResponseMessage":{"selectedButtonId":"menu:services"}}`), domain.KindButton, "menu:services", false},
		{"native flow button", msg(instance, fromCustomer, `{"interactiveResponseMessage":{"nativeFlowResponseMessage":{"paramsJson":"{\"id\":\"menu:human\"}"}}}`), domain.KindButton, "menu:human", false},
		{"audio", msg(instance, fromCustomer, `{"audioMessage":{"seconds":12}}`), domain.KindAudio, "", false},
		{"image", msg(instance, fromCustomer, `{"imageMessage":{}}`), domain.KindOther, "", false},
		{"LID with the number as alternative", msg(instance, `{"id":"WA1","remoteJid":"12345@lid","remoteJidAlt":"573001112233@s.whatsapp.net"}`, `{"conversation":"hola"}`), domain.KindText, "hola", false},
		{"sent by the number itself", msg(instance, `{"id":"WA1","fromMe":true,"remoteJid":"573001112233@s.whatsapp.net"}`, `{"conversation":"hola"}`), "", "", true},
		{"group", msg(instance, `{"id":"WA1","remoteJid":"1203630@g.us"}`, `{"conversation":"hola"}`), "", "", true},
		{"reaction", msg(instance, fromCustomer, `{"reactionMessage":{"text":"👍"}}`), "", "", true},
		{"the Booka number's instance", msg("booka", fromCustomer, `{"conversation":"hola"}`), "", "", true},
		{"other event", `{"event":"send.message","instance":"` + instance + `","data":{}}`, "", "", true},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			ev, err := httpapi.ParseEvent([]byte(c.body))
			if err != nil {
				t.Fatal(err)
			}
			if c.none {
				if ev.Message != nil || ev.Connection != nil {
					t.Fatalf("expected nothing, got %+v", ev)
				}
				return
			}
			m := ev.Message
			if m == nil || m.Kind != c.kind || m.Text != c.text || m.From != "+573001112233" || m.WAMessageID != "WA1" || m.Instance != instance || m.SentAt.IsZero() {
				t.Fatalf("got %+v", m)
			}
		})
	}
	ev, err := httpapi.ParseEvent([]byte(`{"event":"CONNECTION_UPDATE","instance":"` + instance + `","data":{"instance":"x","state":"open","statusReason":200}}`))
	if err != nil || ev.Connection == nil || ev.Connection.State != "open" || ev.Connection.Instance != instance {
		t.Fatalf("connection %+v %v", ev, err)
	}
	if _, err := httpapi.ParseEvent([]byte(`not json`)); err == nil {
		t.Fatal("invalid JSON accepted")
	}
}

// A voice note keeps its length and the reference to download it: the message's key and the
// audio's address, key and type, without its preview.
func TestParseVoiceNote(t *testing.T) {
	audio := `{"audioMessage":{"url":"https://mmg.whatsapp.net/v/t62","mimetype":"audio/ogg; codecs=opus","fileSha256":"c2hh","fileLength":"5021",` +
		`"seconds":14,"ptt":true,"mediaKey":"a2V5","fileEncSha256":"ZW5j","directPath":"/v/t62","mediaKeyTimestamp":"1765983600","waveform":"` +
		strings.Repeat("A", 88) + `","contextInfo":{}}}`
	ev, err := httpapi.ParseEvent([]byte(msg(instance, fromCustomer, audio)))
	if err != nil || ev.Message == nil {
		t.Fatalf("%+v %v", ev, err)
	}
	m := ev.Message
	if m.Kind != domain.KindAudio || m.AudioSeconds != 14 || m.Text != "" {
		t.Fatalf("%+v", m)
	}
	var ref struct {
		Key     map[string]any            `json:"key"`
		Message map[string]map[string]any `json:"message"`
	}
	if err := json.Unmarshal(m.Media, &ref); err != nil {
		t.Fatal(err)
	}
	a := ref.Message["audioMessage"]
	if ref.Key["id"] != "WA1" || a["mediaKey"] != "a2V5" || a["directPath"] != "/v/t62" || a["mimetype"] == nil ||
		a["waveform"] != nil || a["contextInfo"] != nil || len(m.Media) > domain.MaxMediaRef {
		t.Fatalf("reference: %s", m.Media)
	}
	// Without a media key there is nothing to download: no reference (the worker says so).
	ev, _ = httpapi.ParseEvent([]byte(msg(instance, fromCustomer, `{"audioMessage":{"seconds":"7"}}`)))
	if ev.Message.Media != nil || ev.Message.AudioSeconds != 7 {
		t.Fatalf("%+v", ev.Message)
	}
}

type recorder struct {
	msgs  []domain.Inbound
	conns []application.ConnectionEvent
}

func (r *recorder) ReceiveMessage(_ context.Context, in domain.Inbound) error {
	r.msgs = append(r.msgs, in)
	return nil
}

func (r *recorder) ReceiveConnection(_ context.Context, e application.ConnectionEvent) error {
	r.conns = append(r.conns, e)
	return nil
}

func TestWebhookSecret(t *testing.T) {
	const token = "a-very-long-assistant-webhook-secret-0123456789"
	rec := &recorder{}
	rt := httpx.NewRouter()
	httpapi.NewWebhook(rec, token, slog.New(slog.NewTextHandler(io.Discard, nil))).Routes(rt)
	call := func(tok, body string) int {
		req := httptest.NewRequestWithContext(t.Context(), http.MethodPost, "/webhooks/evolution/assistant", strings.NewReader(body))
		if tok != "" {
			req.Header.Set(httpapi.WebhookHeader, tok)
		}
		w := httptest.NewRecorder()
		rt.ServeHTTP(w, req)
		return w.Code
	}
	body := msg(instance, fromCustomer, `{"conversation":"hola"}`)
	if c := call("", body); c != http.StatusUnauthorized {
		t.Fatalf("no token: %d", c)
	}
	if c := call(token+"x", body); c != http.StatusUnauthorized {
		t.Fatalf("wrong token: %d", c)
	}
	if c := call(token, body); c != http.StatusOK || len(rec.msgs) != 1 {
		t.Fatalf("valid: %d %d", c, len(rec.msgs))
	}
	if c := call(token, "{"); c != http.StatusBadRequest {
		t.Fatalf("invalid body: %d", c)
	}
	big := msg(instance, fromCustomer, `{"conversation":"`+strings.Repeat("a", 300<<10)+`"}`)
	if c := call(token, big); c != http.StatusOK || len(rec.msgs) != 1 {
		t.Fatalf("oversized event must be acknowledged unread: %d %d", c, len(rec.msgs))
	}
	off := httpx.NewRouter()
	httpapi.NewWebhook(rec, "", slog.New(slog.NewTextHandler(io.Discard, nil))).Routes(off)
	req := httptest.NewRequestWithContext(t.Context(), http.MethodPost, "/webhooks/evolution/assistant", strings.NewReader(body))
	req.Header.Set(httpapi.WebhookHeader, "")
	w := httptest.NewRecorder()
	off.ServeHTTP(w, req)
	if w.Code != http.StatusNotFound {
		t.Fatalf("without a token the webhook must not exist: %d", w.Code)
	}
}

// The logs say why a message event was ignored, never with the number.
func TestParseEventIgnoredReason(t *testing.T) {
	cases := map[string]string{
		msg(instance, `{"id":"WA1","fromMe":true,"remoteJid":"573001112233@s.whatsapp.net"}`, `{"conversation":"hola"}`): "from_me",
		msg(instance, `{"id":"WA1","remoteJid":"12345@lid"}`, `{"conversation":"hola"}`):                                 "no_phone:lid/none/none",
		msg(instance, `{"id":"WA1","remoteJid":"1203630@g.us"}`, `{"conversation":"hola"}`):                              "no_phone:g.us/none/none",
		msg(instance, fromCustomer, `{"reactionMessage":{"text":"👍"}}`):                                                  "protocol_or_reaction",
	}
	for body, want := range cases {
		ev, err := httpapi.ParseEvent([]byte(body))
		if err != nil || ev.Message != nil || ev.Ignored != want {
			t.Errorf("%s: got %q %v, want %q", body, ev.Ignored, err, want)
		}
		if strings.Contains(ev.Ignored, "12345") || strings.Contains(ev.Ignored, "1203630") {
			t.Errorf("reason quotes the number: %q", ev.Ignored)
		}
	}
}
