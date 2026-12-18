// Package notice tells the team of a business by email that a customer of its WhatsApp assistant
// waits for a person (BOT4, ADR-0039 §6). The email carries no phone number nor message: the team
// reads the conversation in Booka's inbox.
package notice

import (
	"bytes"
	"context"
	"html/template"
	"strings"

	"github.com/google/uuid"

	identity "github.com/lhbotero1985/booking-platform-backend/internal/modules/identity/contract"
)

// Mailer sends one email.
type Mailer interface {
	SendMessage(ctx context.Context, to, subject, text, html string) error
}

// Team reads the emails of the members of a business.
type Team interface {
	MemberEmails(ctx context.Context, businessID uuid.UUID, roles ...identity.Role) ([]string, error)
}

// Recipients are the members told: the ones who see the whole agenda (owners, reception and
// assistants). Professionals see the inbox in the portal; an email for every chat of the
// business would be noise for them.
var Recipients = identity.RolesWholeAgenda

// Sender implements the assistant's application.TeamNotifier.
type Sender struct {
	Team   Team
	Mailer Mailer
	// PortalURL is the web of the businesses; the inbox is PortalURL/b/<business>/whatsapp.
	PortalURL string
}

// Message is the email.
type Message struct {
	Subject, Title, Body, Button, URL string
}

// Build returns the email for a business.
func Build(businessID uuid.UUID, businessName, portalURL string) Message {
	n := strings.Join(strings.Fields(businessName), " ")
	if n == "" {
		n = "tu negocio"
	}
	return Message{
		Subject: "Un cliente quiere hablar con una persona · " + n,
		Title:   "Un cliente te espera en WhatsApp",
		Body: "Un cliente pidió hablar con una persona en el WhatsApp de " + n + ". El asistente ya no le responde: " +
			"tómalo y contéstale desde la bandeja de Booka. Cuando termines, devuélvelo al asistente.",
		Button: "Abrir la bandeja",
		URL:    strings.TrimRight(portalURL, "/") + "/b/" + businessID.String() + "/whatsapp",
	}
}

// HandoffWaiting implements application.TeamNotifier: one email to each recipient. A business
// without recipients sends nothing.
func (s Sender) HandoffWaiting(ctx context.Context, businessID uuid.UUID, businessName string) error {
	to, err := s.Team.MemberEmails(ctx, businessID, Recipients...)
	if err != nil || len(to) == 0 {
		return err
	}
	m := Build(businessID, businessName, s.PortalURL)
	var html bytes.Buffer
	if err := page.Execute(&html, m); err != nil {
		return err
	}
	text := m.Body + "\n\n" + m.Button + ": " + m.URL + "\n"
	for _, addr := range to {
		if err := s.Mailer.SendMessage(ctx, addr, m.Subject, text, html.String()); err != nil {
			return err
		}
	}
	return nil
}

var page = template.Must(template.New("handoff").Parse(`<!doctype html>
<html lang="es"><head><meta charset="utf-8"><title>{{.Subject}}</title></head>
<body style="margin:0;background:#F8FAFC;font-family:Arial,Helvetica,sans-serif;color:#111827;">
<div style="max-width:520px;margin:0 auto;padding:24px 16px;">
<h1 style="font-size:20px;">{{.Title}}</h1>
<p style="font-size:15px;line-height:1.5;">{{.Body}}</p>
<p><a href="{{.URL}}" style="display:inline-block;background:#7C3AED;color:#fff;text-decoration:none;padding:12px 20px;border-radius:8px;font-weight:bold;">{{.Button}}</a></p>
<p style="font-size:12px;color:#6B7280;">Booka · Recibes este correo porque haces parte del equipo de este negocio.</p>
</div></body></html>`))
