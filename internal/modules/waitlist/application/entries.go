package application

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"

	identity "github.com/lhbotero1985/booking-platform-backend/internal/modules/identity/contract"
	scheduling "github.com/lhbotero1985/booking-platform-backend/internal/modules/scheduling/contract"
	"github.com/lhbotero1985/booking-platform-backend/internal/modules/waitlist/domain"
	"github.com/lhbotero1985/booking-platform-backend/internal/platform/audit"
)

// MaxMyEntries bounds the entries a customer lists.
const MaxMyEntries = 50

// JoinInput is a request to wait for a free time. ProfessionalID uuid.Nil: any professional who
// does the service.
type JoinInput struct {
	BusinessID, ServiceID, ProfessionalID uuid.UUID
	Date                                  string // YYYY-MM-DD, the business's calendar
	Window                                string
	// CustomerID: the customer of the business the staff adds (StaffAdd only).
	CustomerID uuid.UUID
}

// View is an entry with the names a screen shows.
type View struct {
	domain.Entry
	BusinessName, BusinessSlug    string
	ServiceName, ProfessionalName string // ProfessionalName "" for any professional
	// CustomerName and CustomerPhone: the staff's list only.
	CustomerName, CustomerPhone string
}

// Join puts the authenticated customer on the waitlist of a day (LE-1). Errors: ErrNotFound,
// ErrPhoneRequired, *ValidationError, *SlotsAvailableError (D3), ErrLimit, ErrDuplicate.
func (s *Service) Join(ctx context.Context, p identity.Principal, in JoinInput) (View, error) {
	if err := validateJoin(in); err != nil {
		return View{}, err
	}
	profile, err := s.identity.CustomerProfile(ctx, p.UserID)
	if errors.Is(err, identity.ErrPhoneRequired) {
		return View{}, ErrPhoneRequired
	}
	if err != nil {
		return View{}, err
	}
	b, off, entry, err := s.prepare(ctx, in, domain.SourceCustomer)
	if err != nil {
		return View{}, err
	}
	entry.UserID = p.UserID
	entry.CustomerID, err = s.recordOf(ctx, in.BusinessID, p.UserID)
	if err != nil {
		return View{}, err
	}
	if err := s.insert(ctx, entry, nil); err != nil {
		return View{}, err
	}
	return describe(entry, b, off, profile.FullName, profile.Phone), nil
}

// StaffAdd puts a customer of the business on the waitlist (LE-4, any member of the staff).
func (s *Service) StaffAdd(ctx context.Context, p identity.Principal, in JoinInput) (View, error) {
	if _, err := s.identity.RequireBusinessRole(ctx, p, in.BusinessID, identity.RolesStaff...); err != nil {
		return View{}, err
	}
	if err := validateJoin(in); err != nil {
		return View{}, err
	}
	if in.CustomerID == uuid.Nil {
		return View{}, &ValidationError{Fields: []FieldError{{"customerId", CodeRequired}}}
	}
	contact, err := s.customers.CustomerContact(ctx, in.BusinessID, in.CustomerID)
	if errors.Is(err, scheduling.ErrCustomerNotFound) {
		return View{}, ErrNotFound
	}
	if err != nil {
		return View{}, err
	}
	b, off, entry, err := s.prepare(ctx, in, domain.SourceStaff)
	if err != nil {
		return View{}, err
	}
	entry.CustomerID, entry.UserID, entry.CreatedBy = in.CustomerID, contact.UserID, p.UserID
	e := audit.New(ctx, entry.CreatedAt, AuditEntryAdded, audit.Success).Actor(p.UserID).Business(in.BusinessID).
		Resource("waitlist_entry", entry.ID.String())
	if err := s.insert(ctx, entry, e); err != nil {
		return View{}, err
	}
	return describe(entry, b, off, contact.Name, contact.Phone), nil
}

// JoinForAssistant puts a customer of the business on the waitlist from the WhatsApp assistant
// (LE-5): the customer accepted its proposal with a button, from the number of the record. No
// principal: the caller proved it. Same rules and errors as Join.
func (s *Service) JoinForAssistant(ctx context.Context, in JoinInput) (View, error) {
	if err := validateJoin(in); err != nil {
		return View{}, err
	}
	if in.CustomerID == uuid.Nil {
		return View{}, &ValidationError{Fields: []FieldError{{"customerId", CodeRequired}}}
	}
	contact, err := s.customers.CustomerContact(ctx, in.BusinessID, in.CustomerID)
	if errors.Is(err, scheduling.ErrCustomerNotFound) {
		return View{}, ErrNotFound
	}
	if err != nil {
		return View{}, err
	}
	b, off, entry, err := s.prepare(ctx, in, domain.SourceAssistant)
	if err != nil {
		return View{}, err
	}
	entry.CustomerID, entry.UserID = in.CustomerID, contact.UserID
	if err := s.insert(ctx, entry, nil); err != nil {
		return View{}, err
	}
	return describe(entry, b, off, contact.Name, contact.Phone), nil
}

func validateJoin(in JoinInput) error {
	var verr ValidationError
	if in.BusinessID == uuid.Nil {
		verr.add("businessId", CodeRequired)
	}
	if in.ServiceID == uuid.Nil {
		verr.add("serviceId", CodeRequired)
	}
	if in.Date == "" {
		verr.add("date", CodeRequired)
	} else if _, err := time.Parse(time.DateOnly, in.Date); err != nil {
		verr.add("date", CodeInvalid)
	}
	switch {
	case in.Window == "":
		verr.add("window", CodeRequired)
	case !domain.Window(in.Window).Valid():
		verr.add("window", CodeInvalid)
	}
	return verr.orNil()
}

// prepare checks the request against the business's offer and calendar and builds the entry: the
// service (and professional) must be bookable, the day inside the horizon and without free times
// that fit (D3).
func (s *Service) prepare(ctx context.Context, in JoinInput, src domain.Source) (Business, Offering, domain.Entry, error) {
	b, err := s.avail.PublicBusiness(ctx, in.BusinessID)
	if err != nil {
		return Business{}, Offering{}, domain.Entry{}, err
	}
	off, err := s.avail.Offering(ctx, b)
	if err != nil {
		return Business{}, Offering{}, domain.Entry{}, err
	}
	svc, ok := off.Services[in.ServiceID]
	if !ok || (in.ProfessionalID != uuid.Nil && !contains(svc.ProfessionalIDs, in.ProfessionalID)) {
		return Business{}, Offering{}, domain.Entry{}, ErrNotFound
	}
	date, _ := time.Parse(time.DateOnly, in.Date)
	now := s.clock.Now()
	today := localDay(now, b.Location)
	if date.Before(today) || date.After(today.AddDate(0, 0, b.MaxAdvanceDays)) {
		return Business{}, Offering{}, domain.Entry{}, &ValidationError{Fields: []FieldError{{"date", CodeOutOfRange}}}
	}
	entry, err := domain.NewEntry(uuid.Must(uuid.NewV7()), b.ID, in.ServiceID, in.ProfessionalID, date, domain.Window(in.Window), b.Location, src, now)
	if err != nil {
		return Business{}, Offering{}, domain.Entry{}, err
	}
	if !now.Before(entry.To) {
		return Business{}, Offering{}, domain.Entry{}, &ValidationError{Fields: []FieldError{{"window", CodeOutOfRange}}}
	}
	free, err := s.fitting(ctx, b, svc, entry, now)
	if err != nil {
		return Business{}, Offering{}, domain.Entry{}, err
	}
	if len(free) > 0 {
		return Business{}, Offering{}, domain.Entry{}, &SlotsAvailableError{Slots: free}
	}
	return b, off, entry, nil
}

// fitting lists the free times that fit the entry now, earliest first.
func (s *Service) fitting(ctx context.Context, b Business, svc OfferedService, e domain.Entry, now time.Time) ([]domain.Slot, error) {
	pros := svc.ProfessionalIDs
	if e.ProfessionalID != uuid.Nil {
		pros = []uuid.UUID{e.ProfessionalID}
	}
	var out []domain.Slot
	for _, pro := range pros {
		starts, err := s.avail.FreeStarts(ctx, b, e.ServiceID, pro, e.Date)
		if err != nil {
			return nil, err
		}
		for _, st := range starts {
			if e.Fits(st, now) {
				out = append(out, domain.Slot{ProfessionalID: pro, Start: st})
			}
		}
	}
	sortSlots(out)
	return out, nil
}

// recordOf is the customer of the business linked to the account (uuid.Nil if none yet).
func (s *Service) recordOf(ctx context.Context, businessID, userID uuid.UUID) (uuid.UUID, error) {
	recs, err := s.customers.CustomersOfAccount(ctx, userID)
	if err != nil {
		return uuid.Nil, err
	}
	for _, r := range recs {
		if r.BusinessID == businessID {
			return r.CustomerID, nil
		}
	}
	return uuid.Nil, nil
}

// insert stores the entry after the limit (D2) and duplicate checks, under the business's lock.
func (s *Service) insert(ctx context.Context, entry domain.Entry, e *audit.Entry) error {
	return s.store.WithinTx(ctx, func(ctx context.Context, tx Tx) error {
		if err := tx.LockBusiness(ctx, entry.BusinessID); err != nil {
			return err
		}
		active, err := tx.ActiveOfCustomer(ctx, entry.BusinessID, entry.UserID, entry.CustomerID)
		if err != nil {
			return err
		}
		for _, a := range active {
			if a.ServiceID == entry.ServiceID && a.ProfessionalID == entry.ProfessionalID && a.Date.Equal(entry.Date) && a.Window == entry.Window {
				return ErrDuplicate
			}
		}
		if len(active) >= domain.MaxActivePerCustomer {
			return ErrLimit
		}
		if err := tx.InsertEntry(ctx, entry); err != nil {
			return err
		}
		if e != nil {
			return tx.AppendAudit(ctx, e)
		}
		return nil
	})
}

// MyEntries lists the active entries of the authenticated customer in every business.
func (s *Service) MyEntries(ctx context.Context, p identity.Principal) ([]View, error) {
	var entries []domain.Entry
	err := s.store.WithinTx(ctx, func(ctx context.Context, tx Tx) (err error) {
		entries, err = tx.EntriesOfUser(ctx, p.UserID, MaxMyEntries)
		return err
	})
	if err != nil {
		return nil, err
	}
	type known struct {
		b   Business
		off Offering
	}
	seen := map[uuid.UUID]known{}
	out := make([]View, 0, len(entries))
	for _, e := range entries {
		k, ok := seen[e.BusinessID]
		if !ok {
			b, err := s.avail.PublicBusiness(ctx, e.BusinessID)
			switch {
			case errors.Is(err, ErrNotFound): // no longer takes bookings: shown without names
			case err != nil:
				return nil, err
			default:
				if k.off, err = s.avail.Offering(ctx, b); err != nil {
					return nil, err
				}
				k.b = b
			}
			seen[e.BusinessID] = k
		}
		out = append(out, describe(e, k.b, k.off, "", ""))
	}
	return out, nil
}

// CancelMine takes an entry of the authenticated customer off the waitlist.
func (s *Service) CancelMine(ctx context.Context, p identity.Principal, id uuid.UUID) error {
	return s.store.WithinTx(ctx, func(ctx context.Context, tx Tx) error {
		e, ok, err := tx.EntryOfUser(ctx, p.UserID, id)
		if err != nil {
			return err
		}
		if !ok {
			return ErrNotFound
		}
		return s.cancel(ctx, tx, e)
	})
}

// StaffRemove takes an entry of the business off the waitlist (LE-4, any member of the staff).
func (s *Service) StaffRemove(ctx context.Context, p identity.Principal, businessID, id uuid.UUID) error {
	if _, err := s.identity.RequireBusinessRole(ctx, p, businessID, identity.RolesStaff...); err != nil {
		return err
	}
	return s.store.WithinTx(ctx, func(ctx context.Context, tx Tx) error {
		e, ok, err := tx.Entry(ctx, businessID, id)
		if err != nil {
			return err
		}
		if !ok {
			return ErrNotFound
		}
		if err := s.cancel(ctx, tx, e); err != nil {
			return err
		}
		return tx.AppendAudit(ctx, audit.New(ctx, s.clock.Now(), AuditEntryRemoved, audit.Success).Actor(p.UserID).
			Business(businessID).Resource("waitlist_entry", id.String()))
	})
}

func (s *Service) cancel(ctx context.Context, tx Tx, e domain.Entry) error {
	if err := e.Close(domain.StatusCancelled, uuid.Nil, s.clock.Now()); err != nil {
		return ErrNotActive
	}
	return tx.CloseEntry(ctx, e)
}

// DayList returns the entries of a local day of the business, in order of arrival, with the
// customers' names and phones (LE-4, any member of the staff).
func (s *Service) DayList(ctx context.Context, p identity.Principal, businessID uuid.UUID, date string) ([]View, error) {
	if _, err := s.identity.RequireBusinessRole(ctx, p, businessID, identity.RolesStaff...); err != nil {
		return nil, err
	}
	day, err := time.Parse(time.DateOnly, date)
	if err != nil {
		return nil, &ValidationError{Fields: []FieldError{{"date", CodeInvalid}}}
	}
	var entries []domain.Entry
	if err := s.store.WithinTx(ctx, func(ctx context.Context, tx Tx) (err error) {
		entries, err = tx.DayEntries(ctx, businessID, day)
		return err
	}); err != nil {
		return nil, err
	}
	var b Business
	var off Offering
	if len(entries) > 0 {
		b, err = s.avail.PublicBusiness(ctx, businessID)
		switch {
		case errors.Is(err, ErrNotFound): // not public any more: names left empty
		case err != nil:
			return nil, err
		default:
			if off, err = s.avail.Offering(ctx, b); err != nil {
				return nil, err
			}
		}
	}
	out := make([]View, 0, len(entries))
	for _, e := range entries {
		c, err := s.contactOf(ctx, e)
		if err != nil {
			return nil, err
		}
		out = append(out, describe(e, b, off, c.Name, c.Phone))
	}
	return out, nil
}

// contact is how to reach the customer of an entry.
type contact struct{ Name, Phone, Email string }

// contactOf is the name, phone and email of the customer of an entry: the business's record, else
// the account's profile.
func (s *Service) contactOf(ctx context.Context, e domain.Entry) (contact, error) {
	if e.CustomerID != uuid.Nil {
		c, err := s.customers.CustomerContact(ctx, e.BusinessID, e.CustomerID)
		if err == nil {
			return contact{Name: c.Name, Phone: c.Phone, Email: c.Email}, nil
		}
		if !errors.Is(err, scheduling.ErrCustomerNotFound) {
			return contact{}, err
		}
	}
	if e.UserID != uuid.Nil {
		c, err := s.identity.CustomerProfile(ctx, e.UserID)
		if err != nil && ctx.Err() != nil {
			return contact{}, ctx.Err()
		}
		// A disabled account or one without phone is shown without contact.
		return contact{Name: c.FullName, Phone: c.Phone, Email: c.Email}, nil
	}
	return contact{}, nil
}

func describe(e domain.Entry, b Business, off Offering, customerName, phone string) View {
	v := View{Entry: e, BusinessName: b.Name, BusinessSlug: b.Slug, CustomerName: customerName, CustomerPhone: phone}
	v.ServiceName = off.Services[e.ServiceID].Name
	if e.ProfessionalID != uuid.Nil {
		v.ProfessionalName = off.Professionals[e.ProfessionalID]
	}
	return v
}

// localDay is the local date of t in loc, as UTC midnight.
func localDay(t time.Time, loc *time.Location) time.Time {
	y, m, d := t.In(loc).Date()
	return time.Date(y, m, d, 0, 0, 0, 0, time.UTC)
}

func contains(ids []uuid.UUID, id uuid.UUID) bool {
	for _, x := range ids {
		if x == id {
			return true
		}
	}
	return false
}
