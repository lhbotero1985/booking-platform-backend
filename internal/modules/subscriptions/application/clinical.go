package application

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"

	"github.com/lhbotero1985/booking-platform-backend/internal/modules/identity/contract"
	subscriptions "github.com/lhbotero1985/booking-platform-backend/internal/modules/subscriptions/contract"
	"github.com/lhbotero1985/booking-platform-backend/internal/modules/subscriptions/domain"
	"github.com/lhbotero1985/booking-platform-backend/internal/platform/audit"
)

// Audited actions of Booka Clínica.
const (
	// AuditClinicalProduct: the administrator turns Booka Clínica on or moves its end.
	AuditClinicalProduct = "subscription.clinical_product"
	// AuditClinicalIncluded: the first real use of Booka Clinical included in the subscription by
	// the business's type (CL3); from then on the business is retained.
	AuditClinicalIncluded = "subscription.clinical_included"
)

// ClinicalTx is the persistence of the Booka Clínica product (C1.5, ADR-0034).
type ClinicalTx interface {
	// ClinicalProduct returns ErrNotFound when the business never had the product.
	ClinicalProduct(ctx context.Context, businessID uuid.UUID, forUpdate bool) (domain.ClinicalProduct, error)
	SaveClinicalProduct(ctx context.Context, c domain.ClinicalProduct) error
	// MarkClinicalIncluded creates or marks the row as included (CL3); false when it already was.
	MarkClinicalIncluded(ctx context.Context, businessID uuid.UUID, now time.Time) (bool, error)
	// ClinicalBusinessesAmong returns the businesses of ids that ever had the product.
	ClinicalBusinessesAmong(ctx context.Context, ids []uuid.UUID) (map[uuid.UUID]bool, error)
}

var _ subscriptions.ClinicalProducts = (*Service)(nil)

// ClinicalKinds tells the Booka Clinical a business brings by its types (CL3): HEALTH, AESTHETIC
// or "" (none). The businesses module implements it.
type ClinicalKinds interface {
	ClinicalKind(ctx context.Context, businessID uuid.UUID) (string, error)
}

// SetClinicalProfiles plugs the businesses module (composition root only, before serving): a
// business whose types bring Booka Clinical has it included in its subscription (CL3). Without it,
// only the administrator's manual activation counts.
func (s *Service) SetClinicalProfiles(k ClinicalKinds) { s.profiles = k }

// ClinicalView is the Booka Clínica product of a business as the administrator sees it: its row
// (when it exists), whether its types bring it, and its status.
type ClinicalView struct {
	Product domain.ClinicalProduct
	Exists  bool // the row exists (the product was used or activated by the administrator)
	ByType  bool // the business's types bring Booka Clinical (CL3)
	Status  domain.ClinicalStatus
}

// Included tells whether Booka Clinical comes with the subscription (by type, or marked so).
func (v ClinicalView) Included() bool { return v.ByType || v.Product.Included }

func (s *Service) byType(ctx context.Context, businessID uuid.UUID) (bool, error) {
	if s.profiles == nil {
		return false, nil
	}
	kind, err := s.profiles.ClinicalKind(ctx, businessID)
	return kind != "", err
}

// clinicalView reads the product, the subscription's entitlement and computes the status.
func (s *Service) clinicalView(ctx context.Context, tx Tx, businessID uuid.UUID, byType, forUpdate bool) (ClinicalView, error) {
	v := ClinicalView{ByType: byType}
	c, err := tx.ClinicalProduct(ctx, businessID, forUpdate)
	switch {
	case err == nil:
		v.Product, v.Exists = c, true
	case !errors.Is(err, ErrNotFound):
		return v, err
	}
	entitled := false
	sub, err := tx.SubscriptionByBusiness(ctx, businessID, false)
	switch {
	case err == nil:
		// Booka Gratis does not include Booka Clinical (phase PG, D7): read only, as expired.
		entitled = sub.Entitled(s.clock.Now()) && !sub.OnFree()
	case !errors.Is(err, ErrNotFound):
		return v, err
	}
	var row *domain.ClinicalProduct
	if v.Exists {
		row = &v.Product
	}
	v.Status, _ = domain.ClinicalStatusOf(row, byType, entitled, s.clock.Now())
	return v, nil
}

// ClinicalProduct returns the Booka Clínica product of a business (PLATFORM_ADMIN); ErrNotFound
// when it never had it and its types do not bring it.
func (s *Service) ClinicalProduct(ctx context.Context, p contract.Principal, businessID uuid.UUID) (ClinicalView, error) {
	if err := s.authz.RequirePlatformAdmin(ctx, p); err != nil {
		return ClinicalView{}, err
	}
	byType, err := s.byType(ctx, businessID)
	if err != nil {
		return ClinicalView{}, err
	}
	var v ClinicalView
	err = s.store.WithinTx(ctx, func(ctx context.Context, tx Tx) (err error) {
		v, err = s.clinicalView(ctx, tx, businessID, byType, false)
		return err
	})
	if err == nil && !v.Exists && !v.ByType {
		err = ErrNotFound
	}
	return v, err
}

// SetClinicalProduct turns Booka Clínica on until endsAt, or moves its end (PLATFORM_ADMIN): a
// later end renews or reopens it, an end at or before now ends the manual activation at once (a
// product included in the subscription stays as its subscription says). For support cases: a
// business of a clinical type has it included already (CL3). The business must have a
// subscription (ErrNotFound otherwise). Audited.
func (s *Service) SetClinicalProduct(ctx context.Context, p contract.Principal, businessID uuid.UUID, endsAt time.Time) (ClinicalView, error) {
	if err := s.authz.RequirePlatformAdmin(ctx, p); err != nil {
		return ClinicalView{}, err
	}
	byType, err := s.byType(ctx, businessID)
	if err != nil {
		return ClinicalView{}, err
	}
	var v ClinicalView
	err = s.store.WithinTx(ctx, func(ctx context.Context, tx Tx) error {
		// The subscription row is the lock of the business (and proves it exists).
		if _, err := tx.SubscriptionByBusiness(ctx, businessID, true); err != nil {
			return err
		}
		now := s.clock.Now()
		c, err := tx.ClinicalProduct(ctx, businessID, true)
		switch {
		case errors.Is(err, ErrNotFound):
			if c, err = domain.NewClinicalProduct(businessID, endsAt, now, p.UserID); err != nil {
				return err
			}
		case err != nil:
			return err
		default:
			changed, err := c.SetEnd(endsAt, now, p.UserID)
			if err != nil {
				return err
			}
			if !changed {
				v, err = s.clinicalView(ctx, tx, businessID, byType, false)
				return err
			}
		}
		if err := tx.SaveClinicalProduct(ctx, c); err != nil {
			return err
		}
		if v, err = s.clinicalView(ctx, tx, businessID, byType, false); err != nil {
			return err
		}
		return tx.AppendAudit(ctx, audit.New(ctx, now, AuditClinicalProduct, audit.Success).Actor(p.UserID).
			Business(businessID).Resource("clinical_product", businessID.String()).
			Meta("ends_at", c.EndsAt.UTC().Format(time.RFC3339)).Meta("status", string(v.Status)))
	})
	return v, err
}

// ClinicalStatus implements contract.ClinicalProducts: the status of Booka Clínica of a business
// when a clinical token is issued. A business of a clinical type is ACTIVE while its subscription
// is entitled and READ_ONLY otherwise (CL3); the first time it is ACTIVE that way its row is
// created and marked included (audited), so it is retained and keeps the product even if it later
// changes its types.
func (s *Service) ClinicalStatus(ctx context.Context, businessID uuid.UUID) (string, bool, error) {
	byType, err := s.byType(ctx, businessID)
	if err != nil {
		return "", false, err
	}
	var v ClinicalView
	err = s.store.WithinTx(ctx, func(ctx context.Context, tx Tx) error {
		if v, err = s.clinicalView(ctx, tx, businessID, byType, false); err != nil {
			return err
		}
		if v.Status != domain.ClinicalActive || !byType || v.Product.Included {
			return nil
		}
		now := s.clock.Now()
		marked, err := tx.MarkClinicalIncluded(ctx, businessID, now)
		if err != nil || !marked {
			return err
		}
		v.Exists, v.Product.Included = true, true
		return tx.AppendAudit(ctx, audit.New(ctx, now, AuditClinicalIncluded, audit.Success).
			Business(businessID).Resource("clinical_product", businessID.String()))
	})
	if err != nil || (!v.Exists && !v.ByType) {
		return "", false, err
	}
	return string(v.Status), true, nil
}

var _ subscriptions.ClinicalStatuses = (*Service)(nil)

// PeekClinicalStatus is ClinicalStatus without recording the first use (PC-C3): the business
// selector lists the memberships, and listing must not retain a business that never used Booka
// Clinical. ok is false when the business has no Booka Clinical (no row, no clinical type).
func (s *Service) PeekClinicalStatus(ctx context.Context, businessID uuid.UUID) (string, bool, error) {
	byType, err := s.byType(ctx, businessID)
	if err != nil {
		return "", false, err
	}
	var v ClinicalView
	err = s.store.WithinTx(ctx, func(ctx context.Context, tx Tx) error {
		v, err = s.clinicalView(ctx, tx, businessID, byType, false)
		return err
	})
	if err != nil || (!v.Exists && !v.ByType) {
		return "", false, err
	}
	return string(v.Status), true, nil
}

// markClinical sets ClinicalRetained on the subscriptions of businesses that ever had Booka
// Clínica, so their retention deadline disappears.
func markClinical(ctx context.Context, tx Tx, subs []domain.Subscription) error {
	if len(subs) == 0 {
		return nil
	}
	ids := make([]uuid.UUID, len(subs))
	for i, s := range subs {
		ids[i] = s.BusinessID
	}
	kept, err := tx.ClinicalBusinessesAmong(ctx, ids)
	if err != nil {
		return err
	}
	for i := range subs {
		subs[i].ClinicalRetained = kept[subs[i].BusinessID]
	}
	return nil
}
