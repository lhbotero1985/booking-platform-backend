// Package notice sends the subscription notices to the owners of a business by email (ADR-0025):
// demo ending, charge failed, down to Booka Gratis, renewal canceled and inactivity.
package notice

import (
	"bytes"
	"context"
	"fmt"
	"html/template"
	"time"

	"github.com/google/uuid"

	identity "github.com/lhbotero1985/booking-platform-backend/internal/modules/identity/contract"
	"github.com/lhbotero1985/booking-platform-backend/internal/modules/subscriptions/application"
)

// Mailer sends one email.
type Mailer interface {
	SendMessage(ctx context.Context, to, subject, text, html string) error
}

// Business is what a notice shows of the business.
type Business struct {
	Name     string
	TimeZone string
}

// Businesses reads the business of a notice (found false: it no longer exists).
type Businesses func(ctx context.Context, businessID uuid.UUID) (b Business, found bool, err error)

// Sender implements the worker's NoticeSender.
type Sender struct {
	Owners     identity.OwnerEmails
	Businesses Businesses
	Mailer     Mailer
	// PortalURL is the owners' portal (the button of every notice).
	PortalURL string
}

// Message is a notice in Spanish (the language of the users).
type Message struct {
	Subject, Title, Body, Button string
}

// Build returns the notice of kind about date (shown in the business's time zone).
func Build(kind string, b Business, date time.Time) (Message, error) {
	loc, err := time.LoadLocation(b.TimeZone)
	if err != nil {
		loc = time.UTC
	}
	d, n := spanishDate(date.In(loc)), b.Name
	switch kind {
	case application.NoticeTrialEnding:
		return Message{
			Subject: "La demo de " + n + " termina el " + d,
			Title:   "Tu demo termina pronto",
			Body: "La demo gratis de " + n + " termina el " + d + ". Después pasará a Booka Gratis: sigue visible con hasta 50 " +
				"reservas en línea al mes y un especialista, sin avisos por WhatsApp ni asistente. Elige un plan para conservar todo.",
			Button: "Elegir un plan",
		}, nil
	case application.NoticePaymentFailed:
		return Message{
			Subject: "No pudimos cobrar la renovación de " + n,
			Title:   "No pudimos cobrar tu plan",
			Body: "El cobro de la renovación de " + n + " no se pudo hacer. Tu negocio sigue visible y lo intentaremos de nuevo el " +
				d + ". Revisa tu tarjeta o paga desde el portal.",
			Button: "Revisar mi pago",
		}, nil
	case application.NoticeExpired: // phase PG: the business went down to Booka Gratis
		return Message{
			Subject: n + " pasó a Booka Gratis",
			Title:   "Tu negocio pasó a Booka Gratis",
			Body: n + " sigue visible y conserva sus datos. Con Booka Gratis recibe hasta 50 reservas en línea al mes, con un " +
				"especialista activo y correos de confirmación, sin avisos por WhatsApp ni asistente. Elige un plan para recuperar todo.",
			Button: "Ver los planes",
		}, nil
	case application.NoticeRenewalCanceled:
		return Message{
			Subject: "Cancelaste la renovación de " + n,
			Title:   "Cancelaste la renovación automática",
			Body: "Tu plan de " + n + " sigue activo hasta el " + d + " y no se te volverá a cobrar. Después tu negocio pasará a " +
				"Booka Gratis. Si cambias de opinión, puedes reanudar la renovación desde el portal antes de esa fecha.",
			Button: "Ver mi suscripción",
		}, nil
	case application.NoticeInactive: // phase PG (PG-B6): 6 months without a member entering
		return Message{
			Subject: n + " lleva 6 meses sin actividad en Booka",
			Title:   "Tu negocio lleva 6 meses sin actividad",
			Body: "Hace 6 meses nadie de " + n + " entra a Booka. Si nadie entra antes del " + d + ", el negocio se " +
				"archivará: dejará de aparecer en la búsqueda y su página no estará disponible. No se borra nada: basta con " +
				"entrar a Booka para que vuelva a estar visible.",
			Button: "Entrar a Booka",
		}, nil
	case application.NoticeDeletionWarning:
		return Message{
			Subject: "Los datos de " + n + " se eliminarán el " + d,
			Title:   "Tus datos se eliminarán",
			Body: "Si no pagas un plan antes del " + d + ", se eliminarán de forma definitiva " + n +
				" y sus servicios, especialistas, citas y clientes.",
			Button: "Pagar un plan",
		}, nil
	default:
		return Message{}, fmt.Errorf("notice: unknown kind %q", kind)
	}
}

// SendNotice implements the worker's NoticeSender: one email to each active OWNER. A business
// that no longer exists or has no owners sends nothing.
func (s Sender) SendNotice(ctx context.Context, businessID uuid.UUID, kind string, date time.Time) error {
	b, found, err := s.Businesses(ctx, businessID)
	if err != nil || !found {
		return err
	}
	m, err := Build(kind, b, date)
	if err != nil {
		return err
	}
	owners, err := s.Owners.OwnerEmails(ctx, businessID)
	if err != nil {
		return err
	}
	var html bytes.Buffer
	if err := page.Execute(&html, struct {
		Message
		URL string
	}{m, s.PortalURL}); err != nil {
		return err
	}
	text := m.Body + "\n\n" + m.Button + ": " + s.PortalURL + "\n"
	for _, to := range owners {
		if err := s.Mailer.SendMessage(ctx, to, m.Subject, text, html.String()); err != nil {
			return err
		}
	}
	return nil
}

var page = template.Must(template.New("notice").Parse(`<!doctype html>
<html lang="es"><head><meta charset="utf-8"><title>{{.Subject}}</title></head>
<body style="margin:0;background:#F8FAFC;font-family:Arial,Helvetica,sans-serif;color:#111827;">
<div style="max-width:520px;margin:0 auto;padding:24px 16px;">
<h1 style="font-size:20px;">{{.Title}}</h1>
<p style="font-size:15px;line-height:1.5;">{{.Body}}</p>
<p><a href="{{.URL}}" style="display:inline-block;background:#7C3AED;color:#fff;text-decoration:none;padding:12px 20px;border-radius:8px;font-weight:bold;">{{.Button}}</a></p>
<p style="font-size:12px;color:#6B7280;">Booka · Recibes este correo porque eres dueño de este negocio.</p>
</div></body></html>`))

var months = [...]string{"enero", "febrero", "marzo", "abril", "mayo", "junio", "julio", "agosto", "septiembre", "octubre", "noviembre", "diciembre"}

// spanishDate formats "5 de diciembre de 2026".
func spanishDate(t time.Time) string {
	return fmt.Sprintf("%d de %s de %d", t.Day(), months[t.Month()-1], t.Year())
}
