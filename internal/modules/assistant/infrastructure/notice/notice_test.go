package notice_test

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/google/uuid"

	"github.com/lhbotero1985/booking-platform-backend/internal/modules/assistant/infrastructure/notice"
	identity "github.com/lhbotero1985/booking-platform-backend/internal/modules/identity/contract"
)

type team struct {
	emails []string
	roles  []identity.Role
}

func (t *team) MemberEmails(_ context.Context, _ uuid.UUID, roles ...identity.Role) ([]string, error) {
	t.roles = roles
	return t.emails, nil
}

type sent struct{ to, subject, text, html string }

type mailer struct {
	sent []sent
	err  error
}

func (m *mailer) SendMessage(_ context.Context, to, subject, text, html string) error {
	if m.err != nil {
		return m.err
	}
	m.sent = append(m.sent, sent{to, subject, text, html})
	return nil
}

func TestHandoffWaiting(t *testing.T) {
	biz := uuid.MustParse("0193f3a4-7d2e-7c4b-9a51-2f0e8b6c1d10")
	tm, m := &team{emails: []string{"owner@example.com", "desk@example.com"}}, &mailer{}
	s := notice.Sender{Team: tm, Mailer: m, PortalURL: "https://app.example.test/"}
	if err := s.HandoffWaiting(context.Background(), biz, "Barbería <b>Don</b> Pepe"); err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(tm.roles, identity.RolesWholeAgenda) {
		t.Fatalf("recipients: %v", tm.roles)
	}
	if len(m.sent) != 2 || m.sent[0].to != "owner@example.com" || m.sent[1].to != "desk@example.com" {
		t.Fatalf("sent: %+v", m.sent)
	}
	e := m.sent[0]
	url := "https://app.example.test/b/" + biz.String() + "/whatsapp"
	if !strings.Contains(e.subject, "Barbería <b>Don</b> Pepe") || !strings.Contains(e.text, url) || !strings.Contains(e.html, url) {
		t.Fatalf("email: %+v", e)
	}
	if strings.Contains(e.html, "<b>Don</b>") {
		t.Fatal("the business name was not escaped in the HTML")
	}
	if strings.Contains(e.text+e.html, "+57") {
		t.Fatal("a phone number in the email")
	}

	// No recipients: nothing; a failure is returned (the job retries).
	tm.emails = nil
	if err := s.HandoffWaiting(context.Background(), biz, "X"); err != nil || len(m.sent) != 2 {
		t.Fatalf("no recipients: %v %d", err, len(m.sent))
	}
	tm.emails, m.err = []string{"a@example.com"}, errors.New("smtp down")
	if err := s.HandoffWaiting(context.Background(), biz, "X"); err == nil {
		t.Fatal("a failed send must fail")
	}
}

func TestAssistantLimitReached(t *testing.T) {
	biz := uuid.MustParse("0193f3a4-7d2e-7c4b-9a51-2f0e8b6c1d10")
	tm, m := &team{emails: []string{"owner@example.com"}}, &mailer{}
	s := notice.Sender{Team: tm, Mailer: m, PortalURL: "https://app.example.test/"}
	if err := s.AssistantLimitReached(context.Background(), biz, "Barbería Don Pepe", 250); err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(tm.roles, identity.RolesOwner) {
		t.Fatalf("recipients: %v", tm.roles)
	}
	url := "https://app.example.test/b/" + biz.String() + "/suscripcion"
	if len(m.sent) != 1 || !strings.Contains(m.sent[0].subject, "Barbería Don Pepe") || !strings.Contains(m.sent[0].text, "250") ||
		!strings.Contains(m.sent[0].text, url) || !strings.Contains(m.sent[0].html, url) {
		t.Fatalf("sent: %+v", m.sent)
	}
	m.err = errors.New("smtp down")
	if err := s.AssistantLimitReached(context.Background(), biz, "X", 1); err == nil {
		t.Fatal("a failed send must fail")
	}
}
