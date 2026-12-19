package application_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/lhbotero1985/booking-platform-backend/internal/modules/scheduling/application"
	"github.com/lhbotero1985/booking-platform-backend/internal/modules/scheduling/application/schedtest"
	"github.com/lhbotero1985/booking-platform-backend/internal/modules/scheduling/domain"
)

type fakeDigests struct {
	sent []application.StaffDigest
	err  error
}

func (f *fakeDigests) SendStaffDigest(_ context.Context, d application.StaffDigest) error {
	if f.err != nil {
		return f.err
	}
	f.sent = append(f.sent, d)
	return nil
}

func TestSendStaffDigests(t *testing.T) {
	ctx := context.Background()
	e := newBookingEnv(t)
	bog, _ := time.LoadLocation("America/Bogota")
	other := uuid.Must(uuid.NewV7())
	add := func(pro uuid.UUID, start time.Time, st domain.Status, name string) uuid.UUID {
		a := domain.Appointment{
			ID: uuid.Must(uuid.NewV7()), BusinessID: e.biz, ProfessionalID: pro, Start: start.UTC(), End: start.Add(30 * time.Minute).UTC(),
			Status: st, Customer: domain.Customer{Name: name}, Service: domain.ServiceSnapshot{Name: "Corte"},
		}
		e.store.Appointments[a.ID] = a
		return a.ID
	}
	// Tuesday 2030-03-05 in Bogotá: two open appointments of e.pro (out of order), one of another
	// professional, one completed, one no-show, one of the day before and one that has not ended.
	late := add(e.pro, e.day(15, 0), domain.StatusConfirmed, "Laura")
	early := add(e.pro, e.day(9, 0), domain.StatusPendingConfirmation, "Carlos")
	theirs := add(other, e.day(10, 0), domain.StatusInProgress, "Marta")
	add(e.pro, e.day(11, 0), domain.StatusCompleted, "Pedro")
	add(e.pro, e.day(12, 0), domain.StatusNoShow, "Sofía")
	add(e.pro, time.Date(2030, 3, 4, 19, 0, 0, 0, bog), domain.StatusConfirmed, "Ayer")
	add(e.pro, e.day(20, 15), domain.StatusConfirmed, "Noche")

	digests := &fakeDigests{}

	// Without a sender (the API) nothing happens.
	e.clk.Set(e.day(20, 5))
	if n, err := e.svc.SendStaffDigests(ctx); n != 0 || err != nil {
		t.Fatalf("no sender: %d %v", n, err)
	}
	e.svc.SetDigestSender(digests)

	// 19:30 local: not the hour yet.
	e.clk.Set(e.day(19, 30))
	if n, err := e.svc.SendStaffDigests(ctx); n != 0 || err != nil || len(digests.sent) != 0 {
		t.Fatalf("19:30: %d %v %+v", n, err, digests.sent)
	}

	// A failed email is not recorded: the next run of the hour retries it.
	e.clk.Set(e.day(20, 5))
	digests.err = errors.New("smtp down")
	if _, err := e.svc.SendStaffDigests(ctx); err == nil {
		t.Fatal("want the send error")
	}
	if len(e.store.Digests) != 0 {
		t.Fatalf("recorded a failed notice: %v", e.store.Digests)
	}
	digests.err = nil

	e.clk.Set(e.day(20, 35))
	n, err := e.svc.SendStaffDigests(ctx)
	if err != nil || n != 2 || len(digests.sent) != 2 {
		t.Fatalf("20:35: %d %v %+v", n, err, digests.sent)
	}
	byPro := map[uuid.UUID]application.StaffDigest{}
	for _, d := range digests.sent {
		byPro[d.ProfessionalID] = d
	}
	mine := byPro[e.pro]
	if len(mine.Appointments) != 2 || mine.Appointments[0].ID != early || mine.Appointments[1].ID != late {
		t.Errorf("e.pro: %+v", mine.Appointments)
	}
	if mine.Day.Format(time.DateOnly) != "2030-03-05" || mine.Location.String() != "America/Bogota" || mine.BusinessID != e.biz {
		t.Errorf("day/location: %+v", mine)
	}
	if o := byPro[other]; len(o.Appointments) != 1 || o.Appointments[0].ID != theirs {
		t.Errorf("other: %+v", o)
	}
	day := time.Date(2030, 3, 5, 0, 0, 0, 0, time.UTC)
	if e.store.Digests[schedtest.DigestKey(e.biz, e.pro, day)] != 2 || e.store.Digests[schedtest.DigestKey(e.biz, other, day)] != 1 {
		t.Errorf("recorded: %v", e.store.Digests)
	}

	// Once per professional and day.
	e.clk.Set(e.day(20, 55))
	if n, err := e.svc.SendStaffDigests(ctx); n != 0 || err != nil || len(digests.sent) != 2 {
		t.Fatalf("repeat: %d %v", n, err)
	}

	// 21:00: the hour is over.
	e.clk.Set(e.day(21, 5))
	add(e.pro, e.day(16, 0), domain.StatusConfirmed, "Tarde")
	if n, err := e.svc.SendStaffDigests(ctx); n != 0 || err != nil {
		t.Fatalf("21:05: %d %v", n, err)
	}
}
