//go:build integration

package app

import (
	"context"
	"io"
	"log/slog"
	"sync"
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

// TestAssistantOnPostgres (BOT1): the owner links the number, a customer's message is stored once
// per WhatsApp id and business (Evolution retries), conversations never mix businesses, the turn
// and the replies run on the real store, and retention deletes old messages.
func TestAssistantOnPostgres(t *testing.T) {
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
	bizA, bizB := newBiz("Barbería Bot A"), newBiz("Spa Bot B")
	inserter, err := jobs.NewInsertClient(pool, logger)
	if err != nil {
		t.Fatal(err)
	}
	gw := assistanttest.NewGateway()
	clk := clock.NewFixed(time.Now().UTC())
	svc := assistantapp.NewService(assistantapp.Deps{
		Store: assistantpg.NewStore(pool, inserter), Gateway: gw, Businesses: assistantBusinesses{biz}, Authz: identity,
		Clock: clk, Logger: logger, Config: assistantapp.Config{Enabled: true, MaxInstances: 5, PublicAppURL: "https://app.example.test"},
	})
	owner := identitycontract.Principal{UserID: ownerID}
	for _, b := range []uuid.UUID{bizA, bizB} {
		if _, err := svc.Link(ctx, owner, b, assistantapp.LinkInput{AcceptTerms: true, TermsVersion: domain.TermsVersion}); err != nil {
			t.Fatal(err)
		}
		gw.Open(domain.InstanceName(b), "+573009998877")
		if err := svc.ReceiveConnection(ctx, assistantapp.ConnectionEvent{Instance: domain.InstanceName(b), State: domain.GatewayOpen}); err != nil {
			t.Fatal(err)
		}
	}
	if n := count(t, pool, `SELECT count(*) FROM assistant_channels WHERE status = 'CONNECTED' AND terms_accepted_by = $1`, ownerID); n != 2 {
		t.Fatalf("connected channels = %d", n)
	}
	if n := count(t, pool, `SELECT count(*) FROM audit_log WHERE action = $1`, assistantapp.AuditLinkStarted); n != 2 {
		t.Fatalf("link audits = %d", n)
	}

	// The same WhatsApp id twice in A (a retry) and once in B; several messages of one number at
	// once open a single conversation.
	const phone = "+573001112233"
	in := func(b uuid.UUID, id string) domain.Inbound {
		return domain.Inbound{Instance: domain.InstanceName(b), WAMessageID: id, From: phone, Kind: domain.KindText, Text: "hola"}
	}
	var wg sync.WaitGroup
	for _, m := range []domain.Inbound{in(bizA, "WA-1"), in(bizA, "WA-1"), in(bizA, "WA-2"), in(bizA, "WA-3"), in(bizB, "WA-1")} {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if err := svc.ReceiveMessage(context.WithoutCancel(ctx), m); err != nil {
				t.Error(err)
			}
		}()
	}
	wg.Wait()
	if n := count(t, pool, `SELECT count(*) FROM assistant_messages WHERE business_id = $1 AND direction = 'IN'`, bizA); n != 3 {
		t.Fatalf("inbound messages of A = %d, want 3 (WA-1 once)", n)
	}
	if n := count(t, pool, `SELECT count(*) FROM assistant_messages WHERE business_id = $1 AND direction = 'IN'`, bizB); n != 1 {
		t.Fatalf("inbound messages of B = %d", n)
	}
	if n := count(t, pool, `SELECT count(*) FROM assistant_conversations WHERE business_id = $1 AND status <> 'CLOSED'`, bizA); n != 1 {
		t.Fatalf("open conversations of A = %d", n)
	}
	if n := count(t, pool, `SELECT count(*) FROM river_job WHERE kind = 'assistant.process'`); n != 4 {
		t.Fatalf("process jobs = %d, want one per stored message", n)
	}

	// The turn of A answers all three at once (notice + menu) and the replies go out in order.
	var convA uuid.UUID
	if err := pool.QueryRow(ctx, `SELECT id FROM assistant_conversations WHERE business_id = $1`, bizA).Scan(&convA); err != nil {
		t.Fatal(err)
	}
	for range 2 { // the second turn finds nothing to do
		if err := svc.ProcessConversation(ctx, bizA, convA); err != nil {
			t.Fatal(err)
		}
	}
	// A conversation id of A named with B finds nothing.
	if err := svc.ProcessConversation(ctx, bizB, convA); err != nil {
		t.Fatal(err)
	}
	if err := svc.SendPending(ctx, bizA, convA); err != nil {
		t.Fatal(err)
	}
	sent := gw.Messages()
	if len(sent) != 2 || sent[0].Instance != domain.InstanceName(bizA) || len(sent[1].Buttons) != 3 {
		t.Fatalf("sent = %+v", sent)
	}
	if n := count(t, pool, `SELECT count(*) FROM assistant_messages WHERE business_id = $1 AND direction = 'OUT' AND status = 'SENT' AND wa_message_id IS NOT NULL`, bizA); n != 2 {
		t.Fatalf("sent replies of A = %d", n)
	}
	if n := count(t, pool, `SELECT count(*) FROM assistant_messages WHERE business_id = $1 AND status = 'RECEIVED'`, bizA); n != 0 {
		t.Fatalf("unanswered messages of A = %d", n)
	}
	if n := count(t, pool, `SELECT count(*) FROM assistant_contacts WHERE business_id = $1 AND notice_version = 'v1'`, bizA); n != 1 {
		t.Fatalf("notice proof of A = %d", n)
	}
	if n := count(t, pool, `SELECT count(*) FROM assistant_contacts WHERE business_id = $1`, bizB); n != 0 {
		t.Fatalf("B's contact appeared before its turn: %d", n)
	}

	// Retention: idle conversations close after 24 h; messages go after 90 days.
	clk.Advance(25 * time.Hour)
	if err := svc.Retention(ctx); err != nil {
		t.Fatal(err)
	}
	if n := count(t, pool, `SELECT count(*) FROM assistant_conversations WHERE status = 'CLOSED'`); n != 2 {
		t.Fatalf("closed conversations = %d", n)
	}
	clk.Advance(91 * 24 * time.Hour)
	if err := svc.Retention(ctx); err != nil {
		t.Fatal(err)
	}
	if n := count(t, pool, `SELECT count(*) FROM assistant_messages`); n != 0 {
		t.Fatalf("messages after 90 days = %d", n)
	}
	if n := count(t, pool, `SELECT count(*) FROM assistant_conversations`); n != 0 {
		t.Fatalf("conversations after 90 days = %d", n)
	}

	// Unlink: REMOVED, instance deleted, the next message is dropped.
	if err := svc.Unlink(ctx, owner, bizA); err != nil {
		t.Fatal(err)
	}
	if err := svc.ReceiveMessage(ctx, in(bizA, "WA-9")); err != nil {
		t.Fatal(err)
	}
	if n := count(t, pool, `SELECT count(*) FROM assistant_messages WHERE business_id = $1`, bizA); n != 0 {
		t.Fatalf("message stored for an unlinked number: %d", n)
	}
	if n := count(t, pool, `SELECT count(*) FROM assistant_channels WHERE status <> 'REMOVED'`); n != 1 {
		t.Fatalf("active channels = %d", n)
	}
}
