//go:build integration

package app

import (
	"encoding/json"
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

// TestAssistantVoiceOnPostgres (BOT2a): a voice note keeps only its reference until the worker
// transcribes it; then the row holds the transcript and no reference, the usage counts it, a second
// save is refused, the hourly count sees it and a note never transcribed is SKIPPED when processed.
func TestAssistantVoiceOnPostgres(t *testing.T) {
	ctx := t.Context()
	pool := migratedPool(t)
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	identity := idapp.NewService(idapp.Deps{
		Store: idpg.NewStore(pool, nil), Hasher: &apptest.Hasher{}, Mailer: &apptest.Mailer{}, Clock: clock.System{}, Logger: logger,
	})
	biz := NewBusinessesService(pool, identity, NewGeographyService(pool, identity), NewSubscriptionsService(pool, identity))
	admin := identitycontract.Principal{UserID: uuid.Must(uuid.NewV7()), IsPlatformAdmin: true}
	ownerID, ownerEmail := activeUser(t, pool, "ACTIVE")
	b, err := biz.CreateBusiness(ctx, admin, bizapp.CreateInput{
		Types: []string{"barberia"}, Name: "Barbería Voz", ContactPhone: "3001234567", CityID: pgtest.SeedCaliID,
		AddressLine: "Calle 5 # 38-25", OwnerEmail: ownerEmail,
	})
	if err != nil {
		t.Fatal(err)
	}
	bizID := b.ID()
	inserter, err := jobs.NewInsertClient(pool, logger)
	if err != nil {
		t.Fatal(err)
	}
	gw, voice := assistanttest.NewGateway(), assistanttest.NewTranscriber()
	clk := clock.NewFixed(time.Now().UTC().Truncate(time.Microsecond))
	svc := assistantapp.NewService(assistantapp.Deps{
		Store: assistantpg.NewStore(pool, inserter), Gateway: gw, Businesses: assistantBusinesses{biz}, Authz: identity, Team: identity,
		Transcriber: voice, Clock: clk, Logger: logger,
		Config: assistantapp.Config{Enabled: true, MaxInstances: 5, PublicAppURL: "https://app.example.test"},
	})
	owner := identitycontract.Principal{UserID: ownerID}
	if _, err := svc.Link(ctx, owner, bizID, assistantapp.LinkInput{AcceptTerms: true, TermsVersion: domain.TermsVersion}); err != nil {
		t.Fatal(err)
	}
	gw.Open(domain.InstanceName(bizID), "+573009998877")
	if err := svc.ReceiveConnection(ctx, assistantapp.ConnectionEvent{Instance: domain.InstanceName(bizID), State: domain.GatewayOpen}); err != nil {
		t.Fatal(err)
	}
	const phone = "+573001110099"
	ref := `{"key": {"id": "WA-V1"}, "message": {"audioMessage": {"mediaKey": "a2V5"}}}`
	voice.Heard[ref] = assistantapp.Transcript{Text: "Quiero un corte el sábado", Confidence: 0.9}
	receive := func(id string, seconds int, media string) {
		t.Helper()
		clk.Advance(time.Minute)
		in := domain.Inbound{Instance: domain.InstanceName(bizID), WAMessageID: id, From: phone, Kind: domain.KindAudio, AudioSeconds: seconds}
		if media != "" {
			in.Media = json.RawMessage(media)
		}
		if err := svc.ReceiveMessage(ctx, in); err != nil {
			t.Fatal(err)
		}
	}
	type row struct {
		body, state, status string
		seconds             *int32
		hasMedia            bool
	}
	read := func(id string) row {
		t.Helper()
		var r row
		if err := pool.QueryRow(ctx, `SELECT body, transcript_state, status, audio_seconds, media IS NOT NULL FROM assistant_messages
			WHERE business_id = $1 AND wa_message_id = $2`, bizID, id).Scan(&r.body, &r.state, &r.status, &r.seconds, &r.hasMedia); err != nil {
			t.Fatal(err)
		}
		return r
	}
	receive("WA-V1", 9, ref)
	if r := read("WA-V1"); r.state != "PENDING" || !r.hasMedia || r.body != "" || r.seconds == nil || *r.seconds != 9 || r.status != "RECEIVED" {
		t.Fatalf("received: %+v", r)
	}
	var conv uuid.UUID
	if err := pool.QueryRow(ctx, `SELECT id FROM assistant_conversations WHERE business_id = $1 AND customer_phone = $2`, bizID, phone).Scan(&conv); err != nil {
		t.Fatal(err)
	}
	if err := svc.ProcessConversation(ctx, bizID, conv); err != nil {
		t.Fatal(err)
	}
	if r := read("WA-V1"); r.state != "DONE" || r.hasMedia || r.body != "Quiero un corte el sábado" || r.status != "PROCESSED" {
		t.Fatalf("transcribed: %+v", r)
	}
	var transcriptions, seconds int
	if err := pool.QueryRow(ctx, `SELECT transcriptions, audio_seconds FROM assistant_usage WHERE business_id = $1`, bizID).
		Scan(&transcriptions, &seconds); err != nil || transcriptions != 1 || seconds != 9 {
		t.Fatalf("usage %d %d %v", transcriptions, seconds, err)
	}
	// The store refuses a second transcript and counts the voice notes of the number.
	err = assistantpg.NewStore(pool, inserter).WithinTx(ctx, func(tx assistantapp.Tx) error {
		var mid uuid.UUID
		if err := pool.QueryRow(ctx, `SELECT id FROM assistant_messages WHERE business_id = $1 AND wa_message_id = 'WA-V1'`, bizID).Scan(&mid); err != nil {
			return err
		}
		saved, err := tx.SaveTranscript(ctx, domain.Message{ID: mid, BusinessID: bizID, Body: "otra", Transcript: domain.TranscriptDone})
		if err != nil || saved {
			t.Errorf("second save: %v %v", saved, err)
		}
		n, err := tx.CountTranscribedSince(ctx, bizID, phone, clk.Now().Add(-time.Hour))
		if err != nil || n != 1 {
			t.Errorf("count: %d %v", n, err)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	// Received while on, processed after the owner switched it off: never transcribed, SKIPPED
	// and without its reference.
	receive("WA-V2", 5, `{"key": {"id": "WA-V2"}, "message": {"audioMessage": {"mediaKey": "a2V5"}}}`)
	if _, err := svc.SetEnabled(ctx, owner, bizID, false); err != nil {
		t.Fatal(err)
	}
	if err := svc.ProcessConversation(ctx, bizID, conv); err != nil {
		t.Fatal(err)
	}
	if r := read("WA-V2"); r.state != "SKIPPED" || r.hasMedia || r.body != "" || r.status != "PROCESSED" {
		t.Fatalf("skipped: %+v", r)
	}
	// The database keeps the reference only while it waits, and only on voice notes.
	if _, err := pool.Exec(ctx, `UPDATE assistant_messages SET media = '{}'::jsonb WHERE business_id = $1 AND wa_message_id = 'WA-V1'`, bizID); err == nil {
		t.Fatal("a transcribed voice note accepted a reference")
	}
	if voice.Count() != 1 {
		t.Fatalf("transcriber calls: %d", voice.Count())
	}
}
