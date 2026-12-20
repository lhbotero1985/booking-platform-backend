// Package loyaltytest provides in-memory test doubles for the loyalty use cases.
package loyaltytest

import (
	"context"
	"maps"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"

	businesses "github.com/lhbotero1985/booking-platform-backend/internal/modules/businesses/contract"
	catalog "github.com/lhbotero1985/booking-platform-backend/internal/modules/catalog/contract"
	identity "github.com/lhbotero1985/booking-platform-backend/internal/modules/identity/contract"
	"github.com/lhbotero1985/booking-platform-backend/internal/modules/loyalty/application"
	"github.com/lhbotero1985/booking-platform-backend/internal/modules/loyalty/domain"
	scheduling "github.com/lhbotero1985/booking-platform-backend/internal/modules/scheduling/contract"
	"github.com/lhbotero1985/booking-platform-backend/internal/platform/audit"
)

// Store is an in-memory application.Store. A transaction works on a copy that is committed only
// when fn succeeds, like the real store.
type Store struct {
	mu       sync.Mutex
	programs map[uuid.UUID]domain.Program
	data     data
	Audit    []audit.Entry
	// Fail makes every transaction fail.
	Fail error
}

// NewStore returns an empty store.
func NewStore() *Store { return &Store{programs: map[uuid.UUID]domain.Program{}, data: newData()} }

// cardKey is a customer of a business.
type cardKey struct{ business, customer uuid.UUID }

// Reward is a stored reward (status AVAILABLE, RESERVED or REDEEMED).
type Reward struct {
	ID, BusinessID, CustomerID, AppointmentID uuid.UUID
	Status                                    string
	EarnedAt                                  time.Time
	RedeemedAt                                *time.Time
}

// data is the state of the cards, stamps and rewards.
type data struct {
	cards   map[cardKey]domain.Card
	stamped map[uuid.UUID]bool // appointments that added a stamp
	rewards []Reward
	moves   []move // stamps added or removed, oldest first
}

type move struct {
	business, customer uuid.UUID
	m                  application.Movement
}

func newData() data {
	return data{cards: map[cardKey]domain.Card{}, stamped: map[uuid.UUID]bool{}}
}

func (d data) clone() data {
	return data{cards: maps.Clone(d.cards), stamped: maps.Clone(d.stamped), rewards: slices.Clone(d.rewards), moves: slices.Clone(d.moves)}
}

// Card returns the card of a customer (zero when missing).
func (s *Store) Card(businessID, customerID uuid.UUID) domain.Card {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.data.cards[cardKey{businessID, customerID}]
}

// Rewards returns the rewards of a customer, oldest first.
func (s *Store) Rewards(businessID, customerID uuid.UUID) []Reward {
	s.mu.Lock()
	defer s.mu.Unlock()
	var out []Reward
	for _, r := range s.data.rewards {
		if r.BusinessID == businessID && r.CustomerID == customerID {
			out = append(out, r)
		}
	}
	return out
}

// WithinTx implements application.Store.
func (s *Store) WithinTx(ctx context.Context, fn func(ctx context.Context, tx application.Tx) error) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.Fail != nil {
		return s.Fail
	}
	t := &tx{programs: maps.Clone(s.programs), data: s.data.clone()}
	if err := fn(ctx, t); err != nil {
		return err
	}
	s.programs, s.data = t.programs, t.data
	s.Audit = append(s.Audit, t.audit...)
	return nil
}

type tx struct {
	programs map[uuid.UUID]domain.Program
	data     data
	audit    []audit.Entry
}

func (t *tx) LockCard(_ context.Context, businessID, customerID uuid.UUID, now time.Time) (domain.Card, error) {
	k := cardKey{businessID, customerID}
	c, ok := t.data.cards[k]
	if !ok {
		c = domain.Card{BusinessID: businessID, CustomerID: customerID, CreatedAt: now, UpdatedAt: now}
		t.data.cards[k] = c
	}
	return c, nil
}

func (t *tx) SaveCard(_ context.Context, c domain.Card) error {
	t.data.cards[cardKey{c.BusinessID, c.CustomerID}] = c
	return nil
}

func (t *tx) InsertAppointmentStamp(_ context.Context, businessID, customerID, appointmentID uuid.UUID, now time.Time) (bool, error) {
	if t.data.stamped[appointmentID] {
		return false, nil
	}
	t.data.stamped[appointmentID] = true
	t.data.moves = append(t.data.moves, move{businessID, customerID, application.Movement{ID: uuid.Must(uuid.NewV7()), Delta: 1, AppointmentID: appointmentID, At: now}})
	return true, nil
}

func (t *tx) InsertManualStamp(_ context.Context, businessID, customerID uuid.UUID, delta int, reason string, by uuid.UUID, now time.Time) error {
	t.data.moves = append(t.data.moves, move{businessID, customerID, application.Movement{ID: uuid.Must(uuid.NewV7()), Delta: delta, Reason: reason, By: by, At: now}})
	return nil
}

func (t *tx) StampHistory(_ context.Context, businessID, customerID uuid.UUID, limit int) ([]application.Movement, error) {
	var out []application.Movement
	for i := len(t.data.moves) - 1; i >= 0 && len(out) < limit; i-- {
		if mv := t.data.moves[i]; mv.business == businessID && mv.customer == customerID {
			out = append(out, mv.m)
		}
	}
	return out, nil
}

func (t *tx) CardSummaries(_ context.Context, customerIDs []uuid.UUID) ([]application.CardSummary, error) {
	var out []application.CardSummary
	for k, c := range t.data.cards {
		if !slices.Contains(customerIDs, k.customer) {
			continue
		}
		sum := application.CardSummary{BusinessID: k.business, CustomerID: k.customer, Stamps: c.Stamps, TotalStamps: c.TotalStamps}
		for _, r := range t.data.rewards {
			if r.BusinessID == k.business && r.CustomerID == k.customer {
				switch r.Status {
				case "AVAILABLE":
					sum.Available++
				case "RESERVED":
					sum.Reserved++
				case "REDEEMED":
					sum.Redeemed++
				}
			}
		}
		out = append(out, sum)
	}
	slices.SortFunc(out, func(a, b application.CardSummary) int {
		return strings.Compare(a.BusinessID.String(), b.BusinessID.String())
	})
	return out, nil
}

func (t *tx) InsertRewards(_ context.Context, businessID, customerID uuid.UUID, n int, now time.Time) error {
	for range n {
		t.data.rewards = append(t.data.rewards, Reward{ID: uuid.Must(uuid.NewV7()), BusinessID: businessID, CustomerID: customerID, Status: "AVAILABLE", EarnedAt: now})
	}
	return nil
}

func (t *tx) CardsReaching(_ context.Context, businessID uuid.UUID, required int) ([]uuid.UUID, error) {
	var out []uuid.UUID
	for k, c := range t.data.cards {
		if k.business == businessID && c.Stamps >= required {
			out = append(out, k.customer)
		}
	}
	slices.SortFunc(out, func(a, b uuid.UUID) int { return strings.Compare(a.String(), b.String()) })
	return out, nil
}

func (t *tx) ProgramByBusiness(_ context.Context, businessID uuid.UUID) (domain.Program, bool, error) {
	p, ok := t.programs[businessID]
	return clone(p), ok, nil
}

func (t *tx) SaveProgram(_ context.Context, p domain.Program) error {
	t.programs[p.BusinessID] = clone(p)
	return nil
}

func (t *tx) AppendAudit(_ context.Context, e *audit.Entry) error {
	t.audit = append(t.audit, *e)
	return nil
}

func clone(p domain.Program) domain.Program {
	p.EarnServiceIDs, p.RewardServiceIDs = slices.Clone(p.EarnServiceIDs), slices.Clone(p.RewardServiceIDs)
	if p.ActivatedAt != nil {
		t := *p.ActivatedAt
		p.ActivatedAt = &t
	}
	return p
}

// Services is an in-memory catalog.Services: the services of each business.
type Services map[uuid.UUID][]uuid.UUID

// ExistingServices implements catalog.Services.
func (s Services) ExistingServices(_ context.Context, businessID uuid.UUID, ids []uuid.UUID) (map[uuid.UUID]bool, error) {
	out := map[uuid.UUID]bool{}
	for _, id := range ids {
		if slices.Contains(s[businessID], id) {
			out[id] = true
		}
	}
	return out, nil
}

// ActiveServiceNames implements catalog.Services: every service of the fake is active and is
// named "Servicio " and the first 8 characters of its id.
func (s Services) ActiveServiceNames(_ context.Context, businessID uuid.UUID, ids []uuid.UUID) ([]catalog.ServiceName, error) {
	out := []catalog.ServiceName{}
	for _, id := range s[businessID] {
		if ids == nil || slices.Contains(ids, id) {
			out = append(out, catalog.ServiceName{ID: id, Name: "Servicio " + id.String()[:8]})
		}
	}
	return out, nil
}

// Customers is an in-memory scheduling.CustomerDirectory: the customer records and their
// accounts (uuid.Nil without one).
type Customers struct {
	mu      sync.Mutex
	records map[scheduling.CustomerRecord]uuid.UUID
}

// Add registers a customer of the business, linked to account (uuid.Nil: none).
func (c *Customers) Add(businessID, customerID, account uuid.UUID) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.records == nil {
		c.records = map[scheduling.CustomerRecord]uuid.UUID{}
	}
	c.records[scheduling.CustomerRecord{BusinessID: businessID, CustomerID: customerID}] = account
}

// CustomersOfAccount implements scheduling.CustomerDirectory.
func (c *Customers) CustomersOfAccount(_ context.Context, userID uuid.UUID) ([]scheduling.CustomerRecord, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	var out []scheduling.CustomerRecord
	for r, account := range c.records {
		if account != uuid.Nil && account == userID {
			out = append(out, r)
		}
	}
	slices.SortFunc(out, func(a, b scheduling.CustomerRecord) int {
		return strings.Compare(a.BusinessID.String(), b.BusinessID.String())
	})
	return out, nil
}

// CustomerExists implements scheduling.CustomerDirectory.
func (c *Customers) CustomerExists(_ context.Context, businessID, customerID uuid.UUID) (bool, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	_, ok := c.records[scheduling.CustomerRecord{BusinessID: businessID, CustomerID: customerID}]
	return ok, nil
}

// CustomerContact implements scheduling.CustomerDirectory (not used by loyalty).
func (c *Customers) CustomerContact(context.Context, uuid.UUID, uuid.UUID) (scheduling.CustomerContact, error) {
	return scheduling.CustomerContact{}, scheduling.ErrCustomerNotFound
}

// Businesses is an in-memory directory of businesses by id (the ACTIVE ones are public).
type Businesses map[uuid.UUID]businesses.BusinessSummary

// BusinessSummaries implements application.Businesses.
func (b Businesses) BusinessSummaries(_ context.Context, ids []uuid.UUID) (map[uuid.UUID]businesses.BusinessSummary, error) {
	out := map[uuid.UUID]businesses.BusinessSummary{}
	for _, id := range ids {
		if s, ok := b[id]; ok {
			out[id] = s
		}
	}
	return out, nil
}

// PublicBusinessID implements application.Businesses: the ACTIVE businesses by slug.
func (b Businesses) PublicBusinessID(_ context.Context, slug string) (uuid.UUID, error) {
	for id, s := range b {
		if s.Slug == slug && s.Status == "ACTIVE" {
			return id, nil
		}
	}
	return uuid.Nil, businesses.ErrBusinessNotFound
}

// Identity is an in-memory authorizer with one role per member and business.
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

func (t *tx) ReserveReward(_ context.Context, businessID, customerID, appointmentID uuid.UUID, _ time.Time) (bool, error) {
	for i, r := range t.data.rewards {
		if r.BusinessID == businessID && r.CustomerID == customerID && r.Status == "AVAILABLE" {
			t.data.rewards[i].Status, t.data.rewards[i].AppointmentID = "RESERVED", appointmentID
			return true, nil
		}
	}
	return false, nil
}

func (t *tx) RedeemReward(_ context.Context, businessID, appointmentID uuid.UUID, now time.Time) (bool, error) {
	for i, r := range t.data.rewards {
		if r.BusinessID == businessID && r.AppointmentID == appointmentID && r.Status == "RESERVED" {
			t.data.rewards[i].Status, t.data.rewards[i].RedeemedAt = "REDEEMED", &now
			return true, nil
		}
	}
	return false, nil
}

func (t *tx) ReleaseReward(_ context.Context, businessID, appointmentID uuid.UUID, _ time.Time) error {
	for i, r := range t.data.rewards {
		if r.BusinessID == businessID && r.AppointmentID == appointmentID && r.Status == "RESERVED" {
			t.data.rewards[i].Status, t.data.rewards[i].AppointmentID = "AVAILABLE", uuid.Nil
		}
	}
	return nil
}

func (t *tx) LoyaltyMetrics(_ context.Context, businessID uuid.UUID) (application.Metrics, error) {
	var out application.Metrics
	back := map[uuid.UUID]bool{}
	for _, r := range t.data.rewards {
		if r.BusinessID != businessID {
			continue
		}
		out.RewardsEarned++
		switch r.Status {
		case "AVAILABLE":
			out.RewardsAvailable++
		case "RESERVED":
			out.RewardsReserved++
		case "REDEEMED":
			out.RewardsRedeemed++
			back[r.CustomerID] = true
		}
	}
	visits := map[uuid.UUID]int{}
	for _, m := range t.data.moves {
		if m.business == businessID && m.m.AppointmentID != uuid.Nil {
			out.AppointmentStamps++
			if visits[m.customer]++; visits[m.customer] >= 2 {
				back[m.customer] = true
			}
		}
	}
	for k, c := range t.data.cards {
		if k.business == businessID && c.TotalStamps > 0 {
			out.CustomersWithStamps++
		}
	}
	out.ReturningCustomers = len(back)
	return out, nil
}
