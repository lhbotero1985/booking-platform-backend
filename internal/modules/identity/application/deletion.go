package application

// The owner's deletion of the account (ADR-0029, task T3, decisions of the user 2026-11-29): the
// same as the pause now (the other modules act, every session ends), then 30 days to come back
// (signing in answers 403 ACCOUNT_DELETION_PENDING; Reactivate brings it back). When they are over
// an hourly job deletes the businesses where it is the only OWNER (decision B) and anonymizes the
// account in every module in one transaction: nothing identifies the person, the businesses keep
// their history.

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/google/uuid"

	"github.com/lhbotero1985/booking-platform-backend/internal/modules/identity/contract"
	"github.com/lhbotero1985/booking-platform-backend/internal/modules/identity/domain"
	"github.com/lhbotero1985/booking-platform-backend/internal/platform/mail/brand"
)

// DeletionGrace is how long an account whose deletion was requested may come back.
const DeletionGrace = 30 * 24 * time.Hour

// InactivityLimit is how long an account may stay deactivated before its deletion starts
// (ADR-0029 T4, decision F: 24 months, then the warning and the 30 days).
const InactivityLimit = 2 * 365 * 24 * time.Hour

// deletionBatch bounds the accounts one run anonymizes.
const deletionBatch = 50

// Audited actions of the deletion.
const (
	AuditAccountDeletionRequested = "account.deletion_requested"
	AuditAccountDeleted           = "account.deleted"
)

// Notices of the deletion: the owner asked (the date), or the account was deactivated for 24
// months (the warning and the date).
const (
	NoticeDeletionRequested  = "deletion_requested"
	NoticeInactivityDeletion = "inactivity_deletion"
)

// AuditAccountDeletionScheduled is audited when an account deactivated for 24 months starts its
// 30 days before the deletion (T4).
const AuditAccountDeletionScheduled = "account.deletion_scheduled"

// reasonAccountDeletionPending is the audit reason of a sign-in to an account being deleted.
const reasonAccountDeletionPending = "account_deletion_pending"

// ErrAccountDeletionPending means the password is right, but the owner asked to delete the
// account; it may still reactivate it.
var ErrAccountDeletionPending = errors.New("identity: account deletion pending")

// AccountPurger deletes what the account leaves (composition root, ADR-0029 T3).
type AccountPurger interface {
	// PurgeOwnedBusiness deletes a business where the account was the only OWNER (decision B),
	// like the retention of ADR-0025 does.
	PurgeOwnedBusiness(ctx context.Context, businessID uuid.UUID) error
	// PurgeAccount anonymizes the account in every module in one transaction (the identity part
	// checks the deletion is still due, else it does nothing) and deletes its images after the
	// commit. audit is appended in the transaction.
	PurgeAccount(ctx context.Context, userID uuid.UUID, cutoff, now time.Time, audit AuditEntry) error
}

// SetAccountPurger plugs the anonymization (worker composition root only, before running).
func (s *Service) SetAccountPurger(p AccountPurger) { s.purger = p }

// RequestDeletion asks to delete the caller's account, confirmed with its password: the same
// effects as DeactivateAccount now, the anonymization after DeletionGrace.
func (s *Service) RequestDeletion(ctx context.Context, p contract.Principal, password string) error {
	return s.closeAccount(ctx, p, password, true)
}

// PurgeDueAccounts anonymizes the accounts whose deletion is due (hourly job). One failure does
// not stop the others; the first one is returned.
func (s *Service) PurgeDueAccounts(ctx context.Context) error {
	now := s.clock.Now()
	if err := s.scheduleInactive(ctx, now); err != nil {
		return err
	}
	if s.purger == nil {
		return nil
	}
	cutoff := now.Add(-DeletionGrace)
	var due []uuid.UUID
	err := s.store.WithinTx(ctx, func(tx Tx) (err error) {
		due, err = tx.DeletionsDue(ctx, cutoff, deletionBatch)
		return err
	})
	if err != nil {
		return err
	}
	var first error
	for _, id := range due {
		if err := s.purgeAccount(ctx, id, cutoff, now); err != nil {
			s.logger.ErrorContext(ctx, "account deletion failed", slog.String("user_id", id.String()), slog.String("error", err.Error()))
			first = errors.Join(first, err)
		}
	}
	return first
}

// scheduleInactive starts the deletion of the accounts deactivated for InactivityLimit (T4): each
// one is warned by email and may still come back within DeletionGrace.
func (s *Service) scheduleInactive(ctx context.Context, now time.Time) error {
	return s.store.WithinTx(ctx, func(tx Tx) error {
		ids, err := tx.ScheduleInactiveDeletions(ctx, now.Add(-InactivityLimit), now, deletionBatch)
		if err != nil {
			return err
		}
		for _, id := range ids {
			e := s.newAudit(ctx, AuditAccountDeletionScheduled, OutcomeSuccess).resource("user", id).
				meta("reason", "inactivity").meta("source", "job")
			if err := tx.AppendAudit(ctx, *e); err != nil {
				return err
			}
			if err := tx.EnqueueAccountNotice(ctx, id, NoticeInactivityDeletion); err != nil {
				return err
			}
		}
		return nil
	})
}

func (s *Service) purgeAccount(ctx context.Context, userID uuid.UUID, cutoff, now time.Time) error {
	var sole []uuid.UUID
	still := false
	err := s.store.WithinTx(ctx, func(tx Tx) error {
		u, err := tx.UserByID(ctx, userID)
		if err != nil {
			return err
		}
		if still = u.Status() == domain.UserPendingDeletion; !still {
			return nil // it came back meanwhile
		}
		ms, err := tx.ActiveMembershipsByUser(ctx, userID)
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
	if err != nil || !still {
		return err
	}
	for _, b := range sole {
		if err := s.purger.PurgeOwnedBusiness(ctx, b); err != nil {
			return fmt.Errorf("delete business %s: %w", b, err)
		}
	}
	e := s.newAudit(ctx, AuditAccountDeleted, OutcomeSuccess).resource("user", userID).meta("source", "job")
	e.OccurredAt = now
	if err := s.purger.PurgeAccount(ctx, userID, cutoff, now, *e); err != nil {
		return err
	}
	s.logger.InfoContext(ctx, "account deleted", slog.String("user_id", userID.String()), slog.Int("businesses_deleted", len(sole)))
	return nil
}

const deletionRequestedSubject = "Tu cuenta de Booka se eliminará"

const inactivityDeletionSubject = "Tu cuenta de Booka lleva dos años desactivada"

func inactivityDeletionEmail(name string, at time.Time) brand.Email {
	return brand.Email{
		Title:    "Tu cuenta lleva dos años desactivada",
		Greeting: greeting(name),
		Paragraphs: []string{
			"Desactivaste tu cuenta de Booka hace dos años y no has vuelto. Para no guardar tus datos más tiempo del necesario, la eliminaremos.",
			"El " + spanishDateTime(at) + " borraremos tus datos personales (nombre, correo, celular, direcciones, foto) de forma definitiva.",
			"Si quieres conservarla, inicia sesión con tu correo y contraseña antes de esa fecha y elige «Reactivar mi cuenta».",
		},
		Reason: "Recibes este aviso porque tienes una cuenta desactivada en Booka.",
	}
}

func deletionRequestedEmail(name string, at time.Time) brand.Email {
	return brand.Email{
		Title:    "Pediste eliminar tu cuenta",
		Greeting: greeting(name),
		Paragraphs: []string{
			"Recibimos tu solicitud: cerramos tus sesiones, cancelamos tus próximas citas y nadie puede reservarte.",
			"El " + spanishDateTime(at) + " borraremos tus datos personales (nombre, correo, celular, direcciones, foto) de forma definitiva. Los negocios conservan su historial, sin tus datos.",
			"Si cambias de opinión antes de esa fecha, inicia sesión con tu correo y contraseña y elige «Reactivar mi cuenta».",
		},
		Notes: []string{
			"Si eras el único dueño de un negocio, quedó en pausa y se borrará junto con tu cuenta.",
			"Si no fuiste tú, reactiva tu cuenta y cambia la contraseña de inmediato.",
		},
		Reason: "Recibes este aviso de seguridad por un cambio en tu cuenta de Booka.",
	}
}
