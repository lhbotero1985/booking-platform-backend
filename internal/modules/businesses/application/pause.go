package application

// The owner's pause (ADR-0029, task T1, decisions of the user 2026-11-29): the OWNER inactivates
// the business with its password; it disappears from the directory, takes no bookings, its future
// appointments are canceled (their customers are told) and its subscription is not renewed (no
// refund: the paid period or the demo keeps running). The OWNER reactivates it while it is
// entitled (paid period or demo); after that it has to pay first. Unpaid, the retention of
// ADR-0025 deletes it like any other business: the payment rules over the pause.

import (
	"context"
	"errors"
	"strings"

	"github.com/google/uuid"

	"github.com/lhbotero1985/booking-platform-backend/internal/modules/businesses/domain"
	identity "github.com/lhbotero1985/booking-platform-backend/internal/modules/identity/contract"
)

// Audited actions of the pause.
const (
	AuditBusinessInactivated = "business.inactivated"
	AuditBusinessReactivated = "business.reactivated"
)

// CodeInvalidPassword is the field code of a wrong confirmation password.
const CodeInvalidPassword = "INVALID_PASSWORD"

// Errors of the pause.
var (
	// ErrPaymentRequired: the business is no longer entitled (demo over or plan expired): it pays
	// first, then reactivates.
	ErrPaymentRequired = errors.New("businesses: pay the plan before reactivating")
	// ErrPauseUnavailable: the service was built without the password confirmation.
	ErrPauseUnavailable = errors.New("businesses: pause unavailable")
)

// AppointmentCanceler cancels the future appointments of a paused business, telling their
// customers (the scheduling module, plugged at the composition root). Repeating it is harmless.
type AppointmentCanceler interface {
	CancelFutureAppointments(ctx context.Context, businessID, actorUserID uuid.UUID) (int, error)
}

// SetPause plugs the password confirmation and the cancellation of the appointments (composition
// root only, before serving).
func (s *Service) SetPause(passwords identity.Passwords, canceler AppointmentCanceler) {
	s.passwords, s.canceler = passwords, canceler
}

// PauseResult is the business after its pause and how many appointments were canceled.
type PauseResult struct {
	Business *domain.Business
	Canceled int
}

// InactivateBusiness pauses an ACTIVE business (OWNER, with its password). Repeating it on an
// INACTIVE business cancels the future appointments again (a failed cancellation is retried).
func (s *Service) InactivateBusiness(ctx context.Context, p identity.Principal, businessID uuid.UUID, password string) (PauseResult, error) {
	if err := s.confirmOwner(ctx, p, businessID, password); err != nil {
		return PauseResult{}, err
	}
	var b *domain.Business
	err := s.store.WithinTx(ctx, func(ctx context.Context, tx Tx) error {
		var err error
		if b, err = tx.BusinessByID(ctx, businessID); err != nil {
			return err
		}
		changed, err := b.Inactivate(s.clock.Now())
		if err != nil || !changed {
			return err
		}
		if err := tx.UpdateBusiness(ctx, b); err != nil {
			return err
		}
		return tx.AppendAudit(ctx, s.audit(ctx, p, AuditBusinessInactivated, b))
	})
	if err != nil {
		return PauseResult{}, err
	}
	out := PauseResult{Business: b}
	if s.canceler != nil {
		if out.Canceled, err = s.canceler.CancelFutureAppointments(ctx, businessID, p.UserID); err != nil {
			return PauseResult{}, err
		}
	}
	return out, nil
}

// ReactivateBusiness ends the pause (OWNER, with its password) while the business is entitled
// (ErrPaymentRequired otherwise) and its location is active.
func (s *Service) ReactivateBusiness(ctx context.Context, p identity.Principal, businessID uuid.UUID, password string) (*domain.Business, error) {
	if err := s.confirmOwner(ctx, p, businessID, password); err != nil {
		return nil, err
	}
	var b *domain.Business
	err := s.store.WithinTx(ctx, func(ctx context.Context, tx Tx) error {
		var err error
		if b, err = tx.BusinessByID(ctx, businessID); err != nil {
			return err
		}
		if b.Status() == domain.StatusActive {
			return nil
		}
		if b.Status() != domain.StatusInactive {
			return domain.ErrNotInactive
		}
		entitled, err := s.entitlements.Entitled(ctx, businessID)
		if err != nil {
			return err
		}
		if !entitled {
			return ErrPaymentRequired
		}
		place, err := s.places.PlaceOfCity(ctx, b.Location().CityID)
		if err != nil {
			return err
		}
		if !place.Active {
			return ErrLocationInactive
		}
		if _, err := b.Reactivate(s.clock.Now()); err != nil {
			return err
		}
		if err := tx.UpdateBusiness(ctx, b); err != nil {
			return err
		}
		return tx.AppendAudit(ctx, s.audit(ctx, p, AuditBusinessReactivated, b))
	})
	return b, err
}

// confirmOwner checks the OWNER role first (another business is 404 before any password check),
// then the password.
func (s *Service) confirmOwner(ctx context.Context, p identity.Principal, businessID uuid.UUID, password string) error {
	if _, err := s.authz.RequireBusinessRole(ctx, p, businessID, identity.RolesOwner...); err != nil {
		return err
	}
	if s.passwords == nil {
		return ErrPauseUnavailable
	}
	if strings.TrimSpace(password) == "" {
		return &ValidationError{Fields: []FieldError{{Field: "password", Code: CodeRequired}}}
	}
	err := s.passwords.ConfirmPassword(ctx, p, password)
	if errors.Is(err, identity.ErrWrongPassword) {
		return &ValidationError{Fields: []FieldError{{Field: "password", Code: CodeInvalidPassword}}}
	}
	return err
}

// Inactive implements the businesses contract Pauses: whether the owner paused the business.
func (s *Service) Inactive(ctx context.Context, businessID uuid.UUID) (bool, error) {
	var b *domain.Business
	err := s.store.WithinTx(ctx, func(ctx context.Context, tx Tx) (err error) {
		b, err = tx.BusinessByID(ctx, businessID)
		return err
	})
	if errors.Is(err, ErrNotFound) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	return b.Status() == domain.StatusInactive, nil
}

// PauseOwnedBy pauses the ACTIVE businesses among businessIDs, the ones where actorUserID is the
// only OWNER, because that account deactivated itself (ADR-0029, T2; no authorization nor
// password here: the identity module checked them). Their future appointments are canceled like
// in InactivateBusiness. Repeating it cancels what is left.
func (s *Service) PauseOwnedBy(ctx context.Context, actorUserID uuid.UUID, businessIDs []uuid.UUID) error {
	for _, id := range businessIDs {
		err := s.store.WithinTx(ctx, func(ctx context.Context, tx Tx) error {
			b, err := tx.BusinessByID(ctx, id)
			if err != nil {
				return err
			}
			changed, err := b.Inactivate(s.clock.Now())
			if errors.Is(err, domain.ErrNotActive) || (err == nil && !changed) {
				return nil // suspended by the administrator or already paused
			}
			if err != nil {
				return err
			}
			if err := tx.UpdateBusiness(ctx, b); err != nil {
				return err
			}
			return tx.AppendAudit(ctx, s.audit(ctx, identity.Principal{UserID: actorUserID}, AuditBusinessInactivated, b).
				Meta("reason", "account_deactivated"))
		})
		if errors.Is(err, ErrNotFound) {
			continue
		}
		if err != nil {
			return err
		}
		if s.canceler != nil {
			if _, err := s.canceler.CancelFutureAppointments(ctx, id, actorUserID); err != nil {
				return err
			}
		}
	}
	return nil
}
