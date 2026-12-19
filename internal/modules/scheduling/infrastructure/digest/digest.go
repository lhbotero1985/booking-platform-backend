// Package digest sends the daily notice of the appointments left open (FID-2, ADR-0043, P80) by
// email: to the professional's account or, when the professional has none, to the owners.
package digest

import (
	"bytes"
	"context"
	"fmt"
	"html/template"
	"strings"

	"github.com/google/uuid"

	"github.com/lhbotero1985/booking-platform-backend/internal/modules/scheduling/application"
)

// Mailer sends one email.
type Mailer interface {
	SendMessage(ctx context.Context, to, subject, text, html string) error
}

// Recipients finds who gets a notice: the professional's email ("" without an account) and the
// emails of the business's active owners.
type Recipients interface {
	ProfessionalEmail(ctx context.Context, businessID, professionalID uuid.UUID) (string, error)
	OwnerEmails(ctx context.Context, businessID uuid.UUID) ([]string, error)
}

// BusinessName reads the name of a business (found false: it no longer exists).
type BusinessName func(ctx context.Context, businessID uuid.UUID) (name string, found bool, err error)

// Sender implements application.DigestSender.
type Sender struct {
	Recipients Recipients
	Business   BusinessName
	Mailer     Mailer
	// PortalURL is the staff's portal (the button: the agenda).
	PortalURL string
}

// Message is the notice in Spanish.
type Message struct {
	Subject, Title, Intro, Outro, Button string
	Lines                                []string
}

// Build returns the notice of d for the business name.
func Build(d application.StaffDigest, business string) Message {
	n := len(d.Appointments)
	what := fmt.Sprintf("%d citas de hoy siguen sin cerrar", n)
	if n == 1 {
		what = "1 cita de hoy sigue sin cerrar"
	}
	lines := make([]string, n)
	for i, a := range d.Appointments {
		lines[i] = a.Start.In(d.Location).Format("15:04") + " · " + a.CustomerName + " · " + a.ServiceName
	}
	return Message{
		Subject: "En " + business + ", " + what,
		Title:   "Tienes citas sin cerrar",
		Intro:   "En " + business + ", " + what + ":",
		Lines:   lines,
		Outro: "Márcalas como completadas o como «No asistió». Así tus clientes suman sus sellos de fidelización y tus " +
			"estadísticas quedan al día.",
		Button: "Cerrar mis citas",
	}
}

// SendStaffDigest implements application.DigestSender. A business that no longer exists or has
// nobody to tell sends nothing.
func (s Sender) SendStaffDigest(ctx context.Context, d application.StaffDigest) error {
	name, found, err := s.Business(ctx, d.BusinessID)
	if err != nil || !found {
		return err
	}
	to, err := s.Recipients.ProfessionalEmail(ctx, d.BusinessID, d.ProfessionalID)
	if err != nil {
		return err
	}
	recipients := []string{to}
	if to == "" {
		if recipients, err = s.Recipients.OwnerEmails(ctx, d.BusinessID); err != nil {
			return err
		}
	}
	m := Build(d, name)
	var html bytes.Buffer
	if err := page.Execute(&html, struct {
		Message
		URL string
	}{m, s.PortalURL}); err != nil {
		return err
	}
	text := m.Intro + "\n\n" + strings.Join(m.Lines, "\n") + "\n\n" + m.Outro + "\n\n" + m.Button + ": " + s.PortalURL + "\n"
	for _, r := range recipients {
		if err := s.Mailer.SendMessage(ctx, r, m.Subject, text, html.String()); err != nil {
			return err
		}
	}
	return nil
}

var page = template.Must(template.New("digest").Parse(`<!doctype html>
<html lang="es"><head><meta charset="utf-8"><title>{{.Subject}}</title></head>
<body style="margin:0;background:#F8FAFC;font-family:Arial,Helvetica,sans-serif;color:#111827;">
<div style="max-width:520px;margin:0 auto;padding:24px 16px;">
<h1 style="font-size:20px;">{{.Title}}</h1>
<p style="font-size:15px;line-height:1.5;">{{.Intro}}</p>
<ul style="font-size:15px;line-height:1.6;">{{range .Lines}}<li>{{.}}</li>{{end}}</ul>
<p style="font-size:15px;line-height:1.5;">{{.Outro}}</p>
<p><a href="{{.URL}}" style="display:inline-block;background:#7C3AED;color:#fff;text-decoration:none;padding:12px 20px;border-radius:8px;font-weight:bold;">{{.Button}}</a></p>
<p style="font-size:12px;color:#6B7280;">Booka · Recibes este correo porque atiendes citas en este negocio.</p>
</div></body></html>`))

var _ application.DigestSender = Sender{}
