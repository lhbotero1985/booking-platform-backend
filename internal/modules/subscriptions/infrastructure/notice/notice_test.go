package notice

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/lhbotero1985/booking-platform-backend/internal/modules/subscriptions/application"
)

type owners []string

func (o owners) OwnerEmails(context.Context, uuid.UUID) ([]string, error) { return o, nil }

type sent struct{ to, subject, text, html string }

type mailer struct{ got []sent }

func (m *mailer) SendMessage(_ context.Context, to, subject, text, html string) error {
	m.got = append(m.got, sent{to, subject, text, html})
	return nil
}

func TestNotices(t *testing.T) {
	ctx := context.Background()
	m := &mailer{}
	b := Business{Name: "Barbería <El Paisa>", TimeZone: "America/Bogota"}
	found := true
	s := Sender{
		Owners: owners{"ana@example.com", "luis@example.com"}, Mailer: m, PortalURL: "https://app.test",
		Businesses: func(context.Context, uuid.UUID) (Business, bool, error) { return b, found, nil },
	}
	// 3 a.m. UTC of the 6th is still the 5th in Bogotá.
	date := time.Date(2026, 12, 6, 3, 0, 0, 0, time.UTC)
	for kind, want := range map[string]string{
		application.NoticeTrialEnding:     "La demo de Barbería <El Paisa> termina el 5 de diciembre de 2026",
		application.NoticePaymentFailed:   "No pudimos cobrar la renovación de Barbería <El Paisa>",
		application.NoticeExpired:         "Barbería <El Paisa> pasó a Booka Gratis",
		application.NoticeDeletionWarning: "Los datos de Barbería <El Paisa> se eliminarán el 5 de diciembre de 2026",
		application.NoticeRenewalCanceled: "Cancelaste la renovación de Barbería <El Paisa>",
		application.NoticeInactive:        "Barbería <El Paisa> lleva 6 meses sin actividad en Booka",
	} {
		m.got = nil
		if err := s.SendNotice(ctx, uuid.Must(uuid.NewV7()), kind, date); err != nil {
			t.Fatalf("%s: %v", kind, err)
		}
		if len(m.got) != 2 || m.got[0].to != "ana@example.com" || m.got[0].subject != want {
			t.Fatalf("%s: %+v", kind, m.got)
		}
		g := m.got[0]
		if !strings.Contains(g.text, "https://app.test") || !strings.Contains(g.html, `href="https://app.test"`) ||
			!strings.Contains(g.html, "Barbería &lt;El Paisa&gt;") || strings.Contains(g.html, "<El Paisa>") {
			t.Errorf("%s body: %q / %q", kind, g.text, g.html)
		}
	}
	if msg, _ := Build(application.NoticeRenewalCanceled, b, date); !strings.Contains(msg.Body, "hasta el 5 de diciembre de 2026") {
		t.Errorf("the cancellation tells the end of the plan: %q", msg.Body)
	}
	if msg, _ := Build(application.NoticeInactive, b, date); !strings.Contains(msg.Body, "antes del 5 de diciembre de 2026") {
		t.Errorf("the inactivity notice tells the archive date: %q", msg.Body)
	}
	if msg, _ := Build(application.NoticeDeletionWarning, b, date); !strings.Contains(msg.Body, "especialistas") {
		t.Error(`the deletion notice says "especialistas" (P42)`)
	}
	if err := s.SendNotice(ctx, uuid.Must(uuid.NewV7()), "OTHER", date); err == nil {
		t.Error("unknown notice accepted")
	}
	// A deleted business sends nothing; an unknown time zone falls back to UTC.
	found, m.got = false, nil
	if err := s.SendNotice(ctx, uuid.Must(uuid.NewV7()), application.NoticeExpired, date); err != nil || len(m.got) != 0 {
		t.Errorf("deleted business: %v %d", err, len(m.got))
	}
	if msg, _ := Build(application.NoticeTrialEnding, Business{Name: "X", TimeZone: "Nope/Nope"}, date); !strings.Contains(msg.Subject, "6 de diciembre") {
		t.Errorf("UTC fallback: %s", msg.Subject)
	}
	s.Businesses = func(context.Context, uuid.UUID) (Business, bool, error) { return Business{}, false, errors.New("db") }
	if err := s.SendNotice(ctx, uuid.Must(uuid.NewV7()), application.NoticeExpired, date); err == nil {
		t.Error("errors are returned (River retries)")
	}
}
