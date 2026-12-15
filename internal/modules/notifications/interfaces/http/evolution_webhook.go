package httpapi

// Evolution API webhook (W2, ADR-0038): the answers to the reply buttons of the WhatsApp messages
// sent through Evolution. Internal: only Evolution calls it, over the whatsapp Docker network,
// with the shared secret in X-Booka-Webhook-Token (Caddy answers 404 to it from the internet).
// Each answer becomes the same item as a button of Meta's webhook (T7.5): stored once, queued and
// applied by the worker with the single-use token and the sender's number. Nothing of the body is
// logged: it carries the customer's number, name and Evolution's own API key.

import (
	"crypto/subtle"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"strings"

	"github.com/lhbotero1985/booking-platform-backend/internal/modules/notifications/domain"
	"github.com/lhbotero1985/booking-platform-backend/internal/platform/httpx"
)

// CodeInvalidWebhookToken means the call does not carry the shared secret.
const CodeInvalidWebhookToken = "INVALID_WEBHOOK_TOKEN" //nolint:gosec // an error code, not a credential

// EvolutionWebhookHeader carries the shared secret (the worker configures it in Evolution).
const EvolutionWebhookHeader = "X-Booka-Webhook-Token"

// EvolutionWebhookConfig enables the webhook; an empty Token disables it (404). Instance, when
// set, is the only Evolution instance whose events are accepted.
type EvolutionWebhookConfig struct {
	Token    string
	Instance string
}

// EvolutionWebhook serves POST /webhooks/evolution.
type EvolutionWebhook struct {
	svc    WebhookService
	cfg    EvolutionWebhookConfig
	logger *slog.Logger
}

// NewEvolutionWebhook builds the handler.
func NewEvolutionWebhook(svc WebhookService, cfg EvolutionWebhookConfig, logger *slog.Logger) *EvolutionWebhook {
	return &EvolutionWebhook{svc: svc, cfg: cfg, logger: logger}
}

// Routes registers the endpoint.
func (h *EvolutionWebhook) Routes(rt *httpx.Router) {
	rt.HandleFunc("POST /webhooks/evolution", h.receive)
}

// maxEvolutionBody bounds what is read: a button answer is a few KB. Bigger events (media) are
// not answers and are acknowledged without reading them, so Evolution does not retry them.
const maxEvolutionBody = 256 << 10

func (h *EvolutionWebhook) receive(w http.ResponseWriter, r *http.Request) {
	if h.cfg.Token == "" {
		httpx.WriteProblem(w, r, httpx.NewProblem(http.StatusNotFound, httpx.CodeNotFound, ""))
		return
	}
	if subtle.ConstantTimeCompare([]byte(r.Header.Get(EvolutionWebhookHeader)), []byte(h.cfg.Token)) != 1 {
		h.logger.WarnContext(r.Context(), "evolution webhook with an invalid token",
			slog.String("request_id", httpx.RequestIDFrom(r.Context())))
		httpx.WriteProblem(w, r, httpx.NewProblem(http.StatusUnauthorized, CodeInvalidWebhookToken, "invalid token"))
		return
	}
	body, err := io.ReadAll(io.LimitReader(r.Body, maxEvolutionBody+1))
	if err != nil {
		httpx.WriteProblem(w, r, httpx.NewProblem(http.StatusBadRequest, httpx.CodeInvalidRequest, ""))
		return
	}
	if len(body) > maxEvolutionBody {
		w.WriteHeader(http.StatusOK)
		return
	}
	items, err := ParseEvolutionWebhook(body, h.cfg.Instance)
	if err != nil {
		httpx.WriteProblem(w, r, httpx.NewProblem(http.StatusBadRequest, httpx.CodeInvalidRequest, "invalid payload"))
		return
	}
	if err := h.svc.ReceiveWebhook(r.Context(), items); err != nil {
		h.logger.ErrorContext(r.Context(), "evolution webhook failed",
			slog.String("request_id", httpx.RequestIDFrom(r.Context())), slog.String("error", err.Error()))
		httpx.WriteProblem(w, r, httpx.NewProblem(http.StatusInternalServerError, httpx.CodeInternal, "")) // Evolution retries
		return
	}
	w.WriteHeader(http.StatusOK)
}

// The part of Evolution's event that matters: a new message answering a button.
type evolutionEvent struct {
	Event    string `json:"event"`
	Instance string `json:"instance"`
	Data     struct {
		Key struct {
			ID           string `json:"id"`
			FromMe       bool   `json:"fromMe"`
			RemoteJid    string `json:"remoteJid"`
			RemoteJidAlt string `json:"remoteJidAlt"`
			SenderPn     string `json:"senderPn"`
		} `json:"key"`
		Message struct {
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
		} `json:"message"`
	} `json:"data"`
}

// ParseEvolutionWebhook extracts the answer to a reply button. Everything else (other events, the
// messages we send, texts the customer writes, groups, another instance) gives no item.
func ParseEvolutionWebhook(body []byte, instance string) ([]domain.WebhookItem, error) {
	var e evolutionEvent
	if err := json.Unmarshal(body, &e); err != nil {
		return nil, err
	}
	k := e.Data.Key
	if !strings.EqualFold(strings.ReplaceAll(e.Event, "_", "."), "messages.upsert") || k.FromMe ||
		(instance != "" && e.Instance != instance) || k.ID == "" || len(k.ID) > 200 {
		return nil, nil
	}
	from := phoneOf(k.RemoteJid, k.RemoteJidAlt, k.SenderPn)
	payload := selectedButton(e)
	if from == "" || payload == "" || len(payload) > 256 {
		return nil, nil
	}
	return []domain.WebhookItem{{Kind: domain.WebhookButton, EventID: "evolution:" + k.ID, From: "+" + from, Payload: payload}}, nil
}

// phoneOf is the number of the first individual chat id (<digits>@s.whatsapp.net): WhatsApp may
// address the chat by its LID and give the number as the alternative.
func phoneOf(jids ...string) string {
	for _, j := range jids {
		if n, ok := strings.CutSuffix(j, "@s.whatsapp.net"); ok {
			n, _, _ = strings.Cut(n, ":") // device suffix
			if digits(n) {
				return n
			}
		}
	}
	return ""
}

func selectedButton(e evolutionEvent) string {
	m := e.Data.Message
	switch {
	case m.ButtonsResponseMessage != nil:
		return m.ButtonsResponseMessage.SelectedButtonID
	case m.TemplateButtonReplyMessage != nil:
		return m.TemplateButtonReplyMessage.SelectedID
	case m.InteractiveResponseMessage != nil && m.InteractiveResponseMessage.NativeFlowResponseMessage != nil:
		var p struct {
			ID string `json:"id"`
		}
		if json.Unmarshal([]byte(m.InteractiveResponseMessage.NativeFlowResponseMessage.ParamsJSON), &p) == nil {
			return p.ID
		}
	}
	return ""
}
