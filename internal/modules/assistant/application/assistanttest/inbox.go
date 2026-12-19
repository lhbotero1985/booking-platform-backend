package assistanttest

import (
	"context"
	"slices"
	"strings"
	"sync"

	"github.com/google/uuid"

	"github.com/lhbotero1985/booking-platform-backend/internal/modules/assistant/application"
	"github.com/lhbotero1985/booking-platform-backend/internal/modules/assistant/domain"
	identity "github.com/lhbotero1985/booking-platform-backend/internal/modules/identity/contract"
)

func (t *tx) Conversation(ctx context.Context, businessID, id uuid.UUID) (domain.Conversation, error) {
	return t.ConversationForUpdate(ctx, businessID, id)
}

func (t *tx) InboxConversations(_ context.Context, businessID uuid.UUID, statuses []domain.ConversationStatus, after *application.InboxCursor,
	limit int,
) ([]application.InboxItem, error) {
	var out []application.InboxItem
	for _, c := range t.s.Conversations {
		if c.BusinessID != businessID || !slices.Contains(statuses, c.Status) {
			continue
		}
		if after != nil && !before(c, *after) {
			continue
		}
		it := application.InboxItem{Conversation: c}
		for _, m := range t.s.Messages {
			if m.BusinessID == businessID && m.ConversationID == c.ID {
				it.Last, it.LastAuthor = m, m.Author()
			}
		}
		out = append(out, it)
	}
	slices.SortFunc(out, func(a, b application.InboxItem) int {
		if c := b.Conversation.LastMessageAt.Compare(a.Conversation.LastMessageAt); c != 0 {
			return c
		}
		return strings.Compare(b.Conversation.ID.String(), a.Conversation.ID.String())
	})
	if len(out) > limit {
		out = out[:limit]
	}
	return out, nil
}

// before reports whether c comes after the cursor in the inbox (older, or as old with a lower id).
func before(c domain.Conversation, after application.InboxCursor) bool {
	if !c.LastMessageAt.Equal(after.LastMessageAt) {
		return c.LastMessageAt.Before(after.LastMessageAt)
	}
	return strings.Compare(c.ID.String(), after.ID.String()) < 0
}

func (t *tx) CountWaiting(_ context.Context, businessID uuid.UUID) (int, error) {
	n := 0
	for _, c := range t.s.Conversations {
		if c.BusinessID == businessID && c.Waiting() {
			n++
		}
	}
	return n, nil
}

func (t *tx) QueueHandoffNotice(_ context.Context, businessID, conversationID uuid.UUID) error {
	t.s.Jobs = append(t.s.Jobs, Job{Kind: "notify", BusinessID: businessID, ConversationID: conversationID})
	return nil
}

// JobsOf returns the queued jobs of a kind, without taking them.
func (s *Store) JobsOf(kind string) []Job {
	s.mu.Lock()
	defer s.mu.Unlock()
	var out []Job
	for _, j := range s.Jobs {
		if j.Kind == kind {
			out = append(out, j)
		}
	}
	return out
}

// Team is a fake application.Team: the names of the members by business and user.
type Team map[uuid.UUID]map[uuid.UUID]string

// MemberName implements application.Team.
func (t Team) MemberName(_ context.Context, businessID, userID uuid.UUID) (string, error) {
	if n, ok := t[businessID][userID]; ok {
		return n, nil
	}
	return "", identity.ErrMemberNotFound
}

// Notifier is a fake application.TeamNotifier.
type Notifier struct {
	mu   sync.Mutex
	Sent []uuid.UUID // businesses told
	Err  error       // returned (once) by the next call
	// Limits: businesses told their assistant messages ran out (phase PG).
	Limits []uuid.UUID
}

// AssistantLimitReached implements application.TeamNotifier.
func (n *Notifier) AssistantLimitReached(_ context.Context, businessID uuid.UUID, _ string, _ int) error {
	n.mu.Lock()
	defer n.mu.Unlock()
	if err := n.Err; err != nil {
		n.Err = nil
		return err
	}
	n.Limits = append(n.Limits, businessID)
	return nil
}

// HandoffWaiting implements application.TeamNotifier.
func (n *Notifier) HandoffWaiting(_ context.Context, businessID uuid.UUID, _ string) error {
	n.mu.Lock()
	defer n.mu.Unlock()
	if err := n.Err; err != nil {
		n.Err = nil
		return err
	}
	n.Sent = append(n.Sent, businessID)
	return nil
}

// Count returns how many notices were sent.
func (n *Notifier) Count() int {
	n.mu.Lock()
	defer n.mu.Unlock()
	return len(n.Sent)
}
