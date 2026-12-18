// Package gateway adapts the Evolution API client (internal/platform/evolution) to the
// assistant's application.Gateway: each business's instance, its webhook pointed at Booka with
// the assistant's own secret, and the replies.
package gateway

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	"github.com/lhbotero1985/booking-platform-backend/internal/modules/assistant/application"
	"github.com/lhbotero1985/booking-platform-backend/internal/modules/assistant/domain"
	"github.com/lhbotero1985/booking-platform-backend/internal/platform/evolution"
)

// WebhookHeader carries the secret of the assistant's webhook.
const WebhookHeader = "X-Booka-Webhook-Token"

// Config of the adapter.
type Config struct {
	// WebhookURL is where Evolution posts the instances' events
	// (http://booka-api:8080/webhooks/evolution/assistant) and WebhookToken its secret.
	WebhookURL, WebhookToken string
}

// Gateway implements application.Gateway.
type Gateway struct {
	c   *evolution.Client
	cfg Config
}

// New builds the adapter.
func New(c *evolution.Client, cfg Config) *Gateway { return &Gateway{c: c, cfg: cfg} }

// CreateInstance implements application.Gateway.
func (g *Gateway) CreateInstance(ctx context.Context, name string) error {
	if err := g.c.CreateInstance(ctx, name); err != nil && !evolution.IsCode(err, evolution.CodeAlreadyExists) {
		return err
	}
	return nil
}

// Connect implements application.Gateway.
func (g *Gateway) Connect(ctx context.Context, name, number string) (application.GatewayLink, error) {
	l, err := g.c.Connect(ctx, name, number)
	return application.GatewayLink{QR: l.QR, PairingCode: l.PairingCode}, err
}

// FetchInstance implements application.Gateway: the number Evolution saved and the live state of
// the connection. The saved state is not enough: when Evolution gives up reconnecting an
// instance it may leave "connecting" saved while it is closed (found on QA, 2026-12-17).
func (g *Gateway) FetchInstance(ctx context.Context, name string) (application.GatewayInstance, error) {
	in, err := g.c.FetchInstance(ctx, name)
	if err == nil {
		var state string
		if state, err = g.c.ConnectionState(ctx, name); err == nil && state != in.State {
			in.State = state
			if state != evolution.StateOpen {
				in.Phone = ""
			}
		}
	}
	if evolution.IsCode(err, evolution.CodeNotFound) {
		return application.GatewayInstance{}, application.ErrNotFound
	}
	if err != nil {
		return application.GatewayInstance{}, err
	}
	return application.GatewayInstance{Name: in.Name, State: in.State, Phone: in.Phone}, nil
}

// ResetWait is how long ResetInstance waits between attempts to create the instance again, and
// ResetAttempts how many it makes: Evolution frees the name a moment after the delete answers.
var (
	ResetWait     = 500 * time.Millisecond
	ResetAttempts = 30
)

// ResetInstance implements application.Gateway: the instance is deleted and created again.
func (g *Gateway) ResetInstance(ctx context.Context, name string) error {
	if err := g.c.DeleteInstance(ctx, name); err != nil {
		return err
	}
	for i := 1; ; i++ {
		err := g.c.CreateInstance(ctx, name)
		if !evolution.IsCode(err, evolution.CodeAlreadyExists) || i == ResetAttempts {
			return err
		}
		t := time.NewTimer(ResetWait)
		select {
		case <-ctx.Done():
			t.Stop()
			return ctx.Err()
		case <-t.C:
		}
	}
}

// ListInstances implements application.Gateway.
func (g *Gateway) ListInstances(ctx context.Context) ([]application.GatewayInstance, error) {
	list, err := g.c.ListInstances(ctx)
	out := make([]application.GatewayInstance, 0, len(list))
	for _, in := range list {
		out = append(out, application.GatewayInstance{Name: in.Name, State: in.State, Phone: in.Phone})
	}
	return out, err
}

// SetWebhook implements application.Gateway.
func (g *Gateway) SetWebhook(ctx context.Context, name string) error {
	return g.c.SetWebhook(ctx, name, g.cfg.WebhookURL, WebhookHeader, g.cfg.WebhookToken)
}

// Logout implements application.Gateway.
func (g *Gateway) Logout(ctx context.Context, name string) error { return g.c.Logout(ctx, name) }

// DeleteInstance implements application.Gateway.
func (g *Gateway) DeleteInstance(ctx context.Context, name string) error {
	return g.c.DeleteInstance(ctx, name)
}

// SendText implements application.Gateway.
func (g *Gateway) SendText(ctx context.Context, name, to, text string) (string, error) {
	return g.c.SendText(ctx, name, to, text)
}

// SendButtons implements application.Gateway.
func (g *Gateway) SendButtons(ctx context.Context, name, to, title, text, footer string, buttons []domain.Button) (string, error) {
	btns := make([]evolution.Button, 0, len(buttons))
	for _, b := range buttons {
		btns = append(btns, evolution.Button{Label: b.Label, ID: b.ID})
	}
	return g.c.SendButtons(ctx, name, to, title, text, footer, btns)
}

// DownloadAudio implements application.Gateway (BOT2a).
func (g *Gateway) DownloadAudio(ctx context.Context, name string, media json.RawMessage) (application.Audio, error) {
	m, err := g.c.DownloadMedia(ctx, name, media)
	if err != nil {
		return application.Audio{}, err
	}
	return application.Audio{Data: m.Data, MIME: m.MIMEType}, nil
}

// Permanent implements application.Gateway.
func (g *Gateway) Permanent(err error) bool {
	var e *evolution.Error
	return errors.As(err, &e) && e.Permanent()
}

// Code implements application.Gateway.
func (g *Gateway) Code(err error) string {
	var e *evolution.Error
	switch {
	case err == nil:
		return ""
	case errors.As(err, &e):
		return e.Code
	case errors.Is(err, context.DeadlineExceeded):
		return "TIMEOUT"
	}
	return "ERROR"
}
