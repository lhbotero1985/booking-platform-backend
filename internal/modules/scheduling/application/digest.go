package application

// Daily notice of the appointments left open (FID-2, ADR-0043, P80): the stamps of the loyalty
// program depend on the staff completing each appointment, so at 20:00 in the business's time
// zone each professional gets one email with the appointments of that day that already ended and
// are still open (neither completed nor marked as no-show). At most one per professional and day.

import (
	"context"
	"time"

	"github.com/google/uuid"
)

// DigestHour is the local hour of the daily notice.
const DigestHour = 20

// digestWindow is how far back the hourly search looks for open appointments that ended (more
// than a day, whatever the time zone).
const digestWindow = 26 * time.Hour

// OpenAppointment is an appointment of the day that ended and is still open.
type OpenAppointment struct {
	ID, BusinessID, ProfessionalID uuid.UUID
	Start                          time.Time // UTC
	CustomerName, ServiceName      string
}

// StaffDigest is the daily notice of a professional: Day is the local date and Location the
// business's time zone (to show the times).
type StaffDigest struct {
	BusinessID, ProfessionalID uuid.UUID
	Day                        time.Time
	Location                   *time.Location
	Appointments               []OpenAppointment
}

// DigestSender delivers a daily notice by email (to the professional or, without an account, to
// the owners).
type DigestSender interface {
	SendStaffDigest(ctx context.Context, d StaffDigest) error
}

// DigestTx is the persistence of the daily notices.
type DigestTx interface {
	// OpenAppointmentsEnded lists the open appointments whose end is in (since, until], by
	// business, professional and start.
	OpenAppointmentsEnded(ctx context.Context, since, until time.Time) ([]OpenAppointment, error)
	// InsertStaffDigest records the notice of a professional for a local date; false when it was
	// already sent.
	InsertStaffDigest(ctx context.Context, businessID, professionalID uuid.UUID, day time.Time, appointments int, at time.Time) (bool, error)
}

// SetDigestSender enables the daily notices (worker). Call once, before running.
func (s *Service) SetDigestSender(d DigestSender) { s.digests = d }

// SendStaffDigests sends the daily notices of the businesses where it is DigestHour now; returns
// how many were sent. Each one is recorded in the same transaction as its email: a failed email
// is retried by the next run of that hour, one already sent is never sent again.
func (s *Service) SendStaffDigests(ctx context.Context) (int, error) {
	if s.digests == nil {
		return 0, nil
	}
	now := s.d.Clock.Now()
	var open []OpenAppointment
	err := s.d.Store.WithinTx(ctx, func(ctx context.Context, tx Tx) (err error) {
		open, err = tx.OpenAppointmentsEnded(ctx, now.Add(-digestWindow), now)
		return err
	})
	if err != nil || len(open) == 0 {
		return 0, err
	}
	sent := 0
	for _, d := range s.digestsDue(ctx, open, now) {
		err := s.d.Store.WithinTx(ctx, func(ctx context.Context, tx Tx) error {
			first, err := tx.InsertStaffDigest(ctx, d.BusinessID, d.ProfessionalID, d.Day, len(d.Appointments), now)
			if err != nil || !first {
				return err
			}
			if err := s.digests.SendStaffDigest(ctx, d); err != nil {
				return err
			}
			sent++
			return nil
		})
		if err != nil {
			return sent, err
		}
	}
	return sent, nil
}

// digestsDue groups the open appointments of the businesses where it is DigestHour now by
// professional, keeping those of the local day.
func (s *Service) digestsDue(ctx context.Context, open []OpenAppointment, now time.Time) []StaffDigest {
	var out []StaffDigest
	zones := map[uuid.UUID]*time.Location{}
	for _, a := range open {
		loc, seen := zones[a.BusinessID]
		if !seen {
			loc = nil
			if pol, err := s.d.Businesses.BookingPolicyOf(ctx, a.BusinessID); err == nil {
				if l, err := location(pol); err == nil && now.In(l).Hour() == DigestHour {
					loc = l
				}
			}
			zones[a.BusinessID] = loc // nil: not its hour (or the business is gone)
		}
		if loc == nil {
			continue
		}
		local := now.In(loc)
		day := time.Date(local.Year(), local.Month(), local.Day(), 0, 0, 0, 0, time.UTC)
		if st := a.Start.In(loc); st.Year() != local.Year() || st.YearDay() != local.YearDay() {
			continue // an appointment of another day
		}
		if n := len(out); n > 0 && out[n-1].BusinessID == a.BusinessID && out[n-1].ProfessionalID == a.ProfessionalID {
			out[n-1].Appointments = append(out[n-1].Appointments, a)
			continue
		}
		out = append(out, StaffDigest{BusinessID: a.BusinessID, ProfessionalID: a.ProfessionalID, Day: day, Location: loc, Appointments: []OpenAppointment{a}})
	}
	return out
}
