// Package catalogtest provides in-memory doubles for the catalog use cases.
package catalogtest

import (
	"context"
	"maps"
	"slices"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"

	businesses "github.com/lhbotero1985/booking-platform-backend/internal/modules/businesses/contract"
	"github.com/lhbotero1985/booking-platform-backend/internal/modules/catalog/application"
	"github.com/lhbotero1985/booking-platform-backend/internal/modules/catalog/domain"
	identity "github.com/lhbotero1985/booking-platform-backend/internal/modules/identity/contract"
	professionals "github.com/lhbotero1985/booking-platform-backend/internal/modules/professionals/contract"
	"github.com/lhbotero1985/booking-platform-backend/internal/platform/audit"
)

// Store is an in-memory application.Store: changes commit only when fn succeeds.
type Store struct {
	mu         sync.Mutex
	categories map[uuid.UUID]domain.Category
	services   map[uuid.UUID]domain.Service
	assigned   map[uuid.UUID][]uuid.UUID // professional → services
	discounts  map[uuid.UUID]domain.Discount
	Audit      []audit.Entry
}

// NewStore returns an empty store.
func NewStore() *Store {
	return &Store{categories: map[uuid.UUID]domain.Category{}, services: map[uuid.UUID]domain.Service{}, assigned: map[uuid.UUID][]uuid.UUID{},
		discounts: map[uuid.UUID]domain.Discount{}}
}

// AuditActions lists the audited actions in order.
func (s *Store) AuditActions() []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make([]string, len(s.Audit))
	for i, e := range s.Audit {
		out[i] = e.Action
	}
	return out
}

// WithinTx implements application.Store.
func (s *Store) WithinTx(ctx context.Context, fn func(context.Context, application.Tx) error) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	t := &tx{categories: maps.Clone(s.categories), services: maps.Clone(s.services), assigned: maps.Clone(s.assigned),
		discounts: maps.Clone(s.discounts)}
	if err := fn(ctx, t); err != nil {
		return err
	}
	s.categories, s.services, s.assigned, s.discounts = t.categories, t.services, t.assigned, t.discounts
	s.Audit = append(s.Audit, t.audit...)
	return nil
}

type tx struct {
	categories map[uuid.UUID]domain.Category
	services   map[uuid.UUID]domain.Service
	assigned   map[uuid.UUID][]uuid.UUID
	discounts  map[uuid.UUID]domain.Discount
	audit      []audit.Entry
}

// InsertDiscount implements application.Tx: no two discounts not ended share a service and a day
// (the exclusion constraint).
func (t *tx) InsertDiscount(_ context.Context, d domain.Discount) error {
	if t.overlaps(d) {
		return application.ErrDiscountOverlap
	}
	d.ServiceIDs = slices.Clone(d.ServiceIDs)
	t.discounts[d.ID] = d
	return nil
}

// UpdateDiscount implements application.Tx.
func (t *tx) UpdateDiscount(ctx context.Context, d domain.Discount) error {
	if old, ok := t.discounts[d.ID]; !ok || old.BusinessID != d.BusinessID {
		return application.ErrNotFound
	}
	return t.InsertDiscount(ctx, d)
}

func (t *tx) overlaps(d domain.Discount) bool {
	if d.EndedAt != nil {
		return false
	}
	for _, o := range t.discounts {
		if o.ID == d.ID || o.EndedAt != nil || o.EndsOn.Before(d.StartsOn) || d.EndsOn.Before(o.StartsOn) {
			continue
		}
		for _, id := range d.ServiceIDs {
			if slices.Contains(o.ServiceIDs, id) {
				return true
			}
		}
	}
	return false
}

// DiscountByID implements application.Tx.
func (t *tx) DiscountByID(_ context.Context, businessID, id uuid.UUID) (domain.Discount, error) {
	d, ok := t.discounts[id]
	if !ok || d.BusinessID != businessID {
		return domain.Discount{}, application.ErrNotFound
	}
	d.ServiceIDs = slices.Clone(d.ServiceIDs)
	return d, nil
}

// ListDiscounts implements application.Tx: the latest start first.
func (t *tx) ListDiscounts(_ context.Context, businessID uuid.UUID) ([]domain.Discount, error) {
	out := []domain.Discount{}
	for _, d := range t.discounts {
		if d.BusinessID == businessID {
			out = append(out, d)
		}
	}
	sort.Slice(out, func(i, j int) bool {
		if !out[i].StartsOn.Equal(out[j].StartsOn) {
			return out[i].StartsOn.After(out[j].StartsOn)
		}
		return out[i].CreatedAt.After(out[j].CreatedAt)
	})
	return out, nil
}

// DiscountsOn implements application.Tx.
func (t *tx) DiscountsOn(_ context.Context, businessID uuid.UUID, day time.Time) ([]domain.Discount, error) {
	var out []domain.Discount
	for _, d := range t.discounts {
		if d.BusinessID == businessID && d.EndedAt == nil && !day.Before(d.StartsOn) && !day.After(d.EndsOn) && d.Weekdays.Has(day.Weekday()) {
			out = append(out, d)
		}
	}
	return out, nil
}

// DiscountedAmong implements application.Tx.
func (t *tx) DiscountedAmong(ctx context.Context, days map[uuid.UUID]time.Time) (map[uuid.UUID]bool, error) {
	out := map[uuid.UUID]bool{}
	for businessID, day := range days {
		ds, _ := t.DiscountsOn(ctx, businessID, day)
		for _, d := range ds {
			for _, id := range d.ServiceIDs {
				if s, ok := t.services[id]; ok && s.Status == domain.StatusActive {
					out[businessID] = true
				}
			}
		}
	}
	return out, nil
}

func (t *tx) ServicesOfProfessional(_ context.Context, businessID, professionalID uuid.UUID) ([]domain.Service, error) {
	out := []domain.Service{}
	for _, id := range t.assigned[professionalID] {
		if s, ok := t.services[id]; ok && s.BusinessID == businessID {
			out = append(out, s)
		}
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].SortOrder != out[j].SortOrder {
			return out[i].SortOrder < out[j].SortOrder
		}
		return out[i].Name < out[j].Name
	})
	return out, nil
}

func (t *tx) ExistingServices(_ context.Context, businessID uuid.UUID, ids []uuid.UUID) (map[uuid.UUID]bool, error) {
	out := map[uuid.UUID]bool{}
	for _, id := range ids {
		if s, ok := t.services[id]; ok && s.BusinessID == businessID {
			out[id] = true
		}
	}
	return out, nil
}

func (t *tx) ActiveAssignmentsIn(_ context.Context, businessIDs []uuid.UUID) ([]application.Assignment, error) {
	want := map[uuid.UUID]bool{}
	for _, id := range businessIDs {
		want[id] = true
	}
	var out []application.Assignment
	for pro, ids := range t.assigned {
		for _, id := range ids {
			if s, ok := t.services[id]; ok && want[s.BusinessID] && s.Status == domain.StatusActive {
				out = append(out, application.Assignment{BusinessID: s.BusinessID, ServiceID: id, ProfessionalID: pro})
			}
		}
	}
	return out, nil
}

func (t *tx) ReplaceProfessionalServices(_ context.Context, _, professionalID uuid.UUID, serviceIDs []uuid.UUID) error {
	t.assigned[professionalID] = append([]uuid.UUID(nil), serviceIDs...)
	return nil
}

func (t *tx) InsertCategory(_ context.Context, c domain.Category) error {
	for _, o := range t.categories {
		if o.ID != c.ID && o.BusinessID == c.BusinessID && strings.EqualFold(o.Name, c.Name) {
			return application.ErrNameTaken
		}
	}
	t.categories[c.ID] = c
	return nil
}

func (t *tx) UpdateCategory(ctx context.Context, c domain.Category) error {
	return t.InsertCategory(ctx, c)
}

func (t *tx) DeleteCategory(_ context.Context, businessID, id uuid.UUID) error {
	delete(t.categories, id)
	for k, s := range t.services { // ON DELETE SET NULL (category_id)
		if s.BusinessID == businessID && s.CategoryID == id {
			s.CategoryID = uuid.Nil
			t.services[k] = s
		}
	}
	return nil
}

func (t *tx) CategoryByID(_ context.Context, businessID, id uuid.UUID) (domain.Category, error) {
	c, ok := t.categories[id]
	if !ok || c.BusinessID != businessID {
		return domain.Category{}, application.ErrNotFound
	}
	return c, nil
}

func (t *tx) ListCategories(_ context.Context, businessID uuid.UUID) ([]domain.Category, error) {
	var out []domain.Category
	for _, c := range t.categories {
		if c.BusinessID == businessID {
			out = append(out, c)
		}
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].SortOrder != out[j].SortOrder {
			return out[i].SortOrder < out[j].SortOrder
		}
		return out[i].Name < out[j].Name
	})
	return out, nil
}

func (t *tx) InsertService(_ context.Context, s domain.Service) error {
	for _, o := range t.services {
		if o.ID != s.ID && o.BusinessID == s.BusinessID && strings.EqualFold(o.Name, s.Name) {
			return application.ErrNameTaken
		}
	}
	t.services[s.ID] = s
	return nil
}

func (t *tx) UpdateService(ctx context.Context, s domain.Service) error {
	return t.InsertService(ctx, s)
}

func (t *tx) ServiceByID(_ context.Context, businessID, id uuid.UUID) (domain.Service, error) {
	s, ok := t.services[id]
	if !ok || s.BusinessID != businessID {
		return domain.Service{}, application.ErrNotFound
	}
	return s, nil
}

func (t *tx) ListServices(_ context.Context, businessID uuid.UUID) ([]domain.Service, error) {
	var out []domain.Service
	for _, s := range t.services {
		if s.BusinessID == businessID {
			out = append(out, s)
		}
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].SortOrder != out[j].SortOrder {
			return out[i].SortOrder < out[j].SortOrder
		}
		return out[i].Name < out[j].Name
	})
	return out, nil
}

func (t *tx) AppendAudit(_ context.Context, e *audit.Entry) error {
	t.audit = append(t.audit, *e)
	return nil
}

// Identity is an in-memory authorizer with the identity contract's rules (PLATFORM_ADMIN
// passes as OWNER; no membership → not found).
type Identity struct {
	mu      sync.Mutex
	members map[uuid.UUID]map[uuid.UUID]identity.Role
}

// NewIdentity returns an authorizer without memberships.
func NewIdentity() *Identity { return &Identity{members: map[uuid.UUID]map[uuid.UUID]identity.Role{}} }

// Grant gives userID a role in businessID.
func (i *Identity) Grant(businessID, userID uuid.UUID, role identity.Role) {
	i.mu.Lock()
	defer i.mu.Unlock()
	if i.members[businessID] == nil {
		i.members[businessID] = map[uuid.UUID]identity.Role{}
	}
	i.members[businessID][userID] = role
}

// RequireBusinessRole implements application.Identity.
func (i *Identity) RequireBusinessRole(_ context.Context, p identity.Principal, businessID uuid.UUID, allowed ...identity.Role) (identity.Role, error) {
	if identity.CheckPlatformAdmin(p) == nil && businessID != uuid.Nil {
		return identity.RoleOwner, nil
	}
	i.mu.Lock()
	defer i.mu.Unlock()
	var ms []identity.Membership
	if r, ok := i.members[businessID][p.UserID]; ok {
		ms = append(ms, identity.Membership{BusinessID: businessID, Role: r})
	}
	return identity.CheckBusinessRole(ms, businessID, allowed...)
}

// Currencies maps businesses to currencies; unknown businesses default to COP.
type Currencies map[uuid.UUID]string

// CurrencyOf implements businesses.Currencies.
func (c Currencies) CurrencyOf(_ context.Context, businessID uuid.UUID) (string, error) {
	if v, ok := c[businessID]; ok {
		if v == "" {
			return "", businesses.ErrBusinessNotFound
		}
		return v, nil
	}
	return "COP", nil
}

// Professionals is an in-memory professionals.Directory: business → professional ids.
type Professionals map[uuid.UUID]map[uuid.UUID]bool

// Add registers a professional in a business.
func (d Professionals) Add(businessID, professionalID uuid.UUID) {
	if d[businessID] == nil {
		d[businessID] = map[uuid.UUID]bool{}
	}
	d[businessID][professionalID] = true
}

// IsProfessionalOf implements professionals.Directory.
func (d Professionals) IsProfessionalOf(_ context.Context, businessID, professionalID uuid.UUID) (bool, error) {
	return d[businessID][professionalID], nil
}

// Public is an in-memory businesses.PublicDirectory and professionals.Bookable: public slugs
// and bookable professionals per business.
type Public struct {
	Slugs    map[string]uuid.UUID
	Bookable map[uuid.UUID][]professionals.PublicProfessional
}

// BookingPolicyOf implements application.TimeZones: every business is in Bogotá.
func (p *Public) BookingPolicyOf(_ context.Context, businessID uuid.UUID) (businesses.BookingPolicy, error) {
	return businesses.BookingPolicy{BusinessID: businessID, TimeZone: "America/Bogota"}, nil
}

// PublicBusinessID implements businesses.PublicDirectory.
func (p *Public) PublicBusinessID(_ context.Context, slug string) (uuid.UUID, error) {
	if id, ok := p.Slugs[slug]; ok {
		return id, nil
	}
	return uuid.Nil, businesses.ErrBusinessNotFound
}

// BookableProfessionals implements professionals.Bookable.
func (p *Public) BookableProfessionals(_ context.Context, businessIDs []uuid.UUID) (map[uuid.UUID][]professionals.PublicProfessional, error) {
	out := map[uuid.UUID][]professionals.PublicProfessional{}
	for _, id := range businessIDs {
		if list := p.Bookable[id]; len(list) > 0 {
			out[id] = list
		}
	}
	return out, nil
}
