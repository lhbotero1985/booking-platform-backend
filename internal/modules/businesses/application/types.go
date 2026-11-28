package application

// Business types (2026-11-28, decisions of the user; frontend gaps G-07 and G-08): a global list
// the platform administrator manages; each business has 1 to 3 of them (the main one first),
// required when it is created; the public search filters by type.

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/lhbotero1985/booking-platform-backend/internal/modules/businesses/domain"
	identity "github.com/lhbotero1985/booking-platform-backend/internal/modules/identity/contract"
	"github.com/lhbotero1985/booking-platform-backend/internal/platform/audit"
)

// Field error codes of types.
const (
	CodeTooManyTypes   = "TOO_MANY_TYPES"
	CodeDuplicateType  = "DUPLICATE_TYPE"
	CodeUnknownType    = "UNKNOWN_TYPE"
	CodeInvalidType    = "INVALID_TYPE"
	CodeInvalidTypeKey = "INVALID_KEY"
	CodeInvalidSort    = "INVALID_SORT_ORDER"
)

// Audited actions of the list of types.
const (
	AuditBusinessTypeCreated = "business_type.created"
	AuditBusinessTypeUpdated = "business_type.updated"
)

// ErrTypeExists means another type has that key or name.
var ErrTypeExists = errors.New("businesses: a type with that key or name exists")

// TypesTx is the persistence of the types inside a transaction.
type TypesTx interface {
	// SetTypes replaces the type keys of a business.
	SetTypes(ctx context.Context, id uuid.UUID, keys []string, now time.Time) error
	BusinessTypes(ctx context.Context, onlyActive bool) ([]domain.BusinessType, error)
	BusinessTypesByKeys(ctx context.Context, keys []string) ([]domain.BusinessType, error)
	// InsertBusinessType and UpdateBusinessType return ErrTypeExists for a taken key or name.
	InsertBusinessType(ctx context.Context, t domain.BusinessType) error
	// LockBusinessType returns ErrNotFound when absent.
	LockBusinessType(ctx context.Context, key string) (domain.BusinessType, error)
	UpdateBusinessType(ctx context.Context, t domain.BusinessType) error
}

// parseTypes checks the types chosen for a business: 1 to 3 keys of active types, no repeats.
// Field errors go to verr under "types".
func parseTypes(ctx context.Context, tx Tx, raw []string, verr *ValidationError) ([]domain.TypeRef, error) {
	switch {
	case len(raw) == 0:
		verr.add("types", CodeRequired)
		return nil, nil
	case len(raw) > domain.MaxBusinessTypes:
		verr.add("types", CodeTooManyTypes)
		return nil, nil
	}
	keys := make([]string, 0, len(raw))
	seen := map[string]bool{}
	for _, r := range raw {
		k := strings.TrimSpace(r)
		if !domain.IsTypeKey(k) {
			verr.add("types", CodeUnknownType)
			return nil, nil
		}
		if seen[k] {
			verr.add("types", CodeDuplicateType)
			return nil, nil
		}
		seen[k] = true
		keys = append(keys, k)
	}
	found, err := tx.BusinessTypesByKeys(ctx, keys)
	if err != nil {
		return nil, err
	}
	names := map[string]string{}
	for _, t := range found {
		if t.Active {
			names[t.Key] = t.Name
		}
	}
	out := make([]domain.TypeRef, 0, len(keys))
	for _, k := range keys {
		name, ok := names[k]
		if !ok {
			verr.add("types", CodeUnknownType)
			return nil, nil
		}
		out = append(out, domain.TypeRef{Key: k, Name: name})
	}
	return out, nil
}

// checkTypes runs parseTypes in its own transaction (creation validates before its own one).
func (s *Service) checkTypes(ctx context.Context, raw []string, verr *ValidationError) ([]domain.TypeRef, error) {
	var out []domain.TypeRef
	err := s.store.WithinTx(ctx, func(ctx context.Context, tx Tx) (err error) {
		out, err = parseTypes(ctx, tx, raw, verr)
		return err
	})
	return out, err
}

// ActiveBusinessTypes returns the types businesses can choose and customers can filter by, in
// order (public, no authentication).
func (s *Service) ActiveBusinessTypes(ctx context.Context) ([]domain.BusinessType, error) {
	var out []domain.BusinessType
	err := s.store.WithinTx(ctx, func(ctx context.Context, tx Tx) (err error) {
		out, err = tx.BusinessTypes(ctx, true)
		return err
	})
	return out, err
}

// AllBusinessTypes returns every type, the inactive ones too (PLATFORM_ADMIN).
func (s *Service) AllBusinessTypes(ctx context.Context, p identity.Principal) ([]domain.BusinessType, error) {
	if err := s.authz.RequirePlatformAdmin(ctx, p); err != nil {
		return nil, err
	}
	var out []domain.BusinessType
	err := s.store.WithinTx(ctx, func(ctx context.Context, tx Tx) (err error) {
		out, err = tx.BusinessTypes(ctx, false)
		return err
	})
	return out, err
}

// BusinessTypeInput is a new type.
type BusinessTypeInput struct {
	Key, Name string
	SortOrder int
}

// CreateBusinessType adds a type to the list (PLATFORM_ADMIN), active. ErrTypeExists.
func (s *Service) CreateBusinessType(ctx context.Context, p identity.Principal, in BusinessTypeInput) (domain.BusinessType, error) {
	if err := s.authz.RequirePlatformAdmin(ctx, p); err != nil {
		return domain.BusinessType{}, err
	}
	var verr ValidationError
	key, err := domain.ParseTypeKey(in.Key)
	if err != nil {
		verr.add("key", required(in.Key, CodeInvalidTypeKey))
	}
	name, err := domain.ParseTypeName(in.Name)
	if err != nil {
		verr.add("name", required(in.Name, CodeInvalidName))
	}
	if !domain.ValidSortOrder(in.SortOrder) {
		verr.add("sortOrder", CodeInvalidSort)
	}
	if err := verr.orNil(); err != nil {
		return domain.BusinessType{}, err
	}
	now := s.clock.Now()
	t := domain.BusinessType{Key: key, Name: name, SortOrder: in.SortOrder, Active: true, CreatedAt: now, UpdatedAt: now}
	err = s.store.WithinTx(ctx, func(ctx context.Context, tx Tx) error {
		if err := tx.InsertBusinessType(ctx, t); err != nil {
			return err
		}
		return tx.AppendAudit(ctx, s.typeAudit(ctx, p, AuditBusinessTypeCreated, key))
	})
	return t, err
}

// BusinessTypePatch changes a type; nil fields are kept. The key never changes.
type BusinessTypePatch struct {
	Name      *string
	SortOrder *int
	Active    *bool
}

// UpdateBusinessType renames, reorders, deactivates or reactivates a type (PLATFORM_ADMIN). A
// deactivated type cannot be chosen, leaves the businesses' views and the search filter; the
// businesses keep it and it comes back when it is reactivated. ErrNotFound, ErrTypeExists.
func (s *Service) UpdateBusinessType(ctx context.Context, p identity.Principal, key string, in BusinessTypePatch) (domain.BusinessType, error) {
	if err := s.authz.RequirePlatformAdmin(ctx, p); err != nil {
		return domain.BusinessType{}, err
	}
	var verr ValidationError
	var name string
	if in.Name != nil {
		n, err := domain.ParseTypeName(*in.Name)
		if err != nil {
			verr.add("name", required(*in.Name, CodeInvalidName))
		}
		name = n
	}
	if in.SortOrder != nil && !domain.ValidSortOrder(*in.SortOrder) {
		verr.add("sortOrder", CodeInvalidSort)
	}
	if err := verr.orNil(); err != nil {
		return domain.BusinessType{}, err
	}
	var out domain.BusinessType
	err := s.store.WithinTx(ctx, func(ctx context.Context, tx Tx) error {
		t, err := tx.LockBusinessType(ctx, key)
		if err != nil {
			return err
		}
		before := t
		if in.Name != nil {
			t.Name = name
		}
		if in.SortOrder != nil {
			t.SortOrder = *in.SortOrder
		}
		if in.Active != nil {
			t.Active = *in.Active
		}
		out = t
		if t == before {
			return nil
		}
		t.UpdatedAt = s.clock.Now()
		out = t
		if err := tx.UpdateBusinessType(ctx, t); err != nil {
			return err
		}
		return tx.AppendAudit(ctx, s.typeAudit(ctx, p, AuditBusinessTypeUpdated, key))
	})
	return out, err
}

func (s *Service) typeAudit(ctx context.Context, p identity.Principal, action, key string) *audit.Entry {
	return audit.New(ctx, s.clock.Now(), action, audit.Success).Actor(p.UserID).Resource("business_type", key)
}
