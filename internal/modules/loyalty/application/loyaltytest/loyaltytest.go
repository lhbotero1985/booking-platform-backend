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

	identity "github.com/lhbotero1985/booking-platform-backend/internal/modules/identity/contract"
	"github.com/lhbotero1985/booking-platform-backend/internal/modules/loyalty/application"
	"github.com/lhbotero1985/booking-platform-backend/internal/modules/loyalty/domain"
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
}

func newData() data {
	return data{cards: map[cardKey]domain.Card{}, stamped: map[uuid.UUID]bool{}}
}

func (d data) clone() data {
	return data{cards: maps.Clone(d.cards), stamped: maps.Clone(d.stamped), rewards: slices.Clone(d.rewards)}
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

func (t *tx) InsertAppointmentStamp(_ context.Context, _, _, appointmentID uuid.UUID, _ time.Time) (bool, error) {
	if t.data.stamped[appointmentID] {
		return false, nil
	}
	t.data.stamped[appointmentID] = true
	return true, nil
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
