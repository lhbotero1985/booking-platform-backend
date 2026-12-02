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

// AuditClinicalProduct is recorded when the administrator turns Booka Clínica on or moves its end.
const AuditClinicalProduct = "subscription.clinical_product"

// ClinicalTx is the persistence of the Booka Clínica product (C1.5, ADR-0034).
type ClinicalTx interface {
	// ClinicalProduct returns ErrNotFound when the business never had the product.
	ClinicalProduct(ctx context.Context, businessID uuid.UUID, forUpdate bool) (domain.ClinicalProduct, error)
	SaveClinicalProduct(ctx context.Context, c domain.ClinicalProduct) error
	// ClinicalBusinessesAmong returns the businesses of ids that ever had the product.
	ClinicalBusinessesAmong(ctx context.Context, ids []uuid.UUID) (map[uuid.UUID]bool, error)
}

var _ subscriptions.ClinicalProducts = (*Service)(nil)

// ClinicalProduct returns the Booka Clínica product of a business (PLATFORM_ADMIN); ErrNotFound
// when it never had it.
func (s *Service) ClinicalProduct(ctx context.Context, p contract.Principal, businessID uuid.UUID) (domain.ClinicalProduct, error) {
	if err := s.authz.RequirePlatformAdmin(ctx, p); err != nil {
		return domain.ClinicalProduct{}, err
	}
	var c domain.ClinicalProduct
	err := s.store.WithinTx(ctx, func(ctx context.Context, tx Tx) (err error) {
		c, err = tx.ClinicalProduct(ctx, businessID, false)
		return err
	})
	return c, err
}

// SetClinicalProduct turns Booka Clínica on until endsAt, or moves its end (PLATFORM_ADMIN): a
// later end renews or reopens it, an end at or before now leaves it read-only at once. There is
// no payment yet (P55): the administrator does it once the business signed the data processing
// agreement. The business must have a subscription (ErrNotFound otherwise). Audited.
func (s *Service) SetClinicalProduct(ctx context.Context, p contract.Principal, businessID uuid.UUID, endsAt time.Time) (domain.ClinicalProduct, error) {
	if err := s.authz.RequirePlatformAdmin(ctx, p); err != nil {
		return domain.ClinicalProduct{}, err
	}
	var c domain.ClinicalProduct
	err := s.store.WithinTx(ctx, func(ctx context.Context, tx Tx) error {
		// The subscription row is the lock of the business (and proves it exists).
		if _, err := tx.SubscriptionByBusiness(ctx, businessID, true); err != nil {
			return err
		}
		now := s.clock.Now()
		var err error
		c, err = tx.ClinicalProduct(ctx, businessID, true)
		switch {
		case errors.Is(err, ErrNotFound):
			if c, err = domain.NewClinicalProduct(businessID, endsAt, now, p.UserID); err != nil {
				return err
			}
		case err != nil:
			return err
		default:
			changed, err := c.SetEnd(endsAt, now, p.UserID)
			if err != nil || !changed {
				return err
			}
		}
		if err := tx.SaveClinicalProduct(ctx, c); err != nil {
			return err
		}
		return tx.AppendAudit(ctx, audit.New(ctx, now, AuditClinicalProduct, audit.Success).Actor(p.UserID).
			Business(businessID).Resource("clinical_product", businessID.String()).
			Meta("ends_at", c.EndsAt.UTC().Format(time.RFC3339)).Meta("status", string(c.Status(now))))
	})
	return c, err
}

// ClinicalStatus implements contract.ClinicalProducts.
func (s *Service) ClinicalStatus(ctx context.Context, businessID uuid.UUID) (string, bool, error) {
	var (
		status string
		ok     bool
	)
	err := s.store.WithinTx(ctx, func(ctx context.Context, tx Tx) error {
		c, err := tx.ClinicalProduct(ctx, businessID, false)
		if errors.Is(err, ErrNotFound) {
			return nil
		}
		if err != nil {
			return err
		}
		status, ok = string(c.Status(s.clock.Now())), true
		return nil
	})
	return status, ok, err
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
