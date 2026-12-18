// Package whatsapp sends notification messages through the WhatsApp Cloud API of Meta (T7.2,
// notifications.md §3) with the shared Graph client (internal/platform/meta, ADR-0041 §4).
// Business-initiated messages are approved templates only.
//
// Secrets: the access token travels only in the Authorization header; it is never logged and
// never part of an error. Errors carry Meta's numeric code and trace id, not Meta's text (which
// may quote the recipient).
package whatsapp

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strconv"

	"github.com/lhbotero1985/booking-platform-backend/internal/modules/notifications/application"
	"github.com/lhbotero1985/booking-platform-backend/internal/platform/meta"
)

// Config of the client.
type Config struct {
	BaseURL       string // https://graph.facebook.com
	GraphVersion  string // v23.0
	PhoneNumberID string
	AccessToken   string
	// HTTPClient defaults to a client with a 15-second timeout.
	HTTPClient *http.Client
}

// Client implements application.Sender for the WHATSAPP channel.
type Client struct {
	c             *meta.Client
	phoneNumberID string
}

// New builds the client.
func New(cfg Config) *Client {
	return &Client{
		c:             meta.New(meta.Config{BaseURL: cfg.BaseURL, GraphVersion: cfg.GraphVersion, AccessToken: cfg.AccessToken, HTTPClient: cfg.HTTPClient}),
		phoneNumberID: cfg.PhoneNumberID,
	}
}

// The message shapes are the shared client's.
type (
	sendRequest = meta.Message
	templateRef = meta.Template
	language    = meta.Language
	component   = meta.Component
	parameter   = meta.Parameter
)

// Send implements application.Sender: it sends the template of the message kind to m.To and
// returns Meta's message id (wamid).
func (c *Client) Send(ctx context.Context, m application.Outgoing) (string, error) {
	t, ok := templateFor(m.Kind)
	if !ok {
		return "", &application.DeliveryError{Code: "TEMPLATE_MISSING", Permanent: true, Err: fmt.Errorf("whatsapp: no template for %s", m.Kind)}
	}
	ref := t.ref(m.Content)
	for i, p := range m.ButtonPayloads {
		ref.Components = append(ref.Components, component{
			Type: "button", SubType: "quick_reply", Index: strconv.Itoa(i), Parameters: []parameter{{Type: "payload", Payload: p}},
		})
	}
	msg := meta.NewMessage(m.To, "template")
	msg.Template = &ref
	return c.send(ctx, msg)
}

// SendText implements application.TextSender: a free-text answer, allowed within 24 hours of the
// customer's last message.
func (c *Client) SendText(ctx context.Context, to, text string) (string, error) {
	msg := meta.NewMessage(to, "text")
	msg.Text = &meta.Text{Body: text}
	return c.send(ctx, msg)
}

func (c *Client) send(ctx context.Context, msg sendRequest) (string, error) {
	id, err := c.c.Send(ctx, c.phoneNumberID, msg)
	var e *meta.Error
	if errors.As(err, &e) {
		return "", &application.DeliveryError{Code: e.Code, Permanent: e.Permanent, Err: e}
	}
	return id, err
}
