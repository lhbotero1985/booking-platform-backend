package application_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/lhbotero1985/booking-platform-backend/internal/modules/businesses/application"
	"github.com/lhbotero1985/booking-platform-backend/internal/modules/businesses/application/biztest"
	"github.com/lhbotero1985/booking-platform-backend/internal/platform/authz"
	"github.com/lhbotero1985/booking-platform-backend/internal/platform/clock"
	"github.com/lhbotero1985/booking-platform-backend/internal/platform/period"
)

// readiness is a catalog Readiness double: the businesses that are ready.
type readiness struct {
	ready map[uuid.UUID]bool
	asked [][]uuid.UUID
}

func (r *readiness) ReadyAmong(_ context.Context, ids []uuid.UUID) (map[uuid.UUID]bool, error) {
	r.asked = append(r.asked, ids)
	out := map[uuid.UUID]bool{}
	for _, id := range ids {
		if r.ready[id] {
			out[id] = true
		}
	}
	return out, nil
}

// acquisitions is a subscriptions Acquisitions double.
type acquisitions map[uuid.UUID]string

func (a acquisitions) RecordAcquisition(_ context.Context, id uuid.UUID, channel string) error {
	a[id] = channel
	return nil
}

type setupEnv struct {
	svc   *application.Service
	store *biztest.Store
	clock *clock.Fixed
	acq   acquisitions
}

func newSetupEnv() setupEnv {
	e := setupEnv{store: biztest.NewStore(), clock: clock.NewFixed(time.Date(2026, 11, 2, 15, 0, 0, 0, time.UTC)), acq: acquisitions{}}
	e.svc = application.NewService(application.Deps{
		Store: e.store, Authz: biztest.Authorizer{}, Members: &biztest.Members{}, Owners: &biztest.Owners{}, Trials: &biztest.Trials{},
		Places: biztest.Places{cali: caliCity}, Clock: e.clock, Acquisitions: e.acq,
	})
	return e
}

func (e setupEnv) create(t *testing.T, name string, coords bool) uuid.UUID {
	t.Helper()
	in := validInput()
	in.Name, in.OwnerEmail = name, "d@example.com"
	if !coords {
		in.Latitude, in.Longitude = nil, nil
	}
	b, err := e.svc.CreateBusiness(context.Background(), admin, in)
	if err != nil {
		t.Fatal(err)
	}
	return b.ID()
}

func TestAcquisitionChannelOnCreation(t *testing.T) {
	e := newSetupEnv()
	in := validInput()
	in.OwnerEmail, in.AcquisitionChannel = "d@example.com", "TIKTOK"
	b, err := e.svc.CreateBusiness(t.Context(), admin, in)
	if err != nil {
		t.Fatal(err)
	}
	if e.acq[b.ID()] != "TIKTOK" {
		t.Fatalf("%v", e.acq)
	}
	// Without an answer the subscriptions module records UNKNOWN.
	id := e.create(t, "Sin Canal", true)
	if ch, ok := e.acq[id]; !ok || ch != "" {
		t.Fatalf("%q %v", ch, ok)
	}
	in.AcquisitionChannel = "RADIO"
	_, err = e.svc.CreateBusiness(t.Context(), admin, in)
	var verr *application.ValidationError
	if !errors.As(err, &verr) || len(verr.Fields) != 1 || verr.Fields[0] != (application.FieldError{Field: "acquisitionChannel", Code: application.CodeInvalidChannel}) {
		t.Fatalf("%v", err)
	}
}

func TestStampCompletedSetups(t *testing.T) {
	e := newSetupEnv()
	ready, notReady, noCoords := e.create(t, "Lista Uno", true), e.create(t, "Sin Servicios", true), e.create(t, "Sin Mapa", false)
	// Without the catalog nothing is stamped.
	if n, err := e.svc.StampCompletedSetups(t.Context()); err != nil || n != 0 {
		t.Fatalf("%d %v", n, err)
	}
	r := &readiness{ready: map[uuid.UUID]bool{ready: true, noCoords: true}}
	e.svc.SetReadiness(r)
	e.clock.Advance(36 * time.Hour) // 2026-11-04 03:00 UTC: November 3 in Bogotá
	n, err := e.svc.StampCompletedSetups(t.Context())
	if err != nil || n != 1 {
		t.Fatalf("%d %v", n, err)
	}
	// The business without coordinates is not even asked.
	if len(r.asked) != 1 || len(r.asked[0]) != 2 {
		t.Fatalf("asked %v", r.asked)
	}
	at, ok := e.store.SetupOf(ready)
	if !ok || !at.Equal(e.clock.Now()) {
		t.Fatalf("%s %v", at, ok)
	}
	// Stamped once: later runs leave it.
	r.ready[notReady] = true
	e.clock.Advance(24 * time.Hour)
	if n, err := e.svc.StampCompletedSetups(t.Context()); err != nil || n != 1 {
		t.Fatalf("%d %v", n, err)
	}
	if again, _ := e.store.SetupOf(ready); !again.Equal(at) {
		t.Fatalf("restamped %s", again)
	}

	q := period.Query{From: "2026-11-01", To: "2026-11-07", GroupBy: "week"}
	if _, err := e.svc.SetupMetrics(t.Context(), someone, q); !errors.Is(err, authz.ErrForbidden) {
		t.Fatalf("not admin: %v", err)
	}
	m, err := e.svc.SetupMetrics(t.Context(), admin, q)
	if err != nil {
		t.Fatal(err)
	}
	if m.Total != 3 || m.Completed != 2 || m.Pending != 1 {
		t.Fatalf("now %+v", m)
	}
	// Weeks of Monday October 26 and Monday November 2 (Bogotá).
	if len(m.Series) != 2 || m.Series[0].Period != "2026-10-26" || m.Series[1].Period != "2026-11-02" {
		t.Fatalf("series %+v", m.Series)
	}
	w := m.Series[1].Value
	if w.Completed != 2 || w.Registered != 3 || w.RegisteredCompleted != 2 || *w.CompletedPercent() != 67 {
		t.Fatalf("week %+v", w)
	}
	// 1.5 and 2.5 days after the registration.
	if w.AverageDaysToComplete == nil || *w.AverageDaysToComplete != 2 || *m.Totals.AverageDaysToComplete != 2 {
		t.Fatalf("days %v", w.AverageDaysToComplete)
	}
	if m.Series[0].Value.AverageDaysToComplete != nil || m.Series[0].Value.CompletedPercent() != nil {
		t.Fatalf("empty week %+v", m.Series[0].Value)
	}
}
