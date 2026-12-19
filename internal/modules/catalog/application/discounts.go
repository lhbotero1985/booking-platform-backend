package application

// Discounts on services (ADR-0032): the OWNER sets a percentage off some services for the
// appointments whose local date falls in a period, optionally on some weekdays. At most one
// discount per service and date.

import (
	"context"
	"errors"
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"

	catalog "github.com/lhbotero1985/booking-platform-backend/internal/modules/catalog/contract"
	"github.com/lhbotero1985/booking-platform-backend/internal/modules/catalog/domain"
	identity "github.com/lhbotero1985/booking-platform-backend/internal/modules/identity/contract"
)

// Audited actions of the discounts.
const (
	AuditDiscountCreated = "catalog.discount_created"
	AuditDiscountUpdated = "catalog.discount_updated"
	AuditDiscountEnded   = "catalog.discount_ended"
)

// Discount errors.
var (
	// ErrDiscountOverlap: a service already has another discount on some of those dates.
	ErrDiscountOverlap = errors.New("catalog: overlapping discount")
	// ErrDiscountEnded: the discount was ended; it can no longer change.
	ErrDiscountEnded = domain.ErrDiscountEnded
)

// Field codes of the discounts.
const (
	CodeInvalidPercent  = "INVALID_PERCENT"
	CodeInvalidDate     = "INVALID_DATE"
	CodeInvalidPeriod   = "INVALID_PERIOD"
	CodeInvalidWeekdays = "INVALID_WEEKDAYS"
	CodeInvalidServices = "INVALID_SERVICES"
	CodeUnknownService  = "SERVICE_NOT_FOUND"
)

// DiscountsTx is the persistence of the discounts (always scoped by business).
type DiscountsTx interface {
	// InsertDiscount and UpdateDiscount store the discount with its services; ErrDiscountOverlap
	// when a service already has another discount on some of those dates.
	InsertDiscount(ctx context.Context, d domain.Discount) error
	UpdateDiscount(ctx context.Context, d domain.Discount) error
	// DiscountByID returns ErrNotFound when absent in that business.
	DiscountByID(ctx context.Context, businessID, id uuid.UUID) (domain.Discount, error)
	// ListDiscounts returns every discount of the business, the latest start first.
	ListDiscounts(ctx context.Context, businessID uuid.UUID) ([]domain.Discount, error)
	// DiscountsOn returns the discounts of the business that apply to appointments on that day.
	DiscountsOn(ctx context.Context, businessID uuid.UUID, day time.Time) ([]domain.Discount, error)
	// DiscountedAmong tells which businesses have an ACTIVE service with a discount on their day.
	DiscountedAmong(ctx context.Context, days map[uuid.UUID]time.Time) (map[uuid.UUID]bool, error)
}

// DiscountInput creates a discount (all fields) or changes one (nil = unchanged).
type DiscountInput struct {
	Name       *string
	Percent    *int
	StartsOn   *string // YYYY-MM-DD
	EndsOn     *string
	Weekdays   *[]string // MONDAY…SUNDAY; empty = every day
	ServiceIDs *[]uuid.UUID
}

// DiscountView is a discount with where it stands today in the business (SCHEDULED, ACTIVE,
// FINISHED or ENDED).
type DiscountView struct {
	domain.Discount
	State string
}

// weekdayNames are the API names of the days.
var weekdayNames = map[string]time.Weekday{
	"SUNDAY": time.Sunday, "MONDAY": time.Monday, "TUESDAY": time.Tuesday, "WEDNESDAY": time.Wednesday,
	"THURSDAY": time.Thursday, "FRIDAY": time.Friday, "SATURDAY": time.Saturday,
}

// ListDiscounts returns the business's discounts (OWNER).
func (s *Service) ListDiscounts(ctx context.Context, p identity.Principal, businessID uuid.UUID) ([]DiscountView, error) {
	if _, err := s.identity.RequireBusinessRole(ctx, p, businessID, identity.RolesOwner...); err != nil {
		return nil, err
	}
	today, err := s.today(ctx, businessID)
	if err != nil {
		return nil, err
	}
	var ds []domain.Discount
	err = s.store.WithinTx(ctx, func(ctx context.Context, tx Tx) (err error) {
		ds, err = tx.ListDiscounts(ctx, businessID)
		return err
	})
	if err != nil {
		return nil, err
	}
	out := make([]DiscountView, len(ds))
	for i, d := range ds {
		out[i] = DiscountView{Discount: d, State: d.State(today)}
	}
	return out, nil
}

// CreateDiscount creates a discount (OWNER); audited.
func (s *Service) CreateDiscount(ctx context.Context, p identity.Principal, businessID uuid.UUID, in DiscountInput) (DiscountView, error) {
	if _, err := s.identity.RequireBusinessRole(ctx, p, businessID, identity.RolesOwner...); err != nil {
		return DiscountView{}, err
	}
	var verr ValidationError
	for field, missing := range map[string]bool{
		"name": in.Name == nil, "percent": in.Percent == nil, "startsOn": in.StartsOn == nil,
		"endsOn": in.EndsOn == nil, "serviceIds": in.ServiceIDs == nil,
	} {
		if missing {
			verr.add(field, CodeRequired)
		}
	}
	if err := verr.orNil(); err != nil {
		return DiscountView{}, err
	}
	now := s.clock.Now()
	d := domain.Discount{ID: uuid.Must(uuid.NewV7()), BusinessID: businessID, Weekdays: domain.AllWeekdays, CreatedAt: now, UpdatedAt: now}
	if _, err := applyDiscountInput(&d, in); err != nil {
		return DiscountView{}, err
	}
	err := s.store.WithinTx(ctx, func(ctx context.Context, tx Tx) error {
		if err := checkServices(ctx, tx, businessID, d.ServiceIDs); err != nil {
			return err
		}
		if err := tx.InsertDiscount(ctx, d); err != nil {
			return err
		}
		return tx.AppendAudit(ctx, s.audit(ctx, p, AuditDiscountCreated, businessID, "discount", d.ID))
	})
	if err != nil {
		return DiscountView{}, err
	}
	return s.view(ctx, d)
}

// UpdateDiscount changes a discount that was not ended (OWNER); audited with the changed fields.
// Appointments already booked keep their price.
func (s *Service) UpdateDiscount(ctx context.Context, p identity.Principal, businessID, id uuid.UUID, in DiscountInput) (DiscountView, error) {
	if _, err := s.identity.RequireBusinessRole(ctx, p, businessID, identity.RolesOwner...); err != nil {
		return DiscountView{}, err
	}
	var d domain.Discount
	err := s.store.WithinTx(ctx, func(ctx context.Context, tx Tx) error {
		var err error
		if d, err = tx.DiscountByID(ctx, businessID, id); err != nil {
			return err
		}
		if d.EndedAt != nil {
			return ErrDiscountEnded
		}
		fields, err := applyDiscountInput(&d, in)
		if err != nil || len(fields) == 0 {
			return err
		}
		if in.ServiceIDs != nil {
			if err := checkServices(ctx, tx, businessID, d.ServiceIDs); err != nil {
				return err
			}
		}
		d.UpdatedAt = s.clock.Now()
		if err := tx.UpdateDiscount(ctx, d); err != nil {
			return err
		}
		return tx.AppendAudit(ctx, s.audit(ctx, p, AuditDiscountUpdated, businessID, "discount", d.ID).Meta("fields", strings.Join(fields, ",")))
	})
	if err != nil {
		return DiscountView{}, err
	}
	return s.view(ctx, d)
}

// EndDiscount stops a discount for new bookings (OWNER); appointments already booked keep their
// price. Audited.
func (s *Service) EndDiscount(ctx context.Context, p identity.Principal, businessID, id uuid.UUID) (DiscountView, error) {
	if _, err := s.identity.RequireBusinessRole(ctx, p, businessID, identity.RolesOwner...); err != nil {
		return DiscountView{}, err
	}
	var d domain.Discount
	err := s.store.WithinTx(ctx, func(ctx context.Context, tx Tx) error {
		var err error
		if d, err = tx.DiscountByID(ctx, businessID, id); err != nil {
			return err
		}
		if err := d.End(s.clock.Now()); err != nil {
			return err
		}
		if err := tx.UpdateDiscount(ctx, d); err != nil {
			return err
		}
		return tx.AppendAudit(ctx, s.audit(ctx, p, AuditDiscountEnded, businessID, "discount", d.ID))
	})
	if err != nil {
		return DiscountView{}, err
	}
	return s.view(ctx, d)
}

// applyDiscountInput sets the given fields on d and validates the result; it returns the names of
// the fields that changed.
func applyDiscountInput(d *domain.Discount, in DiscountInput) ([]string, error) {
	var verr ValidationError
	var fields []string
	changed := func(field string, differs bool) {
		if differs {
			fields = append(fields, field)
		}
	}
	if in.Name != nil {
		name, err := domain.ParseDiscountName(*in.Name)
		if err != nil {
			verr.add("name", required(*in.Name, CodeInvalidName))
		}
		changed("name", name != d.Name)
		d.Name = name
	}
	if in.Percent != nil {
		changed("percent", *in.Percent != d.Percent)
		d.Percent = *in.Percent
	}
	for _, f := range []struct {
		name string
		raw  *string
		dst  *time.Time
	}{{"startsOn", in.StartsOn, &d.StartsOn}, {"endsOn", in.EndsOn, &d.EndsOn}} {
		if f.raw == nil {
			continue
		}
		day, err := domain.ParseDate(*f.raw)
		if err != nil {
			verr.add(f.name, CodeInvalidDate)
			continue
		}
		changed(f.name, !day.Equal(*f.dst))
		*f.dst = day
	}
	if in.Weekdays != nil {
		days := make([]time.Weekday, 0, len(*in.Weekdays))
		ok := true
		for _, name := range *in.Weekdays {
			wd, known := weekdayNames[strings.ToUpper(strings.TrimSpace(name))]
			ok = ok && known
			days = append(days, wd)
		}
		w, err := domain.WeekdaysOf(days)
		if !ok || err != nil {
			verr.add("weekdays", CodeInvalidWeekdays)
		}
		changed("weekdays", w != d.Weekdays)
		d.Weekdays = w
	}
	if in.ServiceIDs != nil {
		ids := slices.Clone(*in.ServiceIDs)
		sorted := slices.Clone(ids)
		current := slices.Clone(d.ServiceIDs)
		slices.SortFunc(sorted, func(a, b uuid.UUID) int { return strings.Compare(a.String(), b.String()) })
		slices.SortFunc(current, func(a, b uuid.UUID) int { return strings.Compare(a.String(), b.String()) })
		changed("serviceIds", !slices.Equal(sorted, current))
		d.ServiceIDs = ids
	}
	// The domain rules run even after an input error, so the response lists every invalid field
	// (P-23); a field already reported is not reported twice, and the period is not judged when
	// one of its dates could not be read.
	reported := map[string]bool{}
	for _, f := range verr.Fields {
		reported[f.Field] = true
	}
	badDate := reported["startsOn"] || reported["endsOn"]
	d.Validate(func(field string, err error) {
		if reported[field] || (errors.Is(err, domain.ErrInvalidPeriod) && badDate) {
			return
		}
		code := map[error]string{
			domain.ErrInvalidDiscountName: CodeInvalidName, domain.ErrInvalidPercent: CodeInvalidPercent,
			domain.ErrInvalidPeriod: CodeInvalidPeriod, domain.ErrInvalidWeekdays: CodeInvalidWeekdays,
			domain.ErrInvalidServices: CodeInvalidServices,
		}[err]
		verr.add(field, code)
	})
	return fields, verr.orNil()
}

// checkServices verifies that every service belongs to the business.
func checkServices(ctx context.Context, tx Tx, businessID uuid.UUID, ids []uuid.UUID) error {
	exists, err := tx.ExistingServices(ctx, businessID, ids)
	if err != nil {
		return err
	}
	for _, id := range ids {
		if !exists[id] {
			return &ValidationError{Fields: []FieldError{{"serviceIds", CodeUnknownService}}}
		}
	}
	return nil
}

// view is the discount with its state today in its business.
func (s *Service) view(ctx context.Context, d domain.Discount) (DiscountView, error) {
	today, err := s.today(ctx, d.BusinessID)
	if err != nil {
		return DiscountView{}, err
	}
	return DiscountView{Discount: d, State: d.State(today)}, nil
}

// today is the business's local calendar day.
func (s *Service) today(ctx context.Context, businessID uuid.UUID) (time.Time, error) {
	if s.public.Zones == nil {
		return time.Time{}, errNotConfigured
	}
	pol, err := s.public.Zones.BookingPolicyOf(ctx, businessID)
	if err != nil {
		return time.Time{}, err
	}
	return localDay(s.clock.Now(), pol.TimeZone)
}

func localDay(now time.Time, timeZone string) (time.Time, error) {
	loc, err := time.LoadLocation(timeZone)
	if err != nil {
		return time.Time{}, err
	}
	return domain.CivilDate(now.In(loc)), nil
}

// priceOn is the price of a service for an appointment on that local day: its list price, the
// percentage of the discount that applies (0 without one) and the price to pay.
func priceOn(ctx context.Context, tx Tx, svc domain.Service, day time.Time) (catalog.Price, error) {
	day = domain.CivilDate(day)
	ds, err := tx.DiscountsOn(ctx, svc.BusinessID, day)
	if err != nil {
		return catalog.Price{}, err
	}
	return priceWith(svc, ds, day), nil
}

// priceWith is priceOn with the discounts of that day already read.
func priceWith(svc domain.Service, ds []domain.Discount, day time.Time) catalog.Price {
	price := catalog.Price{ListPriceMinor: svc.PriceMinor, PriceMinor: svc.PriceMinor}
	for _, d := range ds {
		if d.AppliesOn(svc.ID, day) {
			price.DiscountPercent = d.Percent
			price.PriceMinor = domain.DiscountedPrice(svc.PriceMinor, d.Percent)
			price.DiscountName = d.Name
			price.DiscountEndsOn = d.EndsOn
			break
		}
	}
	return price
}

// DiscountedAmong implements the catalog contract Discounts: the businesses with an ACTIVE service
// on discount today, each on its own local day.
func (s *Service) DiscountedAmong(ctx context.Context, today map[uuid.UUID]time.Time) (map[uuid.UUID]bool, error) {
	if len(today) == 0 {
		return map[uuid.UUID]bool{}, nil
	}
	var out map[uuid.UUID]bool
	err := s.store.WithinTx(ctx, func(ctx context.Context, tx Tx) (err error) {
		out, err = tx.DiscountedAmong(ctx, today)
		return err
	})
	return out, err
}

// ExistingServices implements catalog.Services: which of the ids are services of the business.
func (s *Service) ExistingServices(ctx context.Context, businessID uuid.UUID, ids []uuid.UUID) (map[uuid.UUID]bool, error) {
	var out map[uuid.UUID]bool
	err := s.store.WithinTx(ctx, func(ctx context.Context, tx Tx) (err error) {
		out, err = tx.ExistingServices(ctx, businessID, ids)
		return err
	})
	return out, err
}

// ActiveServiceNames implements catalog.Services. No authorization (the caller checks it).
func (s *Service) ActiveServiceNames(ctx context.Context, businessID uuid.UUID, ids []uuid.UUID) ([]catalog.ServiceName, error) {
	var list []domain.Service
	err := s.store.WithinTx(ctx, func(ctx context.Context, tx Tx) (err error) {
		list, err = tx.ListServices(ctx, businessID)
		return err
	})
	if err != nil {
		return nil, err
	}
	out := []catalog.ServiceName{}
	for _, svc := range list {
		if svc.Status == domain.StatusActive && (ids == nil || slices.Contains(ids, svc.ID)) {
			out = append(out, catalog.ServiceName{ID: svc.ID, Name: svc.Name})
		}
	}
	return out, nil
}

var _ catalog.Services = (*Service)(nil)
