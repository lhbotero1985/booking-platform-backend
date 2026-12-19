package evolution

import (
	"strings"
	"testing"

	"github.com/lhbotero1985/booking-platform-backend/internal/modules/notifications/domain"
)

func TestTextOfEachKind(t *testing.T) {
	cfg := Config{LinksBaseURL: "https://api.booka.example/"}
	for kind, want := range map[domain.Kind][]string{
		domain.KindCreated:           {"Hola Laura, tu cita en *Barbería El Paisa* quedó agendada.", "Servicio: Corte", "Con: Andrés", "Fecha: miércoles 2 de diciembre, 10:00 a. m."},
		domain.KindCreatedByBusiness: {"Hola Laura, *Barbería El Paisa* te agendó una cita.", "Servicio: Corte", "Descarga la app: https://api.booka.example/app"},
		domain.KindRescheduled:       {"tu cita de Corte en *Barbería El Paisa* cambió de horario.", "Nueva fecha: miércoles 2 de diciembre, 10:00 a. m.", "Con: Andrés"},
		domain.KindReassigned:        {"tu cita de Corte en *Barbería El Paisa* del miércoles 2 de diciembre, 10:00 a. m. ahora será con Andrés."},
		domain.KindReminder:          {"te recordamos tu cita de Corte en *Barbería El Paisa*.", "Fecha: miércoles 2 de diciembre, 10:00 a. m."},
		domain.KindCancelled:         {"*Barbería El Paisa* canceló tu cita de Corte del miércoles 2 de diciembre, 10:00 a. m.", "Motivo: Sin motivo indicado", "puedes agendar otra desde la app"},
	} {
		got, ok := Text(outgoing(kind), cfg)
		if !ok {
			t.Fatalf("%s: no text", kind)
		}
		for _, w := range append(want, "_Este número solo envía avisos de tus citas de Booka y no lee respuestas._") {
			if !strings.Contains(got, w) {
				t.Errorf("%s: %q missing in\n%s", kind, w, got)
			}
		}
		if strings.Contains(got, "barbero") {
			t.Errorf("%s says barbero: %s", kind, got)
		}
	}
	for _, k := range []domain.Kind{domain.KindReviewRequest, domain.KindCancelledByCustomer} {
		if _, ok := Text(outgoing(k), cfg); ok {
			t.Errorf("%s has a text", k)
		}
	}
	// Without the API's origin there is no download line.
	if got, _ := Text(outgoing(domain.KindCreatedByBusiness), Config{}); strings.Contains(got, "Descarga") {
		t.Errorf("download without origin: %s", got)
	}
}

func TestTextLinks(t *testing.T) {
	m := outgoing(domain.KindReminder)
	m.Links = map[domain.Action]string{domain.ActionConfirm: "c0nf+rm", domain.ActionReschedule: "r3sch", domain.ActionCancel: "c4nc"}
	got, _ := Text(m, Config{LinksBaseURL: "https://api.booka.example"})
	for _, w := range []string{
		"✅ Confirmar tu cita: https://api.booka.example/citas/confirmar?token=c0nf%2Brm",
		"🔄 Cambiar la hora: https://api.booka.example/citas/reagendar?token=r3sch",
		"❌ Cancelar tu cita: https://api.booka.example/citas/cancelar?token=c4nc",
		"Puedes cancelar hasta 2 horas antes.",
	} {
		if !strings.Contains(got, w) {
			t.Errorf("%q missing in\n%s", w, got)
		}
	}
	// The frontend's reschedule page when configured.
	got, _ = Text(m, Config{LinksBaseURL: "https://api.booka.example", RescheduleURL: "https://app.booka.example/reagendar"})
	if !strings.Contains(got, "Cambiar la hora: https://app.booka.example/reagendar?token=r3sch") {
		t.Errorf("reschedule page:\n%s", got)
	}
	// Without the API's origin the links cannot be built: none.
	if got, _ := Text(m, Config{}); strings.Contains(got, "token=") {
		t.Errorf("links without origin: %s", got)
	}
	// Cut-off wording.
	for h, w := range map[int]string{0: "en cualquier momento antes de la hora", 1: "hasta 1 hora antes"} { //nolint:misspell // Spanish
		m.Content.CancelCutoffHours = h
		if got, _ := Text(m, Config{LinksBaseURL: "https://x.example"}); !strings.Contains(got, w) {
			t.Errorf("%d: %s", h, got)
		}
	}
}

// TestTextLoyaltyReward (FID-5): the reward's notice links to the business's page.
func TestTextLoyaltyReward(t *testing.T) {
	m := outgoing(domain.KindLoyaltyReward)
	m.Content.BusinessSlug = "barberia-el-paisa"
	got, ok := Text(m, Config{BusinessPageBaseURL: "https://app.booka.example/"})
	if !ok {
		t.Fatal("no text")
	}
	for _, w := range []string{"¡Hola Laura! Completaste tu tarjeta de sellos en *Barbería El Paisa* y ganaste un servicio gratis", //nolint:misspell // Spanish
		"«Usar mi premio»", "Reserva aquí: https://app.booka.example/barberia-el-paisa"} {
		if !strings.Contains(got, w) {
			t.Errorf("%q missing in\n%s", w, got)
		}
	}
	if got, _ := Text(m, Config{}); strings.Contains(got, "Reserva aquí") {
		t.Errorf("link without the client web: %s", got)
	}
}

// TestTextValuesCleaned: a value cannot add lines, format the message nor be empty or unbounded.
func TestTextValuesCleaned(t *testing.T) {
	m := outgoing(domain.KindCancelled)
	m.Content.CustomerName = "  *Laura*\n\nhttps://x  _María_ "
	m.Content.BusinessName = ""
	m.Content.CancelReason = strings.Repeat("a", 300)
	got, _ := Text(m, Config{})
	if !strings.Contains(got, "Hola Laura https://x María, *-* canceló") {
		t.Errorf("cleaned:\n%s", got)
	}
	if !strings.Contains(got, "Motivo: "+strings.Repeat("a", 119)+"…") {
		t.Errorf("bounded:\n%s", got)
	}
}

// TestTextWaitlistSlot (LE-3): the notice of a freed time, its link and how to leave the list.
func TestTextWaitlistSlot(t *testing.T) {
	m := outgoing(domain.KindWaitlistSlot)
	m.Content.BusinessSlug = "barberia-el-paisa"
	got, ok := Text(m, Config{BusinessPageBaseURL: "https://app.booka.example/"})
	if !ok {
		t.Fatal("no text")
	}
	for _, w := range []string{"se liberó un horario que estabas esperando en *Barbería El Paisa*", "Servicio: ", "Con: ",
		"Reserva aquí: https://app.booka.example/barberia-el-paisa", "salir de la lista de espera"} {
		if !strings.Contains(got, w) {
			t.Errorf("%q missing in\n%s", w, got)
		}
	}
	if title, _, ok := ButtonsText(m, Config{}); !ok || title != "Se liberó un horario" {
		t.Errorf("buttons title %q", title)
	}
}
