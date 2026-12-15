package evolution

import (
	"net/url"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/lhbotero1985/booking-platform-backend/internal/modules/notifications/application"
	"github.com/lhbotero1985/booking-platform-backend/internal/modules/notifications/domain"
)

// Text is the message of a kind (W1). The wording follows the Meta templates approved by the user
// on 2026-11-25 (notifications.md §9), with "especialista" (P42). Without templates nor buttons,
// the customer's links (confirm, reschedule, cancel) go in the text. false when the kind has no
// WhatsApp message.
func Text(m application.Outgoing, cfg Config) (string, bool) {
	c := m.Content
	name, biz, svc, pro, when := clean(c.CustomerName), clean(c.BusinessName), clean(c.ServiceName), clean(c.ProfessionalName), c.WhenES()
	var b strings.Builder
	switch m.Kind {
	case domain.KindCreated:
		b.WriteString("Hola " + name + ", tu cita en *" + biz + "* quedó agendada.\n\n")
		details(&b, svc, pro, when)
	case domain.KindCreatedByBusiness:
		b.WriteString("Hola " + name + ", *" + biz + "* te agendó una cita.\n\n")
		details(&b, svc, pro, when)
	case domain.KindRescheduled:
		b.WriteString("Hola " + name + ", tu cita de " + svc + " en *" + biz + "* cambió de horario.\n\n")
		b.WriteString("Nueva fecha: " + when + "\nCon: " + pro + "\n")
	case domain.KindReassigned:
		b.WriteString("Hola " + name + ", tu cita de " + svc + " en *" + biz + "* del " + when + " ahora será con " + pro + ".\n")
	case domain.KindReminder:
		b.WriteString("Hola " + name + ", te recordamos tu cita de " + svc + " en *" + biz + "*.\n\n")
		b.WriteString("Fecha: " + when + "\nCon: " + pro + "\n")
	case domain.KindCancelled:
		reason := clean(c.CancelReason)
		if reason == "-" {
			reason = "Sin motivo indicado"
		}
		b.WriteString("Hola " + name + ", *" + biz + "* canceló tu cita de " + svc + " del " + when + ".\n\n")
		b.WriteString("Motivo: " + reason + "\n\nSi quieres, puedes agendar otra desde la app.\n")
	default:
		return "", false
	}
	if lines := links(m.Links, c, cfg); len(lines) > 0 {
		b.WriteString("\n" + strings.Join(lines, "\n") + "\n")
	}
	if m.Kind == domain.KindCreatedByBusiness && cfg.LinksBaseURL != "" {
		b.WriteString("\nDescarga la app: " + strings.TrimRight(cfg.LinksBaseURL, "/") + "/app\n")
	}
	b.WriteString("\n_Este número solo envía avisos de tus citas de Booka y no lee respuestas._")
	return b.String(), true
}

func details(b *strings.Builder, svc, pro, when string) {
	b.WriteString("Servicio: " + svc + "\nCon: " + pro + "\nFecha: " + when + "\n")
}

// links are the customer's single-use links, one per line, with the business's cut-offs.
func links(ls map[domain.Action]string, c domain.Content, cfg Config) []string {
	if len(ls) == 0 || cfg.LinksBaseURL == "" {
		return nil
	}
	base := strings.TrimRight(cfg.LinksBaseURL, "/")
	link := func(path, tok string) string { return base + path + "?token=" + url.QueryEscape(tok) }
	var out []string
	if tok := ls[domain.ActionConfirm]; tok != "" {
		out = append(out, "✅ Confirmar tu cita: "+link("/citas/confirmar", tok))
	}
	if tok := ls[domain.ActionReschedule]; tok != "" {
		u := link("/citas/reagendar", tok)
		if cfg.RescheduleURL != "" { // the frontend's page, when it exists
			u = strings.TrimRight(cfg.RescheduleURL, "?") + "?token=" + url.QueryEscape(tok)
		}
		out = append(out, "🔄 Cambiar la hora: "+u)
	}
	if tok := ls[domain.ActionCancel]; tok != "" {
		out = append(out, "❌ Cancelar tu cita: "+link("/citas/cancelar", tok))
		out = append(out, cutoff(c.CancelCutoffHours))
	}
	return out
}

func cutoff(h int) string {
	switch h {
	case 0:
		return "Puedes cancelar en cualquier momento antes de la hora." //nolint:misspell // Spanish
	case 1:
		return "Puedes cancelar hasta 1 hora antes."
	}
	return "Puedes cancelar hasta " + strconv.Itoa(h) + " horas antes."
}

// maxValue bounds one value of the text (names, service, reason).
const maxValue = 120

// clean makes a value safe for the text: one line, no runs of spaces, no WhatsApp formatting
// marks (a name cannot bold or strike the rest of the message), bounded, never empty.
func clean(s string) string {
	s = strings.Map(func(r rune) rune {
		switch r {
		case '*', '_', '~', '`':
			return -1
		}
		return r
	}, s)
	s = strings.Join(strings.Fields(s), " ")
	if utf8.RuneCountInString(s) > maxValue {
		r := []rune(s)
		s = strings.TrimSpace(string(r[:maxValue-1])) + "…"
	}
	if s == "" {
		return "-"
	}
	return s
}
