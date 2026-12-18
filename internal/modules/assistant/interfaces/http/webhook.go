package httpapi

// Evolution's webhook for the businesses' instances (ADR-0040): new messages from customers and
// changes of the connection. Internal: only Evolution calls it, over the whatsapp Docker network,
// with the assistant's secret (Caddy answers 404 to it from the internet). Nothing of the body is
// logged: it carries the customer's number, name and words.

import (
	"context"
	"crypto/subtle"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"github.com/lhbotero1985/booking-platform-backend/internal/modules/assistant/application"
	"github.com/lhbotero1985/booking-platform-backend/internal/modules/assistant/domain"
	"github.com/lhbotero1985/booking-platform-backend/internal/platform/evolution"
	"github.com/lhbotero1985/booking-platform-backend/internal/platform/httpx"
)

// CodeInvalidWebhookToken means the call does not carry the secret.
const CodeInvalidWebhookToken = "INVALID_WEBHOOK_TOKEN" //nolint:gosec // an error code, not a credential

// WebhookHeader carries the secret (the service configures it in each instance).
const WebhookHeader = "X-Booka-Webhook-Token"

// WebhookService is what the webhook does.
type WebhookService interface {
	ReceiveMessage(ctx context.Context, in domain.Inbound) error
	ReceiveConnection(ctx context.Context, e application.ConnectionEvent) error
}

// Webhook serves POST /webhooks/evolution/assistant. An empty token disables it (404).
type Webhook struct {
	svc    WebhookService
	token  string
	logger *slog.Logger
}

// NewWebhook builds the handler.
func NewWebhook(svc WebhookService, token string, logger *slog.Logger) *Webhook {
	return &Webhook{svc: svc, token: token, logger: logger}
}

// Routes registers the endpoint.
func (h *Webhook) Routes(rt *httpx.Router) {
	rt.HandleFunc("POST /webhooks/evolution/assistant", h.receive)
}

// maxWebhookBody bounds what is read; bigger events (media sent as data) are acknowledged unread.
const maxWebhookBody = 256 << 10

func (h *Webhook) receive(w http.ResponseWriter, r *http.Request) {
	if h.token == "" {
		httpx.WriteProblem(w, r, httpx.NewProblem(http.StatusNotFound, httpx.CodeNotFound, ""))
		return
	}
	if subtle.ConstantTimeCompare([]byte(r.Header.Get(WebhookHeader)), []byte(h.token)) != 1 {
		h.logger.WarnContext(r.Context(), "assistant webhook with an invalid token",
			slog.String("request_id", httpx.RequestIDFrom(r.Context())))
		httpx.WriteProblem(w, r, httpx.NewProblem(http.StatusUnauthorized, CodeInvalidWebhookToken, "invalid token"))
		return
	}
	body, err := io.ReadAll(io.LimitReader(r.Body, maxWebhookBody+1))
	if err != nil {
		httpx.WriteProblem(w, r, httpx.NewProblem(http.StatusBadRequest, httpx.CodeInvalidRequest, ""))
		return
	}
	if len(body) > maxWebhookBody {
		w.WriteHeader(http.StatusOK)
		return
	}
	ev, err := ParseEvent(body)
	if err != nil {
		httpx.WriteProblem(w, r, httpx.NewProblem(http.StatusBadRequest, httpx.CodeInvalidRequest, "invalid payload"))
		return
	}
	if ev.Ignored != "" {
		h.logger.DebugContext(r.Context(), "assistant event ignored", slog.String("request_id", httpx.RequestIDFrom(r.Context())),
			slog.String("reason", ev.Ignored))
	}
	switch {
	case ev.Message != nil:
		err = h.svc.ReceiveMessage(r.Context(), *ev.Message)
	case ev.Connection != nil:
		err = h.svc.ReceiveConnection(r.Context(), *ev.Connection)
	}
	if err != nil {
		h.logger.ErrorContext(r.Context(), "assistant webhook failed",
			slog.String("request_id", httpx.RequestIDFrom(r.Context())), slog.String("error", err.Error()))
		httpx.WriteProblem(w, r, httpx.NewProblem(http.StatusInternalServerError, httpx.CodeInternal, "")) // Evolution retries
		return
	}
	w.WriteHeader(http.StatusOK)
}

// Event is what an Evolution event means for the assistant: a customer's message, a change of
// the connection, or nothing (both nil).
type Event struct {
	Message    *domain.Inbound
	Connection *application.ConnectionEvent
	// Ignored says why a customer's message event gives nothing (for the logs; never a phone).
	Ignored string
}

type rawEvent struct {
	Event    string          `json:"event"`
	Instance string          `json:"instance"`
	Data     json.RawMessage `json:"data"`
}

type rawMessage struct {
	Key struct {
		ID           string `json:"id"`
		FromMe       bool   `json:"fromMe"`
		RemoteJid    string `json:"remoteJid"`
		RemoteJidAlt string `json:"remoteJidAlt"`
		SenderPn     string `json:"senderPn"`
	} `json:"key"`
	MessageTimestamp json.Number `json:"messageTimestamp"`
	Message          struct {
		Conversation        string `json:"conversation"`
		ExtendedTextMessage *struct {
			Text string `json:"text"`
		} `json:"extendedTextMessage"`
		AudioMessage           *json.RawMessage `json:"audioMessage"`
		ButtonsResponseMessage *struct {
			SelectedButtonID string `json:"selectedButtonId"`
		} `json:"buttonsResponseMessage"`
		TemplateButtonReplyMessage *struct {
			SelectedID string `json:"selectedId"`
		} `json:"templateButtonReplyMessage"`
		InteractiveResponseMessage *struct {
			NativeFlowResponseMessage *struct {
				ParamsJSON string `json:"paramsJson"`
			} `json:"nativeFlowResponseMessage"`
		} `json:"interactiveResponseMessage"`
		ProtocolMessage *json.RawMessage `json:"protocolMessage"`
		ReactionMessage *json.RawMessage `json:"reactionMessage"`
	} `json:"message"`
}

// ParseEvent reads an Evolution event. Events of other kinds, of instances that are not a
// business's, the messages the number sends, groups, broadcasts, reactions and edits give an
// empty Event.
func ParseEvent(body []byte) (Event, error) {
	var e rawEvent
	if err := json.Unmarshal(body, &e); err != nil {
		return Event{}, err
	}
	if !domain.IsBusinessInstance(e.Instance) {
		return Event{}, nil
	}
	switch strings.ToLower(strings.ReplaceAll(e.Event, "_", ".")) {
	case "connection.update":
		var d struct {
			State string `json:"state"`
		}
		if err := json.Unmarshal(e.Data, &d); err != nil || d.State == "" {
			return Event{}, nil //nolint:nilerr // an unreadable connection event is ignored, not retried
		}
		return Event{Connection: &application.ConnectionEvent{Instance: e.Instance, State: d.State}}, nil
	case "messages.upsert":
		m, why := parseMessage(e)
		if why != "" {
			return Event{Ignored: why}, nil
		}
		return Event{Message: &m}, nil
	}
	return Event{}, nil
}

// parseMessage reads a customer's message; otherwise it says why the event is ignored.
func parseMessage(e rawEvent) (domain.Inbound, string) {
	var d rawMessage
	if json.Unmarshal(e.Data, &d) != nil {
		return domain.Inbound{}, "unreadable"
	}
	k := d.Key
	switch {
	case k.FromMe:
		return domain.Inbound{}, "from_me"
	case k.ID == "" || len(k.ID) > 200:
		return domain.Inbound{}, "bad_id"
	case d.Message.ProtocolMessage != nil || d.Message.ReactionMessage != nil:
		return domain.Inbound{}, "protocol_or_reaction"
	}
	from := evolution.PhoneOf(k.RemoteJid, k.RemoteJidAlt, k.SenderPn)
	if from == "" { // groups (@g.us), broadcasts and unknown addresses
		return domain.Inbound{}, "no_phone:" + jidKind(k.RemoteJid) + "/" + jidKind(k.RemoteJidAlt) + "/" + jidKind(k.SenderPn)
	}
	in := domain.Inbound{Instance: e.Instance, WAMessageID: k.ID, From: "+" + from}
	if ts, err := d.MessageTimestamp.Int64(); err == nil && ts > 0 {
		in.SentAt = time.Unix(ts, 0).UTC()
	}
	m := d.Message
	switch {
	case m.ButtonsResponseMessage != nil:
		in.Kind, in.Text = domain.KindButton, m.ButtonsResponseMessage.SelectedButtonID
	case m.TemplateButtonReplyMessage != nil:
		in.Kind, in.Text = domain.KindButton, m.TemplateButtonReplyMessage.SelectedID
	case m.InteractiveResponseMessage != nil && m.InteractiveResponseMessage.NativeFlowResponseMessage != nil:
		var p struct {
			ID string `json:"id"`
		}
		_ = json.Unmarshal([]byte(m.InteractiveResponseMessage.NativeFlowResponseMessage.ParamsJSON), &p)
		in.Kind, in.Text = domain.KindButton, p.ID
	case m.Conversation != "":
		in.Kind, in.Text = domain.KindText, m.Conversation
	case m.ExtendedTextMessage != nil && m.ExtendedTextMessage.Text != "":
		in.Kind, in.Text = domain.KindText, m.ExtendedTextMessage.Text
	case m.AudioMessage != nil:
		in.Kind = domain.KindAudio
		var k struct {
			Key json.RawMessage `json:"key"`
		}
		_ = json.Unmarshal(e.Data, &k) // read above already
		in.AudioSeconds, in.Media = audioRef(k.Key, *m.AudioMessage)
	default:
		in.Kind = domain.KindOther
	}
	if in.Kind == domain.KindButton && (in.Text == "" || len(in.Text) > 100) {
		in.Kind, in.Text = domain.KindOther, ""
	}
	return in, ""
}

// audioRef reads the length of a voice note and keeps what the gateway needs to download it later
// (BOT2a): the message's key and the audio's address, key and type, never its preview. No
// reference (nil) when it cannot be read; the worker then says it could not hear it.
func audioRef(key json.RawMessage, audio json.RawMessage) (int, json.RawMessage) {
	var a map[string]json.RawMessage
	if json.Unmarshal(audio, &a) != nil {
		return 0, nil
	}
	var secs int
	if v, ok := a["seconds"]; ok {
		var n json.Number
		if json.Unmarshal(v, &n) == nil {
			if i, err := n.Int64(); err == nil && i >= 0 && i < 1<<20 {
				secs = int(i)
			}
		}
	}
	keep := map[string]json.RawMessage{}
	for _, f := range []string{"url", "directPath", "mediaKey", "mimetype", "fileEncSha256", "fileSha256", "fileLength", "seconds", "ptt", "mediaKeyTimestamp"} {
		if v, ok := a[f]; ok {
			keep[f] = v
		}
	}
	if _, ok := keep["mediaKey"]; !ok || len(key) == 0 {
		return secs, nil
	}
	ref, err := json.Marshal(map[string]any{"key": key, "message": map[string]any{"audioMessage": keep}})
	if err != nil || len(ref) > domain.MaxMediaRef {
		return secs, nil
	}
	return secs, ref
}

// jidKind names the kind of a WhatsApp address without its number (for the logs).
func jidKind(jid string) string {
	if jid == "" {
		return "none"
	}
	_, domain, ok := strings.Cut(jid, "@")
	if !ok {
		return "bare"
	}
	return domain
}
