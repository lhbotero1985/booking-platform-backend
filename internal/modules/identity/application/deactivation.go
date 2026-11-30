package application

// The owner's pause of the account (ADR-0029, task T2, decisions of the user 2026-11-29): any
// account (customer, professional, owner) deactivates itself with its password. Before the account
// closes, the other modules act (composition root): the customer's future appointments are
// canceled, its professional profiles become inactive (their appointments to reassign) and the
// businesses where it is the only OWNER are paused. Then every session is revoked and an email
// confirms it (the OWNERs of its businesses are told too). Signing in answers 403
// ACCOUNT_DEACTIVATED; Reactivate (email and password) brings it back and opens a session.

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strconv"

	"github.com/google/uuid"

	"github.com/lhbotero1985/booking-platform-backend/internal/modules/identity/contract"
	"github.com/lhbotero1985/booking-platform-backend/internal/modules/identity/domain"
	"github.com/lhbotero1985/booking-platform-backend/internal/platform/mail/brand"
)

// Audited actions of the pause of the account.
const (
	AuditAccountDeactivated = "account.deactivated"
	AuditAccountReactivated = "account.reactivated"
)

// CodeInvalidPassword is the field code of a wrong confirmation password (the same as the
// businesses module's, ADR-0029).
const CodeInvalidPassword = "INVALID_PASSWORD"

// reasonAccountDeactivated is the audit reason of a sign-in to a deactivated account.
const reasonAccountDeactivated = "account_deactivated"

// Errors of the pause of the account.
var (
	// ErrAccountDeactivated: right password, but the owner deactivated the account; it may
	// reactivate it.
	ErrAccountDeactivated = errors.New("identity: account deactivated")
	// ErrNotDeactivatable: only an ACTIVE account can be deactivated.
	ErrNotDeactivatable = domain.ErrNotDeactivatable
)

// Kinds of account notices (emails about the account itself).
const (
	NoticeAccountDeactivated = "deactivated"
)

// DeactivationEffects is what the other modules do when an account deactivates itself
// (composition root): cancel its appointments as a customer, make its professional profiles
// inactive, pause the businesses where it is the only OWNER. It runs before the account closes and
// must be safe to repeat (a failure leaves the account active: the owner tries again).
type DeactivationEffects interface {
	AccountDeactivating(ctx context.Context, userID uuid.UUID, soleOwnerOf []uuid.UUID) error
}

// SetDeactivationEffects plugs the other modules' side of the pause (composition root only,
// before serving).
func (s *Service) SetDeactivationEffects(e DeactivationEffects) { s.deactivation = e }

// DeactivateAccount pauses the caller's account, confirmed with its password.
func (s *Service) DeactivateAccount(ctx context.Context, p contract.Principal, password string) error {
	return s.closeAccount(ctx, p, password, false)
}

// closeAccount is the pause (deletion false) or the deletion request of the caller's account:
// the same effects now; the deletion anonymizes it 30 days later unless it comes back.
func (s *Service) closeAccount(ctx context.Context, p contract.Principal, password string, deletion bool) error {
	if password == "" {
		return &ValidationError{Fields: []FieldError{{"password", CodeRequired}}}
	}
	if err := s.ConfirmPassword(ctx, p, password); err != nil {
		if errors.Is(err, contract.ErrWrongPassword) {
			return &ValidationError{Fields: []FieldError{{"password", CodeInvalidPassword}}}
		}
		return err
	}
	var sole []uuid.UUID
	err := s.store.WithinTx(ctx, func(tx Tx) error {
		u, err := tx.UserByID(ctx, p.UserID)
		if err != nil {
			return err
		}
		if u.Status() != domain.UserActive {
			return ErrNotDeactivatable
		}
		ms, err := tx.ActiveMembershipsByUser(ctx, p.UserID)
		if err != nil {
			return err
		}
		for _, m := range ms {
			if m.Role != contract.RoleOwner {
				continue
			}
			owners, err := tx.LockActiveOwners(ctx, m.BusinessID)
			if err != nil {
				return err
			}
			if len(owners) == 1 {
				sole = append(sole, m.BusinessID)
			}
		}
		return nil
	})
	if err != nil {
		return err
	}
	if s.deactivation != nil {
		if err := s.deactivation.AccountDeactivating(ctx, p.UserID, sole); err != nil {
			return err
		}
	}
	now := s.clock.Now()
	var revoked int64
	action, notice, closeTx := AuditAccountDeactivated, NoticeAccountDeactivated, Tx.DeactivateUser
	if deletion {
		action, notice, closeTx = AuditAccountDeletionRequested, NoticeDeletionRequested, Tx.RequestUserDeletion
	}
	err = s.store.WithinTx(ctx, func(tx Tx) error {
		if err := closeTx(tx, ctx, p.UserID, now); err != nil {
			return err
		}
		if revoked, err = tx.RevokeAllUserSessions(ctx, p.UserID, now); err != nil {
			return err
		}
		if err := tx.AppendAudit(ctx, *s.newAudit(ctx, action, OutcomeSuccess).actor(p.UserID).
			meta("sessions_revoked", strconv.FormatInt(revoked, 10)).meta("businesses_paused", strconv.Itoa(len(sole)))); err != nil {
			return err
		}
		return tx.EnqueueAccountNotice(ctx, p.UserID, notice)
	})
	if err != nil {
		return err
	}
	s.logger.InfoContext(ctx, "account closed", slog.String("user_id", p.UserID.String()), slog.Bool("deletion", deletion),
		slog.Int("businesses_paused", len(sole)))
	return nil
}

// Reactivate brings back a deactivated account (its email and password) and opens a session,
// like Login. An active account just signs in; the other cases answer like Login.
func (s *Service) Reactivate(ctx context.Context, in LoginInput) (LoginResult, error) {
	return s.authenticate(ctx, in, true)
}

// Account notice subjects.
const (
	accountDeactivatedSubject      = "Desactivaste tu cuenta de Booka"
	professionalDeactivatedSubject = "Un profesional de tu negocio desactivó su cuenta"
)

// SendAccountNotice delivers an email about the account itself (worker job). For a deactivation
// it also tells the OWNERs of the businesses where the account is a PROFESSIONAL: its upcoming
// appointments are to reassign. An unknown account sends nothing; an unknown kind is an error.
func (s *Service) SendAccountNotice(ctx context.Context, userID uuid.UUID, kind string) error {
	if kind != NoticeAccountDeactivated && kind != NoticeDeletionRequested && kind != NoticeInactivityDeletion {
		return fmt.Errorf("account notice: unknown kind %q", kind)
	}
	var u *domain.User
	owners := map[string]string{} // email → name of the OWNERs to tell
	err := s.store.WithinTx(ctx, func(tx Tx) error {
		var err error
		if u, err = tx.UserByID(ctx, userID); errors.Is(err, ErrNotFound) {
			u = nil
			return nil
		} else if err != nil {
			return err
		}
		ms, err := tx.ActiveMembershipsByUser(ctx, userID)
		if err != nil {
			return err
		}
		for _, m := range ms {
			if m.Role != contract.RoleProfessional {
				continue
			}
			members, err := tx.ActiveMembers(ctx, m.BusinessID)
			if err != nil {
				return err
			}
			for _, o := range members {
				if o.Role == contract.RoleOwner && o.UserID != userID && o.Email != "" {
					owners[o.Email] = o.FullName
				}
			}
		}
		return nil
	})
	if err != nil || u == nil {
		return err
	}
	subject, mail := accountDeactivatedSubject, accountDeactivatedEmail(u.FullName())
	if kind == NoticeDeletionRequested || kind == NoticeInactivityDeletion {
		if u.Status() != domain.UserPendingDeletion {
			return nil // it came back (or is already anonymized) before the email left
		}
		subject, mail = deletionRequestedSubject, deletionRequestedEmail(u.FullName(), u.UpdatedAt().Add(DeletionGrace))
		if kind == NoticeInactivityDeletion {
			subject, mail = inactivityDeletionSubject, inactivityDeletionEmail(u.FullName(), u.UpdatedAt().Add(DeletionGrace))
			owners = nil // they were told when it was deactivated, two years ago
		}
	}
	if err := s.sendBranded(ctx, u.Email().String(), subject, mail); err != nil {
		return fmt.Errorf("account notice: send: %w", err)
	}
	for email, name := range owners {
		if err := s.sendBranded(ctx, email, professionalDeactivatedSubject, professionalDeactivatedEmail(name, u.FullName())); err != nil {
			return fmt.Errorf("account notice: send to an owner: %w", err)
		}
	}
	return nil
}

func accountDeactivatedEmail(name string) brand.Email {
	return brand.Email{
		Title:    "Desactivaste tu cuenta",
		Greeting: greeting(name),
		Paragraphs: []string{
			"Tu cuenta de Booka quedó desactivada: cerramos tus sesiones, cancelamos tus próximas citas y nadie puede reservarte.",
			"Tus datos se conservan. Para volver, inicia sesión con tu correo y contraseña y elige «Reactivar mi cuenta».",
		},
		Notes: []string{
			"Si eras el único dueño de un negocio, quedó en pausa; al volver puedes reactivarlo.",
			"Si no fuiste tú, restablece tu contraseña con «¿Olvidaste tu contraseña?» y contacta a soporte.",
		},
		Reason: "Recibes este aviso de seguridad por un cambio en tu cuenta de Booka.",
	}
}

func professionalDeactivatedEmail(ownerName, professional string) brand.Email {
	return brand.Email{
		Title:    "Un profesional desactivó su cuenta",
		Greeting: greeting(ownerName),
		Paragraphs: []string{
			professional + " desactivó su cuenta de Booka y ya no se le puede reservar en tu negocio.",
			"Sus próximas citas quedaron por reasignar: revísalas en la agenda y muévelas a otro profesional o cancélalas.",
		},
		Notes:  []string{"Si vuelve a Booka, su perfil seguirá inactivo hasta que tú lo actives."},
		Reason: "Recibes este correo porque eres dueño de un negocio en Booka.",
	}
}
