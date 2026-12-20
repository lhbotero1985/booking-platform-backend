package application

import (
	"context"
	"errors"
	"slices"
	"time"

	"github.com/google/uuid"

	identity "github.com/lhbotero1985/booking-platform-backend/internal/modules/identity/contract"
	scheduling "github.com/lhbotero1985/booking-platform-backend/internal/modules/scheduling/contract"
	waitlist "github.com/lhbotero1985/booking-platform-backend/internal/modules/waitlist/contract"
	"github.com/lhbotero1985/booking-platform-backend/internal/modules/waitlist/domain"
)

// AppointmentEventRecorded implements scheduling.EventListener (LE-2), in the appointment's
// transaction: a booking or a new time that fulfills an entry of the same customer closes it as
// BOOKED; a cancellation or a change of time or professional frees a time, so the search of the
// business is queued when someone is waiting.
func (s *Service) AppointmentEventRecorded(ctx context.Context, e scheduling.AppointmentEvent) error {
	books := (e.Type == scheduling.EventCreated || e.Type == scheduling.EventRescheduled) && e.Status != scheduling.StatusCancelled
	frees := e.Type == scheduling.EventCancelled || e.Type == scheduling.EventRescheduled || e.Type == scheduling.EventReassigned
	if !books && !frees {
		return nil
	}
	return s.store.WithinTx(ctx, func(ctx context.Context, tx Tx) error {
		if books && (e.CustomerUserID != uuid.Nil || e.CustomerID != uuid.Nil) {
			entries, err := tx.BookedBy(ctx, e.BusinessID, e.CustomerUserID, e.CustomerID, e.ServiceID, e.Start)
			if err != nil {
				return err
			}
			for _, en := range entries {
				if err := en.Close(domain.StatusBooked, e.AppointmentID, e.At); err != nil {
					continue
				}
				if err := tx.CloseEntry(ctx, en); err != nil {
					return err
				}
			}
		}
		if !frees {
			return nil
		}
		active, err := tx.ActiveEntries(ctx, e.BusinessID)
		if err != nil || len(active) == 0 {
			return err
		}
		return tx.EnqueueMatch(ctx, e.BusinessID, time.Time{})
	})
}

// Match offers the free times of the business to the customers waiting (LE-2, D1): in order of
// arrival, at most domain.WaveSize open offers per day, one per customer and run; when someone
// had to wait, it runs again when the oldest open offer of the wave ends. Returns the offers made.
func (s *Service) Match(ctx context.Context, businessID uuid.UUID) (int, error) {
	made := 0
	err := s.store.WithinTx(ctx, func(ctx context.Context, tx Tx) error {
		if err := tx.LockBusiness(ctx, businessID); err != nil {
			return err
		}
		entries, err := tx.ActiveEntries(ctx, businessID)
		if err != nil || len(entries) == 0 {
			return err
		}
		b, err := s.avail.PublicBusiness(ctx, businessID)
		if errors.Is(err, ErrNotFound) {
			return nil // no longer takes bookings: nothing to offer
		}
		if err != nil {
			return err
		}
		off, err := s.avail.Offering(ctx, b)
		if err != nil {
			return err
		}
		ids := make([]uuid.UUID, len(entries))
		for i, e := range entries {
			ids[i] = e.ID
		}
		offers, err := tx.OffersOf(ctx, businessID, ids)
		if err != nil {
			return err
		}
		now := s.clock.Now()
		plan, err := s.plan(ctx, b, off, entries, offers, now)
		if err != nil {
			return err
		}
		picked, more := domain.PlanWave(plan.waiting, plan.open)
		for _, c := range picked {
			ok, err := s.offer(ctx, tx, b, c, now)
			if err != nil {
				return err
			}
			if ok {
				made++
			}
		}
		if !more {
			return nil
		}
		next := now.Add(domain.WaveWait)
		if !plan.oldestOpen.IsZero() && plan.oldestOpen.Add(domain.WaveWait).Before(next) {
			next = plan.oldestOpen.Add(domain.WaveWait)
		}
		return tx.EnqueueMatch(ctx, businessID, next)
	})
	return made, err
}

type matchPlan struct {
	waiting    []domain.Waiting
	open       map[time.Time]int // open offers per day whose time is still free
	oldestOpen time.Time
}

type freeKey struct {
	service, professional uuid.UUID
	date                  time.Time
}

// plan computes, for every active entry, the free times that fit it and were not offered to it,
// and the open offers of each day whose time is still free.
func (s *Service) plan(ctx context.Context, b Business, off Offering, entries []domain.Entry, offers []domain.Offer, now time.Time) (matchPlan, error) {
	free := map[freeKey]map[time.Time]bool{}
	starts := func(service, pro uuid.UUID, date time.Time) (map[time.Time]bool, error) {
		k := freeKey{service, pro, date}
		if m, ok := free[k]; ok {
			return m, nil
		}
		list, err := s.avail.FreeStarts(ctx, b, service, pro, date)
		if err != nil {
			return nil, err
		}
		m := make(map[time.Time]bool, len(list))
		for _, t := range list {
			m[t.UTC()] = true
		}
		free[k] = m
		return m, nil
	}
	byEntry := map[uuid.UUID][]domain.Offer{}
	for _, o := range offers {
		byEntry[o.EntryID] = append(byEntry[o.EntryID], o)
	}
	p := matchPlan{open: map[time.Time]int{}}
	for _, e := range entries {
		if e.Over(now) {
			continue
		}
		svc, ok := off.Services[e.ServiceID]
		if !ok {
			continue // the service is no longer bookable
		}
		offered := map[domain.Slot]bool{}
		for _, o := range byEntry[e.ID] {
			offered[domain.Slot{ProfessionalID: o.ProfessionalID, Start: o.Start.UTC()}] = true
			if !o.Open(now) || !now.Before(o.Start) {
				continue
			}
			m, err := starts(e.ServiceID, o.ProfessionalID, e.Date)
			if err != nil {
				return matchPlan{}, err
			}
			if m[o.Start.UTC()] {
				p.open[e.Date]++
				if p.oldestOpen.IsZero() || o.CreatedAt.Before(p.oldestOpen) {
					p.oldestOpen = o.CreatedAt
				}
			}
		}
		pros := svc.ProfessionalIDs
		if e.ProfessionalID != uuid.Nil {
			if !contains(pros, e.ProfessionalID) {
				continue
			}
			pros = []uuid.UUID{e.ProfessionalID}
		}
		w := domain.Waiting{Entry: e}
		for _, pro := range pros {
			m, err := starts(e.ServiceID, pro, e.Date)
			if err != nil {
				return matchPlan{}, err
			}
			for t := range m {
				sl := domain.Slot{ProfessionalID: pro, Start: t}
				if e.Fits(t, now) && !offered[sl] {
					w.Slots = append(w.Slots, sl)
				}
			}
		}
		sortSlots(w.Slots)
		p.waiting = append(p.waiting, w)
	}
	return p, nil
}

// offer records an offer and tells the listener, in the run's transaction.
func (s *Service) offer(ctx context.Context, tx Tx, b Business, c domain.Candidate, now time.Time) (bool, error) {
	o := domain.Offer{
		ID: uuid.Must(uuid.NewV7()), BusinessID: b.ID, EntryID: c.Entry.ID, ProfessionalID: c.Slot.ProfessionalID,
		Start: c.Slot.Start, CreatedAt: now,
	}
	inserted, err := tx.InsertOffer(ctx, o)
	if err != nil || !inserted || s.offers == nil {
		return inserted, err
	}
	who, err := s.contactOf(ctx, c.Entry)
	if err != nil {
		return false, err
	}
	return true, s.offers.WaitlistOfferMade(ctx, waitlist.OfferMade{
		OfferID: o.ID, BusinessID: b.ID, EntryID: c.Entry.ID, ProfessionalID: o.ProfessionalID, Start: o.Start,
		Phone: who.Phone, Location: b.Location, At: now,
	})
}

// Expire closes the entries whose window ended and deletes those closed more than
// domain.Retention ago (D9). Returns how many expired and how many were deleted.
func (s *Service) Expire(ctx context.Context) (int, int, error) {
	now := s.clock.Now()
	var expired, purged int
	err := s.store.WithinTx(ctx, func(ctx context.Context, tx Tx) (err error) {
		if expired, err = tx.ExpireOver(ctx, now); err != nil {
			return err
		}
		purged, err = tx.PurgeClosed(ctx, now.Add(-domain.Retention))
		return err
	})
	return expired, purged, err
}

// OfferState implements contract.Offers (LE-3): an offer is still valid while its entry waits,
// its time did not start and is still free.
func (s *Service) OfferState(ctx context.Context, businessID, offerID uuid.UUID) (waitlist.OfferState, error) {
	var (
		o  domain.Offer
		e  domain.Entry
		ok bool
	)
	if err := s.store.WithinTx(ctx, func(ctx context.Context, tx Tx) (err error) {
		o, e, ok, err = tx.Offer(ctx, businessID, offerID)
		return err
	}); err != nil {
		return waitlist.OfferState{}, err
	}
	if !ok {
		return waitlist.OfferState{}, waitlist.ErrOfferNotFound
	}
	st := waitlist.OfferState{
		BusinessID: businessID, EntryID: e.ID, UserID: e.UserID, CustomerID: e.CustomerID, ServiceID: e.ServiceID,
		ProfessionalID: o.ProfessionalID, Start: o.Start, Date: e.Date,
	}
	if e.Status != domain.StatusActive || !s.clock.Now().Before(o.Start) {
		return st, nil
	}
	b, err := s.avail.PublicBusiness(ctx, businessID)
	if errors.Is(err, ErrNotFound) {
		return st, nil
	}
	if err != nil {
		return waitlist.OfferState{}, err
	}
	starts, err := s.avail.FreeStarts(ctx, b, e.ServiceID, o.ProfessionalID, e.Date)
	if err != nil {
		return waitlist.OfferState{}, err
	}
	if !slices.ContainsFunc(starts, func(t time.Time) bool { return t.Equal(o.Start) }) {
		return st, nil
	}
	off, err := s.avail.Offering(ctx, b)
	if err != nil {
		return waitlist.OfferState{}, err
	}
	who, err := s.contactOf(ctx, e)
	if err != nil {
		return waitlist.OfferState{}, err
	}
	st.Valid = true
	st.CustomerName, st.CustomerEmail = who.Name, who.Email
	st.BusinessName, st.BusinessSlug, st.Location = b.Name, b.Slug, b.Location
	st.ServiceName, st.ProfessionalName = off.Services[e.ServiceID].Name, off.Professionals[o.ProfessionalID]
	return st, nil
}

// Metrics are the owner's figures of the waitlist (LE-6), since it exists.
type Metrics struct {
	Entries, Active, Notified, Booked, BookedAfterNotice, Expired, Canceled int
}

// Metrics returns the figures of the business to its OWNER.
func (s *Service) Metrics(ctx context.Context, p identity.Principal, businessID uuid.UUID) (Metrics, error) {
	if _, err := s.identity.RequireBusinessRole(ctx, p, businessID, identity.RolesOwner...); err != nil {
		return Metrics{}, err
	}
	var m Metrics
	err := s.store.WithinTx(ctx, func(ctx context.Context, tx Tx) (err error) {
		m, err = tx.Metrics(ctx, businessID)
		return err
	})
	return m, err
}

func sortSlots(s []domain.Slot) {
	slices.SortFunc(s, func(a, b domain.Slot) int {
		if c := a.Start.Compare(b.Start); c != 0 {
			return c
		}
		return slices.Compare(a.ProfessionalID[:], b.ProfessionalID[:])
	})
}
