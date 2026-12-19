// Package loyaltytest provides in-memory test doubles for the loyalty use cases.
package loyaltytest

import (
	"context"
	"maps"
	"slices"
	"sync"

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
	Audit    []audit.Entry
	// Fail makes every transaction fail.
	Fail error
}

// NewStore returns an empty store.
func NewStore() *Store { return &Store{programs: map[uuid.UUID]domain.Program{}} }

// WithinTx implements application.Store.
func (s *Store) WithinTx(ctx context.Context, fn func(ctx context.Context, tx application.Tx) error) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.Fail != nil {
		return s.Fail
	}
	t := &tx{programs: maps.Clone(s.programs)}
	if err := fn(ctx, t); err != nil {
		return err
	}
	s.programs = t.programs
	s.Audit = append(s.Audit, t.audit...)
	return nil
}

type tx struct {
	programs map[uuid.UUID]domain.Program
	audit    []audit.Entry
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
