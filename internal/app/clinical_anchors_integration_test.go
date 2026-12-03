//go:build integration

package app

import (
	"bytes"
	"io"
	"log/slog"
	"testing"

	"github.com/google/uuid"

	idapp "github.com/lhbotero1985/booking-platform-backend/internal/modules/identity/application"
	"github.com/lhbotero1985/booking-platform-backend/internal/modules/identity/application/apptest"
	idpg "github.com/lhbotero1985/booking-platform-backend/internal/modules/identity/infrastructure/postgres"
	"github.com/lhbotero1985/booking-platform-backend/internal/platform/clock"
)

// TestClinicalAnchorsOnPostgres (C3.0): anchors are stored once per position; the same hash again
// is harmless, another hash is a conflict (audited, the first stays); nobody updates or deletes
// them, not even the table owner.
func TestClinicalAnchorsOnPostgres(t *testing.T) {
	ctx := t.Context()
	pool := migratedPool(t)
	svc := idapp.NewService(idapp.Deps{
		Store: idpg.NewStore(pool, nil), Hasher: &apptest.Hasher{}, Mailer: &apptest.Mailer{}, Clock: clock.System{},
		Logger: slog.New(slog.NewTextHandler(io.Discard, nil)),
	})
	svc.SetClinicalAnchors(NewClinicalAnchorStore(pool))
	biz := uuid.New()
	h1, h2 := bytes.Repeat([]byte{1}, 32), bytes.Repeat([]byte{2}, 32)
	batch := []idapp.ClinicalAnchor{{BusinessID: biz, Seq: 10, Hash: h1}, {BusinessID: biz, Seq: 20, Hash: h2}}
	for range 2 {
		if c, err := svc.RecordClinicalAnchors(ctx, batch); err != nil || len(c) != 0 {
			t.Fatalf("record = %v, %v", c, err)
		}
	}
	c, err := svc.RecordClinicalAnchors(ctx, []idapp.ClinicalAnchor{{BusinessID: biz, Seq: 10, Hash: h2}})
	if err != nil || len(c) != 1 || c[0].Seq != 10 {
		t.Fatalf("conflict = %v, %v", c, err)
	}
	got, err := svc.ClinicalAnchorsOf(ctx, biz)
	if err != nil || len(got) != 2 || !bytes.Equal(got[0].Hash, h1) || got[1].Seq != 20 {
		t.Fatalf("anchors = %+v, %v", got, err)
	}
	if n := count(t, pool, `SELECT count(*) FROM audit_log WHERE action = 'clinical.anchor_conflict' AND business_id = $1`, biz); n != 1 {
		t.Errorf("conflicts audited = %d", n)
	}
	for _, q := range []string{`UPDATE clinical_access_anchors SET hash = $1`, `DELETE FROM clinical_access_anchors WHERE hash = $1`} {
		if _, err := pool.Exec(ctx, q, h2); err == nil {
			t.Errorf("%s accepted", q)
		}
	}
	if _, err := pool.Exec(ctx, `TRUNCATE clinical_access_anchors`); err == nil {
		t.Error("TRUNCATE accepted")
	}
	if _, err := svc.RecordClinicalAnchors(ctx, []idapp.ClinicalAnchor{{BusinessID: biz, Seq: 0, Hash: h1}}); err == nil {
		t.Error("seq 0 accepted")
	}
}
