package digest_test

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/lhbotero1985/booking-platform-backend/internal/modules/scheduling/application"
	"github.com/lhbotero1985/booking-platform-backend/internal/modules/scheduling/infrastructure/digest"
)

type sent struct{ to, subject, text, html string }

type fakeMailer struct{ out []sent }

func (f *fakeMailer) SendMessage(_ context.Context, to, subject, text, html string) error {
	f.out = append(f.out, sent{to, subject, text, html})
	return nil
}

type fakeRecipients struct {
	pro    string
	owners []string
}

func (f fakeRecipients) ProfessionalEmail(context.Context, uuid.UUID, uuid.UUID) (string, error) {
	return f.pro, nil
}

func (f fakeRecipients) OwnerEmails(context.Context, uuid.UUID) ([]string, error) {
	return f.owners, nil
}

func TestSender(t *testing.T) {
	ctx := context.Background()
	bog, _ := time.LoadLocation("America/Bogota")
	d := application.StaffDigest{
		BusinessID: uuid.Must(uuid.NewV7()), ProfessionalID: uuid.Must(uuid.NewV7()),
		Day: time.Date(2030, 3, 5, 0, 0, 0, 0, time.UTC), Location: bog,
		Appointments: []application.OpenAppointment{
			{Start: time.Date(2030, 3, 5, 14, 0, 0, 0, time.UTC), CustomerName: "Carlos <b>", ServiceName: "Corte"},
			{Start: time.Date(2030, 3, 5, 20, 30, 0, 0, time.UTC), CustomerName: "Laura", ServiceName: "Barba"},
		},
	}
	name := func(context.Context, uuid.UUID) (string, bool, error) { return "Barbería Centro", true, nil }

	m := &fakeMailer{}
	s := digest.Sender{Recipients: fakeRecipients{pro: "juan@example.test", owners: []string{"dueno@example.test"}}, Business: name, Mailer: m, PortalURL: "https://app.example.test/agenda"}
	if err := s.SendStaffDigest(ctx, d); err != nil {
		t.Fatal(err)
	}
	if len(m.out) != 1 || m.out[0].to != "juan@example.test" {
		t.Fatalf("to the professional only: %+v", m.out)
	}
	got := m.out[0]
	if got.subject != "En Barbería Centro, 2 citas de hoy siguen sin cerrar" {
		t.Errorf("subject %q", got.subject)
	}
	for _, want := range []string{"09:00 · Carlos <b> · Corte", "15:30 · Laura · Barba", "sellos de fidelización", "https://app.example.test/agenda"} {
		if !strings.Contains(got.text, want) {
			t.Errorf("text lacks %q:\n%s", want, got.text)
		}
	}
	if strings.Contains(got.html, "Carlos <b>") || !strings.Contains(got.html, "Carlos &lt;b&gt;") {
		t.Errorf("html not escaped:\n%s", got.html)
	}

	// Without an account: the owners.
	m.out = nil
	s.Recipients = fakeRecipients{owners: []string{"a@example.test", "b@example.test"}}
	d.Appointments = d.Appointments[:1]
	if err := s.SendStaffDigest(ctx, d); err != nil {
		t.Fatal(err)
	}
	if len(m.out) != 2 || m.out[0].to != "a@example.test" || m.out[1].to != "b@example.test" {
		t.Fatalf("owners: %+v", m.out)
	}
	if m.out[0].subject != "En Barbería Centro, 1 cita de hoy sigue sin cerrar" {
		t.Errorf("singular subject %q", m.out[0].subject)
	}

	// A business that no longer exists sends nothing.
	m.out = nil
	s.Business = func(context.Context, uuid.UUID) (string, bool, error) { return "", false, nil }
	if err := s.SendStaffDigest(ctx, d); err != nil || len(m.out) != 0 {
		t.Fatalf("gone: %v %+v", err, m.out)
	}
}
