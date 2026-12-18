package httpapi

// Meta's messages for the businesses' numbers served by the Cloud API (BOT7, ADR-0041 §3). The
// app has a single webhook (/webhooks/whatsapp, in notifications): it checks Meta's signature
// once and hands this receiver the changes of every number other than Booka's. Nothing of the
// body is logged: it carries the customer's number, name and words.

import (
	"context"
	"encoding/json"
	"log/slog"
	"strconv"
	"time"

	"github.com/lhbotero1985/booking-platform-backend/internal/modules/assistant/domain"
)

// MessageReceiver is what the Meta receiver does.
type MessageReceiver interface {
	ReceiveMessage(ctx context.Context, in domain.Inbound) error
}

// MetaReceiver passes the customers' messages of a Meta number to the assistant, which ignores
// a number it does not serve.
type MetaReceiver struct {
	svc    MessageReceiver
	logger *slog.Logger
}

// NewMetaReceiver builds the receiver.
func NewMetaReceiver(svc MessageReceiver, logger *slog.Logger) *MetaReceiver {
	return &MetaReceiver{svc: svc, logger: logger}
}

// ReceiveMeta implements the notifications webhook's NumberReceiver: an error makes Meta deliver
// again (each message is stored once per WhatsApp id).
func (r *MetaReceiver) ReceiveMeta(ctx context.Context, phoneNumberID string, body []byte) error {
	msgs, err := ParseMeta(phoneNumberID, body)
	if err != nil {
		// Signed by Meta: delivering it again would not make it readable.
		r.logger.WarnContext(ctx, "assistant meta changes unreadable")
		return nil //nolint:nilerr // acknowledged on purpose
	}
	for _, in := range msgs {
		if err := r.svc.ReceiveMessage(ctx, in); err != nil {
			return err
		}
	}
	return nil
}

type metaPayload struct {
	Entry []struct {
		Changes []struct {
			Field string `json:"field"`
			Value struct {
				Metadata struct {
					PhoneNumberID string `json:"phone_number_id"`
				} `json:"metadata"`
				Messages []metaMessage `json:"messages"`
			} `json:"value"`
		} `json:"changes"`
	} `json:"entry"`
}

type metaMessage struct {
	ID        string `json:"id"`
	From      string `json:"from"`
	Timestamp string `json:"timestamp"`
	Type      string `json:"type"`
	Text      *struct {
		Body string `json:"body"`
	} `json:"text"`
	Interactive *struct {
		Type        string `json:"type"`
		ButtonReply *struct {
			ID string `json:"id"`
		} `json:"button_reply"`
		ListReply *struct {
			ID string `json:"id"`
		} `json:"list_reply"`
	} `json:"interactive"`
	Button *struct {
		Payload string `json:"payload"`
	} `json:"button"`
	Audio *struct {
		ID string `json:"id"`
	} `json:"audio"`
}

// ParseMeta reads the customers' messages a Meta number received (field "messages"); delivery
// statuses, reactions, system messages and other numbers' changes are ignored.
func ParseMeta(phoneNumberID string, body []byte) ([]domain.Inbound, error) {
	var p metaPayload
	if err := json.Unmarshal(body, &p); err != nil {
		return nil, err
	}
	var out []domain.Inbound
	for _, e := range p.Entry {
		for _, c := range e.Changes {
			if c.Field != "messages" || c.Value.Metadata.PhoneNumberID != phoneNumberID {
				continue
			}
			for _, m := range c.Value.Messages {
				if in, ok := metaInbound(phoneNumberID, m); ok {
					out = append(out, in)
				}
			}
		}
	}
	return out, nil
}

func metaInbound(phoneNumberID string, m metaMessage) (domain.Inbound, bool) {
	if m.ID == "" || len(m.ID) > 200 || !digits(m.From) {
		return domain.Inbound{}, false
	}
	in := domain.Inbound{PhoneNumberID: phoneNumberID, WAMessageID: m.ID, From: "+" + m.From}
	if ts, err := strconv.ParseInt(m.Timestamp, 10, 64); err == nil && ts > 0 {
		in.SentAt = time.Unix(ts, 0).UTC()
	}
	switch m.Type {
	case "text":
		if m.Text == nil || m.Text.Body == "" {
			return domain.Inbound{}, false
		}
		in.Kind, in.Text = domain.KindText, m.Text.Body
	case "interactive":
		switch {
		case m.Interactive != nil && m.Interactive.ButtonReply != nil:
			in.Kind, in.Text = domain.KindButton, m.Interactive.ButtonReply.ID
		case m.Interactive != nil && m.Interactive.ListReply != nil:
			in.Kind, in.Text = domain.KindButton, m.Interactive.ListReply.ID
		default:
			in.Kind = domain.KindOther
		}
	case "button":
		if m.Button != nil {
			in.Kind, in.Text = domain.KindButton, m.Button.Payload
		}
	case "audio":
		in.Kind = domain.KindAudio
		if m.Audio != nil && m.Audio.ID != "" && len(m.Audio.ID) <= 200 {
			// The reference the Meta messenger downloads it with; Meta does not report its length:
			// the messenger reads it from the audio.
			in.Media, _ = json.Marshal(map[string]string{"id": m.Audio.ID})
		}
	case "reaction", "system", "unsupported", "request_welcome", "":
		return domain.Inbound{}, false
	default: // image, sticker, video, document, location, contacts…
		in.Kind = domain.KindOther
	}
	if in.Kind == domain.KindButton && (in.Text == "" || len(in.Text) > 100) {
		in.Kind, in.Text = domain.KindOther, ""
	}
	if in.Kind == "" {
		in.Kind = domain.KindOther
	}
	return in, true
}

// digits: a WhatsApp id of a person (the number without "+").
func digits(s string) bool {
	if len(s) < 8 || len(s) > 15 || s[0] == '0' {
		return false
	}
	for _, c := range s {
		if c < '0' || c > '9' {
			return false
		}
	}
	return true
}
