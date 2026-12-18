package application

import (
	"context"
	"errors"
	"slices"
	"time"

	"github.com/google/uuid"

	"github.com/lhbotero1985/booking-platform-backend/internal/modules/identity/contract"
	"github.com/lhbotero1985/booking-platform-backend/internal/modules/identity/domain"
	"github.com/lhbotero1985/booking-platform-backend/internal/platform/period"
)

// MemberLookupLimiter is a rate limiter keyed by actor (phase 12, S4).
type MemberLookupLimiter interface {
	Allow(key string) (ok bool, retryAfter time.Duration)
}

// SetMemberLookupLimiter limits how many accounts one actor may look up by email to add them to
// a business (AddMember, EnsureMember): whether the email has an account is visible in the
// answer, so an unlimited owner could enumerate accounts. Platform administrators are exempt.
func (s *Service) SetMemberLookupLimiter(l MemberLookupLimiter) { s.memberLookups = l }

// allowMemberLookup consumes one lookup of actor (contract.ErrTooManyMemberLookups when spent).
func (s *Service) allowMemberLookup(actor contract.Principal) error {
	if s.memberLookups == nil || contract.CheckPlatformAdmin(actor) == nil {
		return nil
	}
	if ok, _ := s.memberLookups.Allow("member-lookup|" + actor.UserID.String()); !ok {
		return contract.ErrTooManyMemberLookups
	}
	return nil
}

// AddMember implements contract.MemberAdder: grants role in businessID to the active account
// with email. PLATFORM_ADMIN may do it for any business; otherwise the actor must be the
// business OWNER (denials are audited by the authorizer). Pass a context carrying the caller's
// transaction to make it atomic with the caller's changes.
func (s *Service) AddMember(ctx context.Context, actor contract.Principal, businessID uuid.UUID, rawEmail string, role contract.Role) (uuid.UUID, error) {
	if contract.CheckPlatformAdmin(actor) != nil {
		if _, err := s.RequireBusinessRole(ctx, actor, businessID, contract.RolesOwner...); err != nil {
			return uuid.Nil, err
		}
	}
	if _, err := domain.ParseRole(string(role)); err != nil {
		return uuid.Nil, err
	}
	if err := s.allowMemberLookup(actor); err != nil {
		return uuid.Nil, err
	}
	email, err := domain.ParseEmail(rawEmail)
	if err != nil {
		return uuid.Nil, contract.ErrAccountNotEligible // no account can have a malformed email
	}
	var userID uuid.UUID
	err = s.store.WithinTx(ctx, func(tx Tx) error {
		u, err := tx.UserByEmail(ctx, email)
		if errors.Is(err, ErrNotFound) {
			return contract.ErrAccountNotEligible
		}
		if err != nil {
			return err
		}
		if u.Status() != domain.UserActive {
			return contract.ErrAccountNotEligible
		}
		now := s.clock.Now()
		if err := tx.InsertMembership(ctx, uuid.Must(uuid.NewV7()), u.ID(), businessID, role, now); err != nil {
			return err
		}
		userID = u.ID()
		return tx.AppendAudit(ctx, *s.newAudit(ctx, AuditMembershipGranted, OutcomeSuccess).
			actor(actor.UserID).business(businessID).resource("user", u.ID()).meta("role", string(role)))
	})
	return userID, err
}

// ClaimOwnership implements contract.OwnershipClaimer: the actor becomes OWNER of businessID,
// which the caller has just created in the same transaction. Paid businesses have no limit
// (decision of the user, 2026-11-28); the subscriptions module refuses a new one while another
// is pending payment.
func (s *Service) ClaimOwnership(ctx context.Context, actor contract.Principal, businessID uuid.UUID) error {
	if actor.UserID == uuid.Nil {
		return ErrUnauthenticated
	}
	return s.store.WithinTx(ctx, func(tx Tx) error {
		if err := tx.InsertMembership(ctx, uuid.Must(uuid.NewV7()), actor.UserID, businessID, contract.RoleOwner, s.clock.Now()); err != nil {
			return err
		}
		return tx.AppendAudit(ctx, *s.newAudit(ctx, AuditMembershipGranted, OutcomeSuccess).
			actor(actor.UserID).business(businessID).resource("user", actor.UserID).
			meta("role", string(contract.RoleOwner)).meta("via", "self_service"))
	})
}

// OwnerEmails implements contract.OwnerEmails.
func (s *Service) OwnerEmails(ctx context.Context, businessID uuid.UUID) ([]string, error) {
	var out []string
	err := s.store.WithinTx(ctx, func(tx Tx) error {
		ms, err := tx.ActiveMembers(ctx, businessID)
		if err != nil {
			return err
		}
		for _, m := range ms {
			if m.Role == contract.RoleOwner && m.Email != "" {
				out = append(out, m.Email)
			}
		}
		return nil
	})
	return out, err
}

// MemberName implements contract.Team.
func (s *Service) MemberName(ctx context.Context, businessID, userID uuid.UUID) (string, error) {
	name := ""
	err := s.store.WithinTx(ctx, func(tx Tx) error {
		ms, err := tx.ActiveMembers(ctx, businessID)
		if err != nil {
			return err
		}
		for _, m := range ms {
			if m.UserID == userID {
				name = m.FullName
				return nil
			}
		}
		return contract.ErrMemberNotFound
	})
	return name, err
}

// MemberEmails implements contract.Team.
func (s *Service) MemberEmails(ctx context.Context, businessID uuid.UUID, roles ...contract.Role) ([]string, error) {
	var out []string
	err := s.store.WithinTx(ctx, func(tx Tx) error {
		ms, err := tx.ActiveMembers(ctx, businessID)
		if err != nil {
			return err
		}
		for _, m := range ms {
			if slices.Contains(roles, m.Role) && m.Email != "" && !slices.Contains(out, m.Email) {
				out = append(out, m.Email)
			}
		}
		return nil
	})
	return out, err
}

// ListMembers returns the active members of a business to its OWNERs (and
// PLATFORM_ADMIN). Another business answers ErrNotFound.
func (s *Service) ListMembers(ctx context.Context, actor contract.Principal, businessID uuid.UUID) ([]contract.Member, error) {
	if _, err := s.RequireBusinessRole(ctx, actor, businessID, contract.RolesOwner...); err != nil {
		return nil, err
	}
	var out []contract.Member
	err := s.store.WithinTx(ctx, func(tx Tx) (err error) {
		out, err = tx.ActiveMembers(ctx, businessID)
		return err
	})
	return out, err
}

// ChangeMemberRole changes the role of an active member (OWNER or PLATFORM_ADMIN). A business
// always keeps at least one OWNER (ErrLastOwner). Audited with the old and new role.
func (s *Service) ChangeMemberRole(ctx context.Context, actor contract.Principal, businessID, userID uuid.UUID, role contract.Role) error {
	if _, err := s.RequireBusinessRole(ctx, actor, businessID, contract.RolesOwner...); err != nil {
		return err
	}
	if _, err := domain.ParseRole(string(role)); err != nil {
		return err
	}
	return s.store.WithinTx(ctx, func(tx Tx) error {
		owners, err := tx.LockActiveOwners(ctx, businessID)
		if err != nil {
			return err
		}
		current, err := tx.ActiveRole(ctx, businessID, userID)
		if err != nil {
			return err
		}
		if current == role {
			return nil
		}
		if current == contract.RoleOwner && len(owners) <= 1 {
			return contract.ErrLastOwner
		}
		if err := tx.UpdateMembershipRole(ctx, businessID, userID, role, s.clock.Now()); err != nil {
			return err
		}
		return tx.AppendAudit(ctx, *s.newAudit(ctx, AuditMembershipRoleChanged, OutcomeSuccess).
			actor(actor.UserID).business(businessID).resource("user", userID).
			meta("from", string(current)).meta("to", string(role)))
	})
}

// RemoveMember revokes an active membership (OWNER or PLATFORM_ADMIN; an OWNER may remove
// itself while another OWNER remains). The member loses access on its next request.
func (s *Service) RemoveMember(ctx context.Context, actor contract.Principal, businessID, userID uuid.UUID) error {
	if _, err := s.RequireBusinessRole(ctx, actor, businessID, contract.RolesOwner...); err != nil {
		return err
	}
	return s.store.WithinTx(ctx, func(tx Tx) error {
		owners, err := tx.LockActiveOwners(ctx, businessID)
		if err != nil {
			return err
		}
		current, err := tx.ActiveRole(ctx, businessID, userID)
		if err != nil {
			return err
		}
		if current == contract.RoleOwner && len(owners) <= 1 {
			return contract.ErrLastOwner
		}
		if err := tx.RevokeMembership(ctx, businessID, userID, s.clock.Now()); err != nil {
			return err
		}
		return tx.AppendAudit(ctx, *s.newAudit(ctx, AuditMembershipRevoked, OutcomeSuccess).
			actor(actor.UserID).business(businessID).resource("user", userID).meta("role", string(current)))
	})
}

// EnsureMember implements contract.MemberEnsurer (T5.2): the account with email ends up an
// active member of businessID; an existing membership (any role) is kept as it is.
func (s *Service) EnsureMember(ctx context.Context, actor contract.Principal, businessID uuid.UUID, rawEmail string, role contract.Role) (uuid.UUID, error) {
	if _, err := s.RequireBusinessRole(ctx, actor, businessID, contract.RolesOwner...); err != nil {
		return uuid.Nil, err
	}
	if _, err := domain.ParseRole(string(role)); err != nil {
		return uuid.Nil, err
	}
	if err := s.allowMemberLookup(actor); err != nil {
		return uuid.Nil, err
	}
	email, err := domain.ParseEmail(rawEmail)
	if err != nil {
		return uuid.Nil, contract.ErrAccountNotEligible
	}
	var userID uuid.UUID
	err = s.store.WithinTx(ctx, func(tx Tx) error {
		u, err := tx.UserByEmail(ctx, email)
		if errors.Is(err, ErrNotFound) {
			return contract.ErrAccountNotEligible
		}
		if err != nil {
			return err
		}
		if u.Status() != domain.UserActive {
			return contract.ErrAccountNotEligible
		}
		userID = u.ID()
		if _, err := tx.ActiveRole(ctx, businessID, userID); err == nil {
			return nil // already a member: keep the role
		} else if !errors.Is(err, contract.ErrMemberNotFound) {
			return err
		}
		if err := tx.InsertMembership(ctx, uuid.Must(uuid.NewV7()), userID, businessID, role, s.clock.Now()); err != nil {
			return err
		}
		return tx.AppendAudit(ctx, *s.newAudit(ctx, AuditMembershipGranted, OutcomeSuccess).
			actor(actor.UserID).business(businessID).resource("user", userID).meta("role", string(role)))
	})
	return userID, err
}

// ActiveMembersAmong implements contract.MembershipChecker.
func (s *Service) ActiveMembersAmong(ctx context.Context, businessID uuid.UUID, userIDs []uuid.UUID) (map[uuid.UUID]bool, error) {
	out := make(map[uuid.UUID]bool, len(userIDs))
	if len(userIDs) == 0 {
		return out, nil
	}
	err := s.store.WithinTx(ctx, func(tx Tx) error {
		ids, err := tx.ActiveMembersAmong(ctx, businessID, userIDs)
		for _, id := range ids {
			out[id] = true
		}
		return err
	})
	return out, err
}

// CountUsers implements contract.UserCounter (called by the administrator's metrics, which
// authorize the caller).
func (s *Service) CountUsers(ctx context.Context, r period.Range) (contract.UserCounts, error) {
	var out contract.UserCounts
	err := s.store.WithinTx(ctx, func(tx Tx) (err error) {
		out, err = tx.UserCounts(ctx, r)
		return err
	})
	return out, err
}
