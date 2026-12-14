package application

// Changes of the account by its owner (frontend proposal P-3, 2026-11-30): only the display name.
// The email needs a new verification and the phone has PUT /me/phone; the customer cards of the
// businesses keep their own copy of the name.

import (
	"context"
	"errors"
	"log/slog"

	"github.com/lhbotero1985/booking-platform-backend/internal/modules/identity/contract"
	"github.com/lhbotero1985/booking-platform-backend/internal/modules/identity/domain"
)

// AuditAccountUpdated is audited when an account changes its name (the name is not logged).
const AuditAccountUpdated = "account.updated"

// UpdateMeInput are the fields of PATCH /me; nil is unchanged.
type UpdateMeInput struct {
	FullName *string
}

// UpdateMe changes the caller's account. Without any field it is a validation error.
func (s *Service) UpdateMe(ctx context.Context, p contract.Principal, in UpdateMeInput) (*domain.User, error) {
	if in.FullName == nil {
		return nil, &ValidationError{Fields: []FieldError{{"fullName", CodeRequired}}}
	}
	var u *domain.User
	err := s.store.WithinTx(ctx, func(tx Tx) (err error) {
		if u, err = tx.UserByID(ctx, p.UserID); err != nil {
			return err
		}
		changed, err := u.Rename(*in.FullName, s.clock.Now())
		if errors.Is(err, domain.ErrInvalidFullName) {
			return &ValidationError{Fields: []FieldError{{"fullName", CodeInvalidFullName}}}
		}
		if err != nil || !changed {
			return err
		}
		if err := tx.UpdateFullName(ctx, p.UserID, u.FullName()); err != nil {
			return err
		}
		return tx.AppendAudit(ctx, *s.newAudit(ctx, AuditAccountUpdated, OutcomeSuccess).actor(p.UserID))
	})
	if err != nil {
		return nil, err
	}
	s.logger.InfoContext(ctx, "account updated", slog.String("user_id", p.UserID.String()))
	return u, nil
}
