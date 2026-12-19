package application

import (
	"context"
	"log/slog"
	"sync"
	"time"

	"github.com/google/uuid"
)

// MemberAccess hears that a member of some businesses entered Booka (phase PG, PG-B6): the
// subscriptions module counts with it the inactivity of Booka Gratis and brings an archived
// business back.
type MemberAccess interface {
	MembersAccessed(ctx context.Context, businessIDs []uuid.UUID, at time.Time) error
}

// memberAccessEvery bounds the reports of one account: at most one an hour per process.
const memberAccessEvery = time.Hour

// accessSeen remembers when each account was last reported (pruned when it grows).
type accessSeen struct {
	mu   sync.Mutex
	last map[uuid.UUID]time.Time
}

// due tells whether userID should be reported at now, and records it.
func (a *accessSeen) due(userID uuid.UUID, now time.Time) bool {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.last == nil {
		a.last = map[uuid.UUID]time.Time{}
	}
	if t, ok := a.last[userID]; ok && now.Sub(t) < memberAccessEvery {
		return false
	}
	if len(a.last) >= 10_000 {
		for id, t := range a.last {
			if now.Sub(t) >= memberAccessEvery {
				delete(a.last, id)
			}
		}
	}
	a.last[userID] = now
	return true
}

// SetMemberAccess plugs the listener of the member accesses (composition root only, before
// serving); nil reports nothing.
func (s *Service) SetMemberAccess(a MemberAccess) { s.memberAccess = a }

// noteMemberAccess reports that userID entered Booka at now to the businesses where it is an
// active member. Best effort: an error is logged, never returned to the request.
func (s *Service) noteMemberAccess(ctx context.Context, userID uuid.UUID, now time.Time) {
	if s.memberAccess == nil || !s.accessSeen.due(userID, now) {
		return
	}
	ms, err := s.activeMemberships(ctx, userID)
	if err != nil || len(ms) == 0 {
		if err != nil {
			s.logger.WarnContext(ctx, "member access: memberships", slog.String("error", err.Error()))
		}
		return
	}
	ids := make([]uuid.UUID, 0, len(ms))
	for _, m := range ms {
		ids = append(ids, m.BusinessID)
	}
	if err := s.memberAccess.MembersAccessed(ctx, ids, now); err != nil {
		s.logger.WarnContext(ctx, "member access", slog.String("error", err.Error()))
	}
}
