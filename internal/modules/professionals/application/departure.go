package application

// An account that deactivates itself (ADR-0029, task T2): its professional profiles become
// INACTIVE in every business, so their upcoming appointments are to reassign (T6.7). When the
// account comes back the profiles stay inactive: the OWNER reactivates them (decision E; they
// count for the plan's limit).

import (
	"context"

	"github.com/google/uuid"

	"github.com/lhbotero1985/booking-platform-backend/internal/platform/audit"
)

// AuditProfessionalDeactivatedByAccount is audited for each profile the account's pause made
// inactive.
const AuditProfessionalDeactivatedByAccount = "professional.deactivated_by_account"

// DeactivateProfilesOf makes the account's ACTIVE profiles INACTIVE (no authorization: the
// identity module checked the account's password). It returns how many; repeating it finds none.
func (s *Service) DeactivateProfilesOf(ctx context.Context, userID uuid.UUID) (int, error) {
	n := 0
	err := s.store.WithinTx(ctx, func(ctx context.Context, tx Tx) error {
		now := s.clock.Now()
		profiles, err := tx.DeactivateProfilesOf(ctx, userID, now)
		if err != nil {
			return err
		}
		n = len(profiles)
		for id, biz := range profiles {
			e := audit.New(ctx, now, AuditProfessionalDeactivatedByAccount, audit.Success).Actor(userID).Business(biz).
				Resource("professional", id.String())
			if err := tx.AppendAudit(ctx, e); err != nil {
				return err
			}
		}
		return nil
	})
	return n, err
}
