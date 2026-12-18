//go:build integration

package app

import (
	"io"
	"log/slog"
	"testing"
	"time"

	"github.com/google/uuid"

	assistantapp "github.com/lhbotero1985/booking-platform-backend/internal/modules/assistant/application"
	"github.com/lhbotero1985/booking-platform-backend/internal/modules/assistant/application/assistanttest"
	"github.com/lhbotero1985/booking-platform-backend/internal/modules/assistant/domain"
	assistantpg "github.com/lhbotero1985/booking-platform-backend/internal/modules/assistant/infrastructure/postgres"
	bizapp "github.com/lhbotero1985/booking-platform-backend/internal/modules/businesses/application"
	idapp "github.com/lhbotero1985/booking-platform-backend/internal/modules/identity/application"
	"github.com/lhbotero1985/booking-platform-backend/internal/modules/identity/application/apptest"
	identitycontract "github.com/lhbotero1985/booking-platform-backend/internal/modules/identity/contract"
	idpg "github.com/lhbotero1985/booking-platform-backend/internal/modules/identity/infrastructure/postgres"
	"github.com/lhbotero1985/booking-platform-backend/internal/platform/clock"
	"github.com/lhbotero1985/booking-platform-backend/internal/platform/jobs"
	"github.com/lhbotero1985/booking-platform-backend/internal/platform/pgtest"
)

// TestAssistantInboxOnPostgres (BOT4): a customer asks for a person, the team is told once, a
// member of reception takes the conversation, answers with their name and gives it back; the
// inbox pages on the real query and never shows another business's conversations.
func TestAssistantInboxOnPostgres(t *testing.T) {
	ctx := t.Context()
	pool := migratedPool(t)
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	identity := idapp.NewService(idapp.Deps{
		Store: idpg.NewStore(pool, nil), Hasher: &apptest.Hasher{}, Mailer: &apptest.Mailer{}, Clock: clock.System{}, Logger: logger,
	})
	biz := NewBusinessesService(pool, identity, NewGeographyService(pool, identity), NewSubscriptionsService(pool, identity))
	admin := identitycontract.Principal{UserID: uuid.Must(uuid.NewV7()), IsPlatformAdmin: true}
	ownerID, ownerEmail := activeUser(t, pool, "ACTIVE")
	newBiz := func(name string) uuid.UUID {
		b, err := biz.CreateBusiness(ctx, admin, bizapp.CreateInput{
			Types: []string{"barberia"}, Name: name, ContactPhone: "3001234567", CityID: pgtest.SeedCaliID,
			AddressLine: "Calle 5 # 38-25", OwnerEmail: ownerEmail,
		})
		if err != nil {
			t.Fatal(err)
		}
		return b.ID()
	}
	bizA, bizB := newBiz("Barbería Bandeja A"), newBiz("Spa Bandeja B")
	recepID, recepEmail := activeUser(t, pool, "ACTIVE")
	if _, err := pool.Exec(ctx, `UPDATE users SET full_name = 'Rita Recepción' WHERE id = $1`, recepID); err != nil {
		t.Fatal(err)
	}
	if _, err := identity.AddMember(ctx, admin, bizA, recepEmail, identitycontract.RoleReception); err != nil {
		t.Fatal(err)
	}
	inserter, err := jobs.NewInsertClient(pool, logger)
	if err != nil {
		t.Fatal(err)
	}
	gw := assistanttest.NewGateway()
	clk := clock.NewFixed(time.Now().UTC().Truncate(time.Microsecond))
	notifier := &assistanttest.Notifier{}
	svc := assistantapp.NewService(assistantapp.Deps{
		Store: assistantpg.NewStore(pool, inserter), Gateway: gw, Businesses: assistantBusinesses{biz}, Authz: identity, Team: identity,
		Notifier: notifier, Clock: clk, Logger: logger,
		Config: assistantapp.Config{Enabled: true, MaxInstances: 5, PublicAppURL: "https://app.example.test"},
	})
	owner, recep := identitycontract.Principal{UserID: ownerID}, identitycontract.Principal{UserID: recepID}
	for _, b := range []uuid.UUID{bizA, bizB} {
		if _, err := svc.Link(ctx, owner, b, assistantapp.LinkInput{AcceptTerms: true, TermsVersion: domain.TermsVersion}); err != nil {
			t.Fatal(err)
		}
		gw.Open(domain.InstanceName(b), "+573009998877")
		if err := svc.ReceiveConnection(ctx, assistantapp.ConnectionEvent{Instance: domain.InstanceName(b), State: domain.GatewayOpen}); err != nil {
			t.Fatal(err)
		}
	}
	say := func(b uuid.UUID, phone, id, text string) uuid.UUID {
		t.Helper()
		clk.Advance(time.Minute)
		if err := svc.ReceiveMessage(ctx, domain.Inbound{Instance: domain.InstanceName(b), WAMessageID: id, From: phone, Kind: domain.KindText, Text: text}); err != nil {
			t.Fatal(err)
		}
		var conv uuid.UUID
		if err := pool.QueryRow(ctx, `SELECT id FROM assistant_conversations WHERE business_id = $1 AND customer_phone = $2 AND status <> 'CLOSED'`,
			b, phone).Scan(&conv); err != nil {
			t.Fatal(err)
		}
		if err := svc.ProcessConversation(ctx, b, conv); err != nil {
			t.Fatal(err)
		}
		if err := svc.SendPending(ctx, b, conv); err != nil {
			t.Fatal(err)
		}
		return conv
	}
	const phone = "+573001112233"
	say(bizB, phone, "B-1", "HUMANO") // the same number in another business
	conv := say(bizA, phone, "A-1", "HUMANO")
	if n := count(t, pool, `SELECT count(*) FROM river_job WHERE kind = 'assistant.notify_handoff' AND args->>'conversation_id' = $1`, conv.String()); n != 1 {
		t.Fatalf("notify jobs = %d", n)
	}
	for range 2 {
		if err := svc.NotifyHandoff(ctx, bizA, conv); err != nil {
			t.Fatal(err)
		}
	}
	if notifier.Count() != 1 || count(t, pool, `SELECT count(*) FROM assistant_conversations WHERE id = $1 AND handoff_notified_at IS NOT NULL`, conv) != 1 {
		t.Fatalf("told %d times", notifier.Count())
	}

	// Reception sees only A's conversation waiting, and takes it.
	page, err := svc.Inbox(ctx, recep, bizA, assistantapp.InboxQuery{Status: assistantapp.InboxWaiting})
	if err != nil || len(page.Items) != 1 || page.Waiting != 1 || page.Items[0].Conversation.ID != conv || page.Items[0].LastAuthor != domain.AuthorAssistant {
		t.Fatalf("waiting: %+v %v", page, err)
	}
	if _, err := svc.Inbox(ctx, recep, bizB, assistantapp.InboxQuery{}); err == nil {
		t.Fatal("reception of A read B's inbox")
	}
	if _, err := svc.InboxConversation(ctx, recep, bizA, page.Items[0].Conversation.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.TakeConversation(ctx, recep, bizA, conv, false); err != nil {
		t.Fatal(err)
	}
	var takenBy uuid.UUID
	var takenName string
	if err := pool.QueryRow(ctx, `SELECT taken_by, taken_by_name FROM assistant_conversations WHERE id = $1`, conv).Scan(&takenBy, &takenName); err != nil ||
		takenBy != recepID || takenName != "Rita Recepción" {
		t.Fatalf("taken: %v %q %v", takenBy, takenName, err)
	}
	clk.Advance(time.Minute)
	if _, err := svc.ReplyConversation(ctx, recep, bizA, conv, "Hola, te atiende Rita"); err != nil {
		t.Fatal(err)
	}
	if err := svc.SendPending(ctx, bizA, conv); err != nil {
		t.Fatal(err)
	}
	if n := count(t, pool, `SELECT count(*) FROM assistant_messages WHERE conversation_id = $1 AND author_user_id = $2
		AND author_name = 'Rita Recepción' AND status = 'SENT'`, conv, recepID); n != 1 {
		t.Fatalf("staff messages = %d", n)
	}
	sent := gw.Messages()
	if last := sent[len(sent)-1]; last.Text != "Hola, te atiende Rita" || last.To != phone || last.Instance != domain.InstanceName(bizA) {
		t.Fatalf("sent: %+v", last)
	}
	page, err = svc.Inbox(ctx, owner, bizA, assistantapp.InboxQuery{})
	if err != nil || len(page.Items) != 1 || page.Items[0].LastAuthor != domain.AuthorStaff || page.Items[0].Last.Body != "Hola, te atiende Rita" || page.Waiting != 0 {
		t.Fatalf("after the reply: %+v %v", page, err)
	}

	// A conversation of the assistant pages after it; the owner gives A's back.
	other := say(bizA, "+573001110002", "A-2", "hola")
	page, err = svc.Inbox(ctx, owner, bizA, assistantapp.InboxQuery{Limit: 1})
	if err != nil || len(page.Items) != 1 || page.Items[0].Conversation.ID != other || page.Next == nil {
		t.Fatalf("first page: %+v %v", page, err)
	}
	page, err = svc.Inbox(ctx, owner, bizA, assistantapp.InboxQuery{Limit: 1, After: page.Next})
	if err != nil || len(page.Items) != 1 || page.Items[0].Conversation.ID != conv || page.Next != nil {
		t.Fatalf("second page: %+v %v", page, err)
	}
	if _, err := svc.ReleaseConversation(ctx, owner, bizA, conv); err != nil {
		t.Fatal(err)
	}
	if n := count(t, pool, `SELECT count(*) FROM assistant_conversations WHERE id = $1 AND status = 'BOT' AND taken_by IS NULL AND handed_off_at IS NULL`, conv); n != 1 {
		t.Fatal("not given back")
	}
	if n := count(t, pool, `SELECT count(*) FROM audit_log WHERE action IN ($1, $2) AND business_id = $3`,
		assistantapp.AuditConversationTaken, assistantapp.AuditConversationReleased, bizA); n != 2 {
		t.Fatalf("audits = %d", n)
	}

	// The database refuses an author on a customer's message and a half-taken conversation.
	if _, err := pool.Exec(ctx, `UPDATE assistant_messages SET author_user_id = $1, author_name = 'x' WHERE conversation_id = $2 AND direction = 'IN'`,
		recepID, conv); err == nil {
		t.Fatal("an author on an inbound message was stored")
	}
	if _, err := pool.Exec(ctx, `UPDATE assistant_conversations SET taken_by = $1 WHERE id = $2`, recepID, conv); err == nil {
		t.Fatal("taken_by without its name and time was stored")
	}
}
