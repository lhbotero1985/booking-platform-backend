package application

// The businesses of the caller's memberships (frontend proposal P-1, 2026-11-30): the business
// selector of the portal and of Booka Profesionales shows them without one request per business.

import (
	"context"
	"errors"

	"github.com/google/uuid"

	"github.com/lhbotero1985/booking-platform-backend/internal/modules/identity/contract"
)

// MembershipBusiness is what the member sees of its business in the selector.
type MembershipBusiness struct {
	Name, Slug, TimeZone string
	Status               string // the business's status (ACTIVE, SUSPENDED…)
	// Entitled: its subscription lets it operate now (demo running or paid).
	Entitled bool
	// Clinical is the status of Booka Clinical (ACTIVE or READ_ONLY; "" none, PC-C3).
	Clinical string
}

// MembershipBusinesses describes businesses; unknown ids are left out. The composition root
// implements it with the businesses and subscriptions modules (identity does not import them).
type MembershipBusinesses func(ctx context.Context, ids []uuid.UUID) (map[uuid.UUID]MembershipBusiness, error)

// SetMembershipBusinesses plugs the description of the businesses (composition root only,
// before serving).
func (s *Service) SetMembershipBusinesses(f MembershipBusinesses) { s.businesses = f }

// errBusinessesNotLinked means the composition root did not call SetMembershipBusinesses.
var errBusinessesNotLinked = errors.New("identity: membership businesses not linked")

// MembershipDetail is an active membership with its business.
type MembershipDetail struct {
	contract.Membership
	Business MembershipBusiness
}

// MyMembershipDetails lists the caller's active memberships with their businesses, sorted by
// business ID. A business that no longer exists is left out.
func (s *Service) MyMembershipDetails(ctx context.Context, p contract.Principal) ([]MembershipDetail, error) {
	ms, err := s.MyMemberships(ctx, p)
	if err != nil || len(ms) == 0 {
		return []MembershipDetail{}, err
	}
	if s.businesses == nil {
		return nil, errBusinessesNotLinked
	}
	ids := make([]uuid.UUID, 0, len(ms))
	for _, m := range ms {
		ids = append(ids, m.BusinessID)
	}
	bs, err := s.businesses(ctx, ids)
	if err != nil {
		return nil, err
	}
	out := make([]MembershipDetail, 0, len(ms))
	for _, m := range ms {
		if b, ok := bs[m.BusinessID]; ok {
			out = append(out, MembershipDetail{Membership: m, Business: b})
		}
	}
	return out, nil
}
