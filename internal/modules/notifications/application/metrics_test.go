package application_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"

	identity "github.com/lhbotero1985/booking-platform-backend/internal/modules/identity/contract"
	"github.com/lhbotero1985/booking-platform-backend/internal/modules/notifications/application"
	"github.com/lhbotero1985/booking-platform-backend/internal/modules/notifications/application/notiftest"
	"github.com/lhbotero1985/booking-platform-backend/internal/modules/notifications/domain"
	"github.com/lhbotero1985/booking-platform-backend/internal/platform/authz"
	"github.com/lhbotero1985/booking-platform-backend/internal/platform/clock"
	"github.com/lhbotero1985/booking-platform-backend/internal/platform/period"
)

func TestMessagesMetrics(t *testing.T) {
	ctx := context.Background()
	admin := identity.Principal{UserID: uuid.Must(uuid.NewV7())}
	svc, st := notiftest.NewService(nil, nil, clock.NewFixed(time.Date(2026, 11, 28, 12, 0, 0, 0, time.UTC)), func(d *application.Deps) {
		d.Authz = fakeAuthz{admins: map[uuid.UUID]bool{admin.UserID: true}}
	})
	q := period.Query{From: "2026-11-01", To: "2026-11-30", GroupBy: "month"}
	if _, err := svc.MessagesMetrics(ctx, identity.Principal{UserID: uuid.Must(uuid.NewV7())}, q); !errors.Is(err, authz.ErrForbidden) {
		t.Fatalf("not admin: %v", err)
	}
	at := time.Date(2026, 11, 10, 15, 0, 0, 0, time.UTC)
	insert := func(ch domain.Channel, s domain.Status, created time.Time) {
		t.Helper()
		m := domain.Message{ID: uuid.Must(uuid.NewV7()), EventID: uuid.Must(uuid.NewV7()), Kind: domain.KindReminder, Channel: ch,
			RecipientRole: domain.RecipientCustomer, Status: s, CreatedAt: created}
		if err := st.WithinTx(ctx, func(ctx context.Context, tx application.Tx) error {
			_, err := tx.InsertMessage(ctx, m)
			return err
		}); err != nil {
			t.Fatal(err)
		}
	}
	for _, s := range []domain.Status{domain.StatusSent, domain.StatusDelivered, domain.StatusRead, domain.StatusFailed, domain.StatusSkipped} {
		insert(domain.ChannelWhatsApp, s, at)
	}
	insert(domain.ChannelEmail, domain.StatusPending, at)
	insert(domain.ChannelEmail, domain.StatusSent, time.Date(2026, 12, 1, 6, 0, 0, 0, time.UTC)) // December in Bogotá: outside
	m, err := svc.MessagesMetrics(ctx, admin, q)
	if err != nil {
		t.Fatal(err)
	}
	if len(m.Channels) != 3 || m.Channels[0].Channel != domain.ChannelWhatsApp || m.Channels[1].Channel != domain.ChannelEmail || m.Channels[2].Channel != domain.ChannelPush {
		t.Fatalf("channels %+v", m.Channels)
	}
	wa := m.Channels[0].Totals
	if wa != (application.MessageFigures{Total: 5, Sent: 3, Delivered: 2, Read: 1, Failed: 1, Skipped: 1}) {
		t.Fatalf("whatsapp %+v", wa)
	}
	if em := m.Channels[1]; em.Totals.Total != 1 || em.Totals.Pending != 1 || len(em.Series) != 1 || em.Series[0].Period != "2026-11" {
		t.Fatalf("email %+v", em)
	}
	if m.Channels[2].Totals.Total != 0 || len(m.Channels[2].Series) != 1 {
		t.Fatalf("push %+v", m.Channels[2])
	}
}
