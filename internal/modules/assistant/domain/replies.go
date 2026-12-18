package domain

import (
	"strings"
	"unicode/utf8"
)

// Business is what the replies say about the business.
type Business struct {
	Name       string
	PublicURL  string // its page in Booka (services and booking); "" when unknown
	PrivacyURL string // Booka's privacy policy
}

// Reply is one outbound message: a text, optionally with reply buttons (title and footer go with
// the buttons).
type Reply struct {
	Kind    MessageKind
	Title   string
	Text    string
	Footer  string
	Buttons []Button
}

// PrivacyEmail is Booka's channel for the customers' data requests (assistant-plan.md §8).
const PrivacyEmail = "privacidad@booka.com.co"

// Notice is the privacy notice sent before the first answer to a number (version NoticeVersion,
// assistant-plan.md §8).
func Notice(b Business) Reply {
	n := clean(b.Name)
	var s strings.Builder
	s.WriteString("Hola 👋 Soy el asistente virtual de *" + n + "*. Te ayudo con información y para agendar, cambiar o cancelar citas.\n\n")
	s.WriteString("🔒 *" + n + "* es responsable de tus datos y Booka los trata por su cuenta. ") //nolint:misspell // Spanish
	s.WriteString("Para responderte, tus mensajes y audios los procesan proveedores de inteligencia artificial y transcripción, también fuera de Colombia. ")
	s.WriteString("Los audios no se guardan y la conversación se borra a los 90 días. ")
	s.WriteString("Puedes consultar, corregir o pedir que se borren tus datos escribiendo a *" + n + "* o a " + PrivacyEmail + ".")
	if b.PrivacyURL != "" {
		s.WriteString(" Política: " + b.PrivacyURL)
	}
	s.WriteString("\n\nSi sigues escribiendo, autorizas este tratamiento. Escribe *HUMANO* para hablar con una persona o *STOP* para que no te responda más.")
	return Reply{Kind: KindNotice, Text: s.String()}
}

// MenuFooter goes under the menu's buttons.
const MenuFooter = "Booka · Toca un botón o escribe 1, 2 o 3"

// Menu is the answer to anything the menu assistant does not understand: three buttons (the
// numbers work too, for phones that do not show buttons).
func Menu(b Business) Reply {
	return Reply{
		Kind:   KindMenu,
		Title:  clean(b.Name),
		Text:   "¿En qué te puedo ayudar?\n\n1️⃣ Servicios y agendar\n2️⃣ Mis citas\n3️⃣ Hablar con una persona",
		Footer: MenuFooter,
		Buttons: []Button{
			{Label: "📋 Servicios", ID: ButtonServices},
			{Label: "📅 Mis citas", ID: ButtonAppointments},
			{Label: "🙋 Una persona", ID: ButtonHuman},
		},
	}
}

// Answer is the reply to an intent of the menu assistant; false when the intent gets no reply of
// its own (IntentMenu: the caller sends the menu).
func Answer(i Intent, b Business) (Reply, bool) {
	n := clean(b.Name)
	page := ""
	if b.PublicURL != "" {
		page = b.PublicURL
	}
	switch i {
	case IntentServices:
		if page == "" {
			return Reply{Kind: KindText, Text: "Pronto podrás ver aquí los servicios de *" + n + "*. Mientras tanto escribe *HUMANO* y alguien del equipo te ayuda."}, true
		}
		return Reply{Kind: KindText, Text: "Mira los servicios, precios y horarios de *" + n + "* y agenda tu cita aquí:\n" + page}, true
	case IntentAppointments:
		text := "Puedes ver, cambiar o cancelar tus citas en la app de Booka con este mismo número."
		if page != "" {
			text += "\n" + page
		}
		return Reply{Kind: KindText, Text: text + "\n\nSi necesitas ayuda, escribe *HUMANO*."}, true
	case IntentHuman:
		return Reply{Kind: KindText, Text: "Listo, le aviso al equipo de *" + n + "*. Una persona te responderá por aquí en cuanto pueda. 🙌 Si quieres volver al asistente, escribe *INICIAR*."}, true
	case IntentStop:
		return Reply{Kind: KindText, Text: "Entendido. El asistente de *" + n + "* no te volverá a escribir. Si cambias de opinión, escribe *INICIAR*."}, true
	case IntentUnsupported:
		return Reply{Kind: KindText, Text: "Por ahora no puedo ver imágenes, videos ni archivos. ¿Me lo escribes, por favor?"}, true
	default: // the menu
	}
	return Reply{}, false
}

// maxName bounds the business name in the replies.
const maxName = 80

// clean makes a value safe inside the text: one line, without WhatsApp formatting marks (a name
// cannot bold or strike the rest of the message), bounded, never empty.
func clean(s string) string {
	s = strings.Map(func(r rune) rune {
		switch r {
		case '*', '_', '~', '`':
			return -1
		}
		return r
	}, s)
	s = strings.Join(strings.Fields(s), " ")
	if utf8.RuneCountInString(s) > maxName {
		s = strings.TrimSpace(string([]rune(s)[:maxName-1])) + "…"
	}
	if s == "" {
		return "el negocio"
	}
	return s
}
