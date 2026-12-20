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
	var b strings.Builder
	if !body(&b, m) {
		return "", false
	}
	if lines := links(m.Links, m.Content, cfg); len(lines) > 0 {
		b.WriteString("\n" + strings.Join(lines, "\n") + "\n")
	}
	appLink(&b, m, cfg)
	b.WriteString("\n_Este número solo envía avisos de tus citas de Booka y no lee respuestas._")
	return b.String(), true
}

// ButtonsFooter is the footer of a message with reply buttons (W2).
const ButtonsFooter = "Booka · Toca un botón para responder"

// ButtonsText is the title and body of a message with reply buttons (W2): the same words as Text,
// the customer's actions go in the buttons instead of links. false when the kind has no WhatsApp
// message.
func ButtonsText(m application.Outgoing, cfg Config) (title, text string, ok bool) {
	title, ok = titles[m.Kind]
	var b strings.Builder
	if !ok || !body(&b, m) {
		return "", "", false
	}
	if m.Links[domain.ActionCancel] != "" {
		b.WriteString("\n" + cutoff(m.Content.CancelCutoffHours) + "\n")
	}
	appLink(&b, m, cfg)
	return title, strings.TrimRight(b.String(), "\n"), true
}

var titles = map[domain.Kind]string{
	domain.KindCreated:           "Cita agendada",
	domain.KindCreatedByBusiness: "Nueva cita",
	domain.KindRescheduled:       "Cita reprogramada",
	domain.KindReassigned:        "Cambio de especialista",
	domain.KindReminder:          "Recordatorio de cita",
	domain.KindCancelled:         "Cita cancelada",
	domain.KindLoyaltyReward:     "Ganaste un servicio gratis",
	domain.KindWaitlistSlot:      "Se liberó un horario",
}

// Button is a reply button: its label and the single-use code it answers with.
type Button struct {
	Label, ID string
}

// Buttons are the reply buttons of the customer's actions, in a fixed order (W2). Empty when the
// message has none (cancellations, the professional's messages).
func Buttons(ls map[domain.Action]string) []Button {
	var out []Button
	for _, a := range []struct {
		action domain.Action
		label  string
	}{{domain.ActionConfirm, "✅ Confirmar"}, {domain.ActionReschedule, "🔄 Cambiar hora"}, {domain.ActionCancel, "❌ Cancelar"}} {
		if tok := ls[a.action]; tok != "" {
			out = append(out, Button{Label: a.label, ID: tok})
		}
	}
	return out
}

// RescheduleLink is the reschedule page of a single-use code: the frontend's page when it exists,
// the API's otherwise.
func RescheduleLink(cfg Config, tok string) string {
	if cfg.RescheduleURL != "" {
		return strings.TrimRight(cfg.RescheduleURL, "?") + "?token=" + url.QueryEscape(tok)
	}
	return strings.TrimRight(cfg.LinksBaseURL, "/") + "/citas/reagendar?token=" + url.QueryEscape(tok)
}

func appLink(b *strings.Builder, m application.Outgoing, cfg Config) {
	if m.Kind == domain.KindLoyaltyReward || m.Kind == domain.KindWaitlistSlot {
		if u := m.Content.BookingPage(cfg.BusinessPageBaseURL); u != "" {
			b.WriteString("\nReserva aquí: " + u + "\n")
		}
	}
	if m.Kind == domain.KindWaitlistSlot {
		b.WriteString("\nSi ya no lo necesitas, puedes salir de la lista de espera desde la app de Booka.\n")
	}
	if m.Kind == domain.KindCreatedByBusiness && cfg.LinksBaseURL != "" {
		b.WriteString("\nDescarga la app: " + strings.TrimRight(cfg.LinksBaseURL, "/") + "/app\n")
	}
}

// body writes what the message says about the appointment; false when the kind has none.
func body(b *strings.Builder, m application.Outgoing) bool {
	c := m.Content
	name, biz, svc, pro, when := clean(c.CustomerName), clean(c.BusinessName), clean(c.ServiceName), clean(c.ProfessionalName), c.WhenES()
	switch m.Kind {
	case domain.KindCreated:
		b.WriteString("Hola " + name + ", tu cita en *" + biz + "* quedó agendada.\n\n")
		details(b, svc, pro, when)
	case domain.KindCreatedByBusiness:
		b.WriteString("Hola " + name + ", *" + biz + "* te agendó una cita.\n\n")
		details(b, svc, pro, when)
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
	case domain.KindLoyaltyReward: // FID-5, approved by the user on 2026-12-19 (P81)
		b.WriteString("¡Hola " + name + "! Completaste tu tarjeta de sellos en *" + biz + "* y ganaste un servicio gratis 🎉\n\n") //nolint:misspell // Spanish
		b.WriteString("Resérvalo cuando quieras: al agendar, elige «Usar mi premio».\n")
	case domain.KindWaitlistSlot: // LE-3 (ADR-0044)
		b.WriteString("Hola " + name + ", se liberó un horario que estabas esperando en *" + biz + "*.\n\n")
		details(b, svc, pro, when)
		b.WriteString("\nTambién avisamos a otras personas de la lista de espera: si te sirve, resérvalo pronto.\n")
	default:
		return false
	}
	return true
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
		out = append(out, "🔄 Cambiar la hora: "+RescheduleLink(cfg, tok))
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
