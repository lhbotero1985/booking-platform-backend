// Package schedtest provides an in-memory scheduling store for tests without PostgreSQL. It
// mimics the exclusion constraint and the idempotency key table; transactions are serialized by
// one mutex (PostgreSQL behavior is covered by the integration tests).
package schedtest

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"slices"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"

	"github.com/lhbotero1985/booking-platform-backend/internal/modules/scheduling/application"
	"github.com/lhbotero1985/booking-platform-backend/internal/modules/scheduling/domain"
	"github.com/lhbotero1985/booking-platform-backend/internal/platform/period"
)

type key struct {
	user uuid.UUID
	key  string
}

type idem struct {
	fingerprint string
	appointment uuid.UUID
}

// Event is a recorded appointment event.
type Event struct {
	AppointmentID uuid.UUID
	Type          domain.EventType
	Actor         uuid.UUID
	Event         domain.Event
}

// Store is the in-memory store.
type Store struct {
	mu           sync.Mutex
	Appointments map[uuid.UUID]domain.Appointment
	Customers    map[uuid.UUID]domain.BusinessCustomer
	Events       []Event
	Reviews      map[uuid.UUID]domain.Review
	keys         map[key]idem
	// Digests are the daily notices recorded (FID-2): business, professional and local date.
	Digests map[string]int
}

// NewStore returns an empty store.
func NewStore() *Store {
	return &Store{Appointments: map[uuid.UUID]domain.Appointment{}, Customers: map[uuid.UUID]domain.BusinessCustomer{}, Reviews: map[uuid.UUID]domain.Review{}, keys: map[key]idem{},
		Digests: map[string]int{}}
}

// WithinTx implements application.Store: all-or-nothing on a copy, one transaction at a time.
func (s *Store) WithinTx(ctx context.Context, fn func(ctx context.Context, tx application.Tx) error) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	t := &tx{s: s, appts: map[uuid.UUID]domain.Appointment{}, customers: map[uuid.UUID]domain.BusinessCustomer{}, keys: map[key]idem{}, reviews: map[uuid.UUID]domain.Review{},
		digests: maps.Clone(s.Digests)}
	for id, r := range s.Reviews {
		t.reviews[id] = r
	}
	for id, a := range s.Appointments {
		t.appts[id] = a
	}
	for id, c := range s.Customers {
		t.customers[id] = c
	}
	for k, v := range s.keys {
		t.keys[k] = v
	}
	events := append([]Event(nil), s.Events...)
	t.events = events
	if err := fn(ctx, t); err != nil {
		return err
	}
	s.Appointments, s.Customers, s.keys, s.Events, s.Reviews, s.Digests = t.appts, t.customers, t.keys, t.events, t.reviews, t.digests
	return nil
}

type tx struct {
	s         *Store
	customers map[uuid.UUID]domain.BusinessCustomer
	appts     map[uuid.UUID]domain.Appointment
	keys      map[key]idem
	events    []Event
	reviews   map[uuid.UUID]domain.Review
	digests   map[string]int
}

// DigestKey is the key of Store.Digests.
func DigestKey(businessID, professionalID uuid.UUID, day time.Time) string {
	return fmt.Sprintf("%s/%s/%s", businessID, professionalID, day.Format(time.DateOnly))
}

func (t *tx) OpenAppointmentsEnded(_ context.Context, since, until time.Time) ([]application.OpenAppointment, error) {
	var out []application.OpenAppointment
	for _, a := range t.appts {
		if a.Status.Occupies() && a.End.After(since) && !a.End.After(until) {
			out = append(out, application.OpenAppointment{
				ID: a.ID, BusinessID: a.BusinessID, ProfessionalID: a.ProfessionalID, Start: a.Start,
				CustomerName: a.Customer.Name, ServiceName: a.Service.Name,
			})
		}
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].BusinessID != out[j].BusinessID {
			return out[i].BusinessID.String() < out[j].BusinessID.String()
		}
		if out[i].ProfessionalID != out[j].ProfessionalID {
			return out[i].ProfessionalID.String() < out[j].ProfessionalID.String()
		}
		return out[i].Start.Before(out[j].Start)
	})
	return out, nil
}

func (t *tx) InsertStaffDigest(_ context.Context, businessID, professionalID uuid.UUID, day time.Time, appointments int, _ time.Time) (bool, error) {
	k := DigestKey(businessID, professionalID, day)
	if _, ok := t.digests[k]; ok {
		return false, nil
	}
	t.digests[k] = appointments
	return true, nil
}

func (t *tx) SetBookingTimeouts(context.Context) error { return nil }

func (t *tx) LockCustomerBookings(context.Context, uuid.UUID) error { return nil }

func (t *tx) LockPhoneBookings(context.Context, uuid.UUID, string) error { return nil }

func (t *tx) LockOnlineBookings(context.Context, uuid.UUID) error { return nil }

func (t *tx) OnlineAppointmentsBetween(_ context.Context, businessID uuid.UUID, from, to time.Time) (int, error) {
	n := 0
	for _, a := range t.appts {
		if a.BusinessID == businessID && a.CreatedVia != domain.ViaStaff && !a.CreatedAt.Before(from) && a.CreatedAt.Before(to) {
			n++
		}
	}
	return n, nil
}

func (t *tx) ActiveFutureAppointmentsOfPhone(_ context.Context, businessID uuid.UUID, phone string, now time.Time) (int, error) {
	n := 0
	for _, a := range t.appts {
		if a.BusinessID == businessID && a.Customer.Phone == phone && a.Start.After(now) &&
			(a.Status == domain.StatusPendingConfirmation || a.Status == domain.StatusConfirmed) {
			n++
		}
	}
	return n, nil
}

func (t *tx) ActiveFutureAppointmentsOf(_ context.Context, userID, businessID uuid.UUID, now time.Time) (total, inBusiness int, err error) {
	for _, a := range t.appts {
		if a.Customer.UserID != userID || !a.Start.After(now) ||
			(a.Status != domain.StatusPendingConfirmation && a.Status != domain.StatusConfirmed) {
			continue
		}
		total++
		if a.BusinessID == businessID {
			inBusiness++
		}
	}
	return total, inBusiness, nil
}

func (t *tx) ClaimIdempotencyKey(_ context.Context, userID uuid.UUID, k, fp string, _ time.Time) (bool, error) {
	if _, ok := t.keys[key{userID, k}]; ok {
		return false, nil
	}
	t.keys[key{userID, k}] = idem{fingerprint: fp}
	return true, nil
}

func (t *tx) IdempotencyKeyOf(_ context.Context, userID uuid.UUID, k string) (string, uuid.UUID, error) {
	v, ok := t.keys[key{userID, k}]
	if !ok {
		return "", uuid.Nil, errors.New("schedtest: no such key")
	}
	return v.fingerprint, v.appointment, nil
}

func (t *tx) SetIdempotencyAppointment(_ context.Context, userID uuid.UUID, k string, id uuid.UUID) error {
	v := t.keys[key{userID, k}]
	v.appointment = id
	t.keys[key{userID, k}] = v
	return nil
}

func (t *tx) InsertAppointment(_ context.Context, a domain.Appointment) error {
	for _, b := range t.appts {
		if b.ProfessionalID == a.ProfessionalID && b.Status.Occupies() && a.Status.Occupies() &&
			a.Start.Before(b.OccupiedUntil()) && b.Start.Before(a.OccupiedUntil()) {
			return application.ErrSlotUnavailable // the exclusion constraint
		}
	}
	t.appts[a.ID] = a
	return nil
}

func (t *tx) InsertAppointmentEvent(_ context.Context, _, appointmentID uuid.UUID, e domain.Event) error {
	t.events = append(t.events, Event{AppointmentID: appointmentID, Type: e.Type, Actor: e.Actor, Event: e})
	return nil
}

func (t *tx) LockAppointment(ctx context.Context, id uuid.UUID) (domain.Appointment, error) {
	return t.AppointmentByID(ctx, id)
}

func (t *tx) UpdateAppointment(_ context.Context, a domain.Appointment, version int) error {
	cur, ok := t.appts[a.ID]
	if !ok || cur.Version != version {
		return application.ErrAppointmentChanged
	}
	for _, b := range t.appts {
		if b.ID != a.ID && b.ProfessionalID == a.ProfessionalID && b.Status.Occupies() && a.Status.Occupies() &&
			a.Start.Before(b.OccupiedUntil()) && b.Start.Before(a.OccupiedUntil()) {
			return application.ErrSlotUnavailable
		}
	}
	a.Version = version + 1
	t.appts[a.ID] = a
	return nil
}

func (t *tx) AppointmentEvents(_ context.Context, appointmentID uuid.UUID) ([]domain.Event, error) {
	var out []domain.Event
	for _, e := range t.events {
		if e.AppointmentID == appointmentID {
			out = append(out, e.Event)
		}
	}
	return out, nil
}

func (t *tx) AppointmentByID(_ context.Context, id uuid.UUID) (domain.Appointment, error) {
	a, ok := t.appts[id]
	if !ok {
		return domain.Appointment{}, application.ErrAppointmentNotFound
	}
	return a, nil
}

func after(a domain.Appointment, c *application.Cursor, ascending bool) bool {
	if c == nil {
		return true
	}
	if !a.Start.Equal(c.Start) {
		return a.Start.After(c.Start) == ascending
	}
	return (a.ID.String() > c.ID.String()) == ascending
}

func sortAppointments(out []domain.Appointment, ascending bool) {
	sort.Slice(out, func(i, j int) bool {
		if !out[i].Start.Equal(out[j].Start) {
			return out[i].Start.Before(out[j].Start) == ascending
		}
		return (out[i].ID.String() < out[j].ID.String()) == ascending
	})
}

func (t *tx) AgendaAppointments(_ context.Context, businessID uuid.UUID, professionalIDs []uuid.UUID, from, to time.Time, c *application.Cursor, limit int) ([]domain.Appointment, error) {
	var out []domain.Appointment
	for _, a := range t.appts {
		if a.BusinessID != businessID || a.Start.Before(from) || !a.Start.Before(to) || !after(a, c, true) {
			continue
		}
		if professionalIDs != nil && !slices.Contains(professionalIDs, a.ProfessionalID) {
			continue
		}
		out = append(out, a)
	}
	sortAppointments(out, true)
	if len(out) > limit {
		out = out[:limit]
	}
	return out, nil
}

func (t *tx) CustomerAppointments(_ context.Context, userID uuid.UUID, now time.Time, upcoming bool, c *application.Cursor, limit int) ([]domain.Appointment, error) {
	var out []domain.Appointment
	for _, a := range t.appts {
		if a.Customer.UserID != userID || a.Start.Before(now) != !upcoming || !after(a, c, upcoming) {
			continue
		}
		out = append(out, a)
	}
	sortAppointments(out, upcoming)
	if len(out) > limit {
		out = out[:limit]
	}
	return out, nil
}

func (t *tx) BusinessCustomerAppointments(_ context.Context, businessID, customerID uuid.UUID, professionalIDs []uuid.UUID, now time.Time, upcoming bool, c *application.Cursor, limit int) ([]domain.Appointment, error) {
	var out []domain.Appointment
	for _, a := range t.appts {
		if a.BusinessID != businessID || a.Customer.CustomerID != customerID || a.Start.Before(now) != !upcoming || !after(a, c, upcoming) {
			continue
		}
		if professionalIDs != nil && !slices.Contains(professionalIDs, a.ProfessionalID) {
			continue
		}
		out = append(out, a)
	}
	sortAppointments(out, upcoming)
	if len(out) > limit {
		out = out[:limit]
	}
	return out, nil
}

func (t *tx) StatsAppointments(_ context.Context, businessID uuid.UUID, from, to time.Time) ([]domain.StatsAppointment, error) {
	var out []domain.StatsAppointment
	for _, a := range t.appts {
		if a.BusinessID != businessID || a.Start.Before(from) || !a.Start.Before(to) {
			continue
		}
		out = append(out, domain.StatsAppointment{Start: a.Start, ProfessionalID: a.ProfessionalID, ServiceID: a.Service.ServiceID,
			CustomerID: a.Customer.CustomerID, ServiceName: a.Service.Name, Status: a.Status, PriceMinor: a.Service.PriceMinor,
			DurationMinutes: a.Service.DurationMinutes})
	}
	return out, nil
}

// FirstVisits works like the SQL query: the first COMPLETED appointment of each customer, by
// start then id, when it starts in [from, to).
func (t *tx) FirstVisits(_ context.Context, businessID uuid.UUID, from, to time.Time) ([]domain.FirstVisit, error) {
	first := map[uuid.UUID]domain.Appointment{}
	for _, a := range t.appts {
		if a.BusinessID != businessID || a.Status != domain.StatusCompleted || a.Customer.CustomerID == uuid.Nil {
			continue
		}
		f, ok := first[a.Customer.CustomerID]
		if !ok || a.Start.Before(f.Start) || (a.Start.Equal(f.Start) && a.ID.String() < f.ID.String()) {
			first[a.Customer.CustomerID] = a
		}
	}
	var out []domain.FirstVisit
	for c, a := range first {
		if !a.Start.Before(from) && a.Start.Before(to) {
			out = append(out, domain.FirstVisit{CustomerID: c, ProfessionalID: a.ProfessionalID, ServiceID: a.Service.ServiceID, Start: a.Start})
		}
	}
	return out, nil
}

func (t *tx) ActiveAppointments(_ context.Context, businessID, professionalID uuid.UUID, from, to time.Time) ([]domain.Booked, error) {
	var out []domain.Booked
	for _, a := range t.appts {
		if a.BusinessID == businessID && a.ProfessionalID == professionalID && a.Status.Occupies() &&
			a.Start.Before(to) && a.OccupiedUntil().After(from) {
			out = append(out, domain.Booked{ID: a.ID, Start: a.Start, End: a.End, Buffer: a.Buffer})
		}
	}
	return out, nil
}

func (t *tx) phoneTaken(c domain.BusinessCustomer) bool {
	for _, o := range t.customers {
		if o.ID != c.ID && o.BusinessID == c.BusinessID && o.Phone == c.Phone {
			return true
		}
	}
	return false
}

func (t *tx) InsertCustomer(_ context.Context, c domain.BusinessCustomer) error {
	if t.phoneTaken(c) {
		return application.ErrCustomerPhoneTaken
	}
	t.customers[c.ID] = c
	return nil
}

func (t *tx) UpdateCustomer(_ context.Context, c domain.BusinessCustomer) error {
	if _, ok := t.customers[c.ID]; !ok {
		return application.ErrCustomerNotFound
	}
	if t.phoneTaken(c) {
		return application.ErrCustomerPhoneTaken
	}
	t.customers[c.ID] = c
	return nil
}

func (t *tx) CustomerByID(_ context.Context, businessID, id uuid.UUID) (domain.BusinessCustomer, error) {
	c, ok := t.customers[id]
	if !ok || c.BusinessID != businessID {
		return domain.BusinessCustomer{}, application.ErrCustomerNotFound
	}
	return c, nil
}

func (t *tx) CustomerByPhone(_ context.Context, businessID uuid.UUID, phone string) (domain.BusinessCustomer, error) {
	for _, c := range t.customers {
		if c.BusinessID == businessID && c.Phone == phone {
			return c, nil
		}
	}
	return domain.BusinessCustomer{}, application.ErrCustomerNotFound
}

// ListCustomers unescapes the LIKE pattern and matches like the SQL query.
func (t *tx) ListCustomers(_ context.Context, businessID uuid.UUID, q string, limit int) ([]domain.BusinessCustomer, error) {
	q = strings.NewReplacer(`\%`, `%`, `\_`, `_`, `\`, `\`).Replace(q)
	var out []domain.BusinessCustomer
	for _, c := range t.customers {
		if c.BusinessID == businessID && (q == "" || strings.Contains(strings.ToLower(c.FullName), strings.ToLower(q)) || strings.Contains(c.Phone, q)) {
			out = append(out, c)
		}
	}
	sort.Slice(out, func(i, j int) bool { return strings.ToLower(out[i].FullName) < strings.ToLower(out[j].FullName) })
	if len(out) > limit {
		out = out[:limit]
	}
	return out, nil
}

func (t *tx) AppointmentsDuring(_ context.Context, businessID, professionalID uuid.UUID, from, to time.Time) ([]domain.Appointment, error) {
	var out []domain.Appointment
	for _, a := range t.appts {
		if a.BusinessID == businessID && a.ProfessionalID == professionalID && a.Status.Occupies() && a.Start.Before(to) && a.End.After(from) {
			out = append(out, a)
		}
	}
	sortAppointments(out, true)
	return out, nil
}

// ActivityRows implements application.Tx from the stored appointments, customers and reviews.
func (t *tx) ActivityRows(_ context.Context, r period.Range, top int) (application.ActivityRows, error) {
	in := func(at time.Time) bool { return !at.Before(r.Start()) && at.Before(r.End()) }
	out := application.ActivityRows{Customers: len(t.customers)}
	type sk struct {
		p  string
		st domain.Status
	}
	byStatus := map[sk]int{}
	tops := map[uuid.UUID]*application.TopBusinessRow{}
	for _, a := range t.appts {
		if !in(a.Start) {
			continue
		}
		byStatus[sk{r.Label(a.Start), a.Status}]++
		if a.Status == domain.StatusCancelled {
			continue
		}
		row, ok := tops[a.BusinessID]
		if !ok {
			row = &application.TopBusinessRow{BusinessID: a.BusinessID}
			tops[a.BusinessID] = row
		}
		row.Appointments++
		if a.Status == domain.StatusCompleted {
			row.Completed++
		}
	}
	for k, n := range byStatus {
		out.Appointments = append(out.Appointments, application.StatusCount{Period: k.p, Status: k.st, Count: n})
	}
	booked := map[string]int{}
	firsts := map[uuid.UUID]time.Time{}
	for _, a := range t.appts {
		if a.Status == domain.StatusCancelled {
			continue
		}
		if in(a.CreatedAt) {
			booked[r.Label(a.CreatedAt)]++
		}
		if at, ok := firsts[a.BusinessID]; !ok || a.CreatedAt.Before(at) {
			firsts[a.BusinessID] = a.CreatedAt
		}
	}
	for p, n := range booked {
		out.Booked = append(out.Booked, period.Count{Period: p, Count: n})
	}
	out.BusinessesWithBookings = len(firsts)
	for id, at := range firsts {
		if in(at) {
			out.FirstBookings = append(out.FirstBookings, application.FirstBooking{BusinessID: id, At: at})
		}
	}
	newCustomers := map[string]int{}
	for _, c := range t.customers {
		if in(c.CreatedAt) {
			newCustomers[r.Label(c.CreatedAt)]++
		}
	}
	for p, n := range newCustomers {
		out.NewCustomers = append(out.NewCustomers, period.Count{Period: p, Count: n})
	}
	reviews := map[string]*application.ReviewCount{}
	for _, rv := range t.reviews {
		if !rv.HiddenAt.IsZero() || !in(rv.CreatedAt) {
			continue
		}
		p := r.Label(rv.CreatedAt)
		c, ok := reviews[p]
		if !ok {
			c = &application.ReviewCount{Period: p}
			reviews[p] = c
		}
		c.Reviews++
		c.BusinessRatingSum += rv.BusinessRating
		c.ProfessionalRatingSum += rv.ProfessionalRating
	}
	for _, c := range reviews {
		out.Reviews = append(out.Reviews, *c)
	}
	for _, row := range tops {
		out.Top = append(out.Top, *row)
	}
	sort.Slice(out.Top, func(i, j int) bool {
		x, y := out.Top[i], out.Top[j]
		return x.Appointments > y.Appointments || (x.Appointments == y.Appointments && x.BusinessID.String() < y.BusinessID.String())
	})
	if len(out.Top) > top {
		out.Top = out.Top[:top]
	}
	return out, nil
}

func (t *tx) CustomersByEmail(_ context.Context, email string, limit int) ([]application.CustomerRef, error) {
	var out []application.CustomerRef
	for _, c := range t.customers {
		if c.Email != "" && strings.EqualFold(c.Email, email) {
			out = append(out, application.CustomerRef{BusinessID: c.BusinessID, CustomerID: c.ID})
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].CustomerID.String() < out[j].CustomerID.String() })
	if len(out) > limit {
		out = out[:limit]
	}
	return out, nil
}

func (t *tx) CustomersOfAccount(_ context.Context, userID uuid.UUID, limit int) ([]application.CustomerRef, error) {
	var out []application.CustomerRef
	for _, c := range t.customers {
		if c.UserID != uuid.Nil && c.UserID == userID {
			out = append(out, application.CustomerRef{BusinessID: c.BusinessID, CustomerID: c.ID})
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].BusinessID.String() < out[j].BusinessID.String() })
	if len(out) > limit {
		out = out[:limit]
	}
	return out, nil
}
