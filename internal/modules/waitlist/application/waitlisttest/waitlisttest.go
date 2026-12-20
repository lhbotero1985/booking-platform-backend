// Package waitlisttest holds an in-memory waitlist store for the tests of other packages (the
// HTTP contract tests).
package waitlisttest

import (
	"context"
	"slices"
	"sync"
	"time"

	"github.com/google/uuid"

	"github.com/lhbotero1985/booking-platform-backend/internal/modules/waitlist/application"
	"github.com/lhbotero1985/booking-platform-backend/internal/modules/waitlist/domain"
	"github.com/lhbotero1985/booking-platform-backend/internal/platform/audit"
)

// Store is an in-memory application.Store. Transactions are not isolated: one mutex serializes
// them.
type Store struct {
	mu      sync.Mutex
	entries []domain.Entry
	offers  []domain.Offer
	matches []uuid.UUID
	audits  []audit.Entry
}

// NewStore returns an empty store.
func NewStore() *Store { return &Store{} }

// Audits returns the audit entries appended so far.
func (s *Store) Audits() []audit.Entry {
	s.mu.Lock()
	defer s.mu.Unlock()
	return slices.Clone(s.audits)
}

// Matches returns the businesses whose matching was queued, in order.
func (s *Store) Matches() []uuid.UUID {
	s.mu.Lock()
	defer s.mu.Unlock()
	return slices.Clone(s.matches)
}

// WithinTx implements application.Store.
func (s *Store) WithinTx(ctx context.Context, fn func(ctx context.Context, tx application.Tx) error) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	return fn(ctx, tx{s})
}

type tx struct{ s *Store }

var _ application.Tx = tx{}

func (t tx) find(match func(domain.Entry) bool) []domain.Entry {
	var out []domain.Entry
	for _, e := range t.s.entries {
		if match(e) {
			out = append(out, e)
		}
	}
	return out
}

func (t tx) InsertEntry(_ context.Context, e domain.Entry) error {
	t.s.entries = append(t.s.entries, e)
	return nil
}

func (t tx) Entry(_ context.Context, businessID, id uuid.UUID) (domain.Entry, bool, error) {
	got := t.find(func(e domain.Entry) bool { return e.BusinessID == businessID && e.ID == id })
	if len(got) == 0 {
		return domain.Entry{}, false, nil
	}
	return got[0], true, nil
}

func (t tx) EntryOfUser(_ context.Context, userID, id uuid.UUID) (domain.Entry, bool, error) {
	got := t.find(func(e domain.Entry) bool { return userID != uuid.Nil && e.UserID == userID && e.ID == id })
	if len(got) == 0 {
		return domain.Entry{}, false, nil
	}
	return got[0], true, nil
}

func (t tx) CloseEntry(_ context.Context, e domain.Entry) error {
	for i := range t.s.entries {
		if t.s.entries[i].ID == e.ID {
			t.s.entries[i].Status, t.s.entries[i].AppointmentID = e.Status, e.AppointmentID
			t.s.entries[i].ClosedAt, t.s.entries[i].UpdatedAt = e.ClosedAt, e.UpdatedAt
		}
	}
	return nil
}

func ofCustomer(e domain.Entry, userID, customerID uuid.UUID) bool {
	return (userID != uuid.Nil && e.UserID == userID) || (customerID != uuid.Nil && e.CustomerID == customerID)
}

func (t tx) ActiveOfCustomer(_ context.Context, businessID, userID, customerID uuid.UUID) ([]domain.Entry, error) {
	return t.find(func(e domain.Entry) bool {
		return e.BusinessID == businessID && e.Status == domain.StatusActive && ofCustomer(e, userID, customerID)
	}), nil
}

func (t tx) EntriesOfUser(_ context.Context, userID uuid.UUID, limit int) ([]domain.Entry, error) {
	got := t.find(func(e domain.Entry) bool { return e.UserID == userID && e.Status == domain.StatusActive })
	slices.Reverse(got)
	if len(got) > limit {
		got = got[:limit]
	}
	return got, nil
}

func (t tx) DayEntries(_ context.Context, businessID uuid.UUID, date time.Time) ([]domain.Entry, error) {
	return t.find(func(e domain.Entry) bool { return e.BusinessID == businessID && e.Date.Equal(date) }), nil
}

func (t tx) ActiveEntries(_ context.Context, businessID uuid.UUID) ([]domain.Entry, error) {
	return t.find(func(e domain.Entry) bool { return e.BusinessID == businessID && e.Status == domain.StatusActive }), nil
}

func (t tx) OffersOf(_ context.Context, businessID uuid.UUID, entryIDs []uuid.UUID) ([]domain.Offer, error) {
	var out []domain.Offer
	for _, o := range t.s.offers {
		if o.BusinessID == businessID && slices.Contains(entryIDs, o.EntryID) {
			out = append(out, o)
		}
	}
	return out, nil
}

func (t tx) InsertOffer(_ context.Context, o domain.Offer) (bool, error) {
	for _, x := range t.s.offers {
		if x.EntryID == o.EntryID && x.ProfessionalID == o.ProfessionalID && x.Start.Equal(o.Start) {
			return false, nil
		}
	}
	t.s.offers = append(t.s.offers, o)
	return true, nil
}

func (t tx) Offer(ctx context.Context, businessID, id uuid.UUID) (domain.Offer, domain.Entry, bool, error) {
	for _, o := range t.s.offers {
		if o.BusinessID == businessID && o.ID == id {
			e, ok, err := t.Entry(ctx, businessID, o.EntryID)
			return o, e, ok, err
		}
	}
	return domain.Offer{}, domain.Entry{}, false, nil
}

func (t tx) BookedBy(_ context.Context, businessID, userID, customerID, serviceID uuid.UUID, start time.Time) ([]domain.Entry, error) {
	return t.find(func(e domain.Entry) bool {
		return e.BusinessID == businessID && e.Status == domain.StatusActive && e.ServiceID == serviceID &&
			!start.Before(e.From) && start.Before(e.To) && ofCustomer(e, userID, customerID)
	}), nil
}

func (t tx) ExpireOver(_ context.Context, now time.Time) (int, error) {
	n := 0
	for i, e := range t.s.entries {
		if e.Status == domain.StatusActive && !e.To.After(now) {
			at := now
			t.s.entries[i].Status, t.s.entries[i].ClosedAt, t.s.entries[i].UpdatedAt = domain.StatusExpired, &at, now
			n++
		}
	}
	return n, nil
}

func (t tx) PurgeClosed(_ context.Context, before time.Time) (int, error) {
	kept, n := t.s.entries[:0], 0
	for _, e := range t.s.entries {
		if e.ClosedAt != nil && e.ClosedAt.Before(before) {
			n++
			continue
		}
		kept = append(kept, e)
	}
	t.s.entries = kept
	return n, nil
}

func (tx) LockBusiness(context.Context, uuid.UUID) error { return nil }

func (t tx) EnqueueMatch(_ context.Context, businessID uuid.UUID, _ time.Time) error {
	t.s.matches = append(t.s.matches, businessID)
	return nil
}

func (t tx) Metrics(_ context.Context, businessID uuid.UUID) (application.Metrics, error) {
	var m application.Metrics
	for _, e := range t.s.entries {
		if e.BusinessID != businessID {
			continue
		}
		m.Entries++
		offered, before := false, false
		for _, o := range t.s.offers {
			if o.EntryID == e.ID {
				offered = true
				before = before || (e.ClosedAt != nil && !o.CreatedAt.After(*e.ClosedAt))
			}
		}
		if offered {
			m.Notified++
		}
		switch e.Status {
		case domain.StatusActive:
			m.Active++
		case domain.StatusBooked:
			m.Booked++
			if before {
				m.BookedAfterNotice++
			}
		case domain.StatusExpired:
			m.Expired++
		case domain.StatusCancelled:
			m.Canceled++
		}
	}
	return m, nil
}

func (t tx) AppendAudit(_ context.Context, e *audit.Entry) error {
	if e != nil {
		t.s.audits = append(t.s.audits, *e)
	}
	return nil
}
