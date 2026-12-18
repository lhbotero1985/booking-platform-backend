package application

import (
	"context"
	"errors"
	"log/slog"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"

	"github.com/lhbotero1985/booking-platform-backend/internal/modules/assistant/domain"
	identity "github.com/lhbotero1985/booking-platform-backend/internal/modules/identity/contract"
	"github.com/lhbotero1985/booking-platform-backend/internal/platform/audit"
)

// The team's inbox (BOT4, ADR-0039 §6): any member of the business sees its conversations, takes
// one passed to a person, answers the customer from the business's number and gives it back to
// the assistant (decision 6 of the user).

// Errors of the inbox.
var (
	// ErrOptedOut: the customer wrote STOP; no one writes to that number.
	ErrOptedOut = errors.New("assistant: the customer asked not to be written")
	// ErrWindowClosed: a number served by Meta only sends free text within 24 hours of the
	// customer's last message (BOT7, ADR-0041 §5); the team waits for the customer to write.
	ErrWindowClosed = errors.New("assistant: more than 24 hours since the customer wrote")
)

// ReplyWindow is how long after the customer's last message Meta accepts free text.
const ReplyWindow = 24 * time.Hour

// Audited actions of the inbox.
const (
	AuditConversationTaken    = "assistant.conversation_taken"
	AuditConversationReleased = "assistant.conversation_released"
)

// Inbox filters (InboxQuery.Status).
const (
	InboxOpen    = "OPEN"    // with the assistant or with the team (default)
	InboxHuman   = "HUMAN"   // with the team
	InboxWaiting = "WAITING" // with the team, no one took it (filtered from HUMAN)
	InboxClosed  = "CLOSED"
	InboxAll     = "ALL"
)

// Inbox page sizes.
const (
	InboxDefaultLimit = 30
	InboxMaxLimit     = 100
	// ConversationMessagesLimit is how many messages of a conversation the inbox shows (the
	// newest; enough for the 90 days of a WhatsApp thread with one number).
	ConversationMessagesLimit = 200
	// MaxStaffText bounds a reply of the team (WhatsApp takes more; the inbox is a chat).
	MaxStaffText = 2000
	// lastPreview bounds the last message shown in the list.
	lastPreview = 140
)

// Field error codes of the inbox.
const (
	CodeInvalidStatus = "INVALID_STATUS"
	CodeInvalidCursor = "INVALID_CURSOR"
	CodeTooLong       = "TOO_LONG"
)

// InboxQuery is a page of the inbox.
type InboxQuery struct {
	Status string // Inbox*; "" is InboxOpen
	After  *InboxCursor
	Limit  int
}

// InboxPage is a page of the inbox.
type InboxPage struct {
	Items []InboxItem
	// Next is where the next page starts; nil on the last one.
	Next *InboxCursor
	// Waiting counts the conversations of the business no one took yet (all of them, not only
	// this page): the badge of the portal.
	Waiting int
}

// staffRoles may use the inbox: any member (decision 6).
var staffRoles = identity.RolesStaff

// Inbox lists the conversations of a business for its team.
func (s *Service) Inbox(ctx context.Context, p identity.Principal, businessID uuid.UUID, q InboxQuery) (InboxPage, error) {
	if _, err := s.authz.RequireBusinessRole(ctx, p, businessID, staffRoles...); err != nil {
		return InboxPage{}, err
	}
	var statuses []domain.ConversationStatus
	waitingOnly := false
	switch q.Status {
	case "", InboxOpen:
		statuses = []domain.ConversationStatus{domain.ConversationBot, domain.ConversationHuman}
	case InboxHuman:
		statuses = []domain.ConversationStatus{domain.ConversationHuman}
	case InboxWaiting:
		statuses, waitingOnly = []domain.ConversationStatus{domain.ConversationHuman}, true
	case InboxClosed:
		statuses = []domain.ConversationStatus{domain.ConversationClosed}
	case InboxAll:
		statuses = []domain.ConversationStatus{domain.ConversationBot, domain.ConversationHuman, domain.ConversationClosed}
	default:
		return InboxPage{}, &ValidationError{Fields: []FieldError{{Field: "status", Code: CodeInvalidStatus}}}
	}
	limit := q.Limit
	if limit <= 0 {
		limit = InboxDefaultLimit
	}
	limit = min(limit, InboxMaxLimit)
	var page InboxPage
	err := s.store.WithinTx(ctx, func(tx Tx) error {
		// WAITING filters the rows after reading them (taken ones are skipped): read on until the
		// page is full. The cursor is the last row looked at, so the next page starts right after
		// it and nothing is skipped.
		after := q.After
		for {
			rows, err := tx.InboxConversations(ctx, businessID, statuses, after, limit+1)
			if err != nil {
				return err
			}
			read, full := 0, false
			for _, it := range rows[:min(len(rows), limit)] {
				read++
				after = &InboxCursor{LastMessageAt: it.Conversation.LastMessageAt, ID: it.Conversation.ID}
				if !waitingOnly || it.Conversation.Waiting() {
					page.Items = append(page.Items, it)
				}
				if full = len(page.Items) == limit; full {
					break
				}
			}
			more := len(rows) > read
			if full && more {
				page.Next = after
			}
			if full || !more {
				break
			}
		}
		for i := range page.Items {
			page.Items[i].Last.Body = preview(page.Items[i].Last)
		}
		n, err := tx.CountWaiting(ctx, businessID)
		page.Waiting = n
		return err
	})
	return page, err
}

// preview is the last message as the list shows it.
func preview(m domain.Message) string {
	body := m.Body
	if m.Direction == domain.In && m.Kind == domain.KindButton {
		body = domain.ButtonText(body)
	}
	body = strings.Join(strings.Fields(body), " ")
	if utf8.RuneCountInString(body) > lastPreview {
		body = string([]rune(body)[:lastPreview-1]) + "…"
	}
	return body
}

// ConversationView is a conversation of the inbox with its messages, oldest first.
type ConversationView struct {
	Conversation domain.Conversation
	Messages     []domain.Message
	// OptedOut: the customer wrote STOP; the team cannot write to them.
	OptedOut bool
}

// InboxConversation returns a conversation of the business with its last messages.
func (s *Service) InboxConversation(ctx context.Context, p identity.Principal, businessID, id uuid.UUID) (ConversationView, error) {
	if _, err := s.authz.RequireBusinessRole(ctx, p, businessID, staffRoles...); err != nil {
		return ConversationView{}, err
	}
	var v ConversationView
	err := s.store.WithinTx(ctx, func(tx Tx) error {
		c, err := tx.Conversation(ctx, businessID, id)
		if err != nil {
			return err
		}
		v.Conversation = c
		if v.Messages, err = tx.RecentMessages(ctx, businessID, id, ConversationMessagesLimit); err != nil {
			return err
		}
		v.OptedOut, err = s.optedOut(ctx, tx, businessID, c.CustomerPhone)
		return err
	})
	return v, err
}

// TakeConversation makes the caller the member who answers a conversation; one with the
// assistant passes to the team (the assistant stops answering it). Taking one another member
// has needs force.
func (s *Service) TakeConversation(ctx context.Context, p identity.Principal, businessID, id uuid.UUID, force bool) (domain.Conversation, error) {
	if _, err := s.authz.RequireBusinessRole(ctx, p, businessID, staffRoles...); err != nil {
		return domain.Conversation{}, err
	}
	name := s.memberName(ctx, p, businessID)
	now := s.clock.Now()
	var conv domain.Conversation
	err := s.store.WithinTx(ctx, func(tx Tx) error {
		c, err := tx.ConversationForUpdate(ctx, businessID, id)
		if err != nil {
			return err
		}
		if c.TakenBy == p.UserID {
			conv = c
			return nil
		}
		previous := c.TakenBy
		if err := c.Take(p.UserID, name, force, now); err != nil {
			return err
		}
		if err := tx.SaveConversation(ctx, c); err != nil {
			return err
		}
		conv = c
		e := audit.New(ctx, now, AuditConversationTaken, audit.Success).Actor(p.UserID).Business(businessID).
			Resource("assistant_conversation", id.String())
		if previous != uuid.Nil {
			e = e.Meta("from_user", previous.String())
		}
		return tx.AppendAudit(ctx, e)
	})
	return conv, err
}

// ReplyConversation sends the customer a text of the caller from the business's number. The
// conversation passes to the team and to the caller when no one took it; one another member took
// is refused.
func (s *Service) ReplyConversation(ctx context.Context, p identity.Principal, businessID, id uuid.UUID, text string) (domain.Message, error) {
	if _, err := s.authz.RequireBusinessRole(ctx, p, businessID, staffRoles...); err != nil {
		return domain.Message{}, err
	}
	text = strings.TrimSpace(strings.ReplaceAll(text, "\r\n", "\n"))
	switch {
	case text == "":
		return domain.Message{}, &ValidationError{Fields: []FieldError{{Field: "text", Code: CodeRequired}}}
	case utf8.RuneCountInString(text) > MaxStaffText:
		return domain.Message{}, &ValidationError{Fields: []FieldError{{Field: "text", Code: CodeTooLong}}}
	}
	if !s.cfg.Enabled {
		return domain.Message{}, ErrDisabled
	}
	name := s.memberName(ctx, p, businessID)
	now := s.clock.Now()
	var out domain.Message
	err := s.store.WithinTx(ctx, func(tx Tx) error {
		c, err := tx.ConversationForUpdate(ctx, businessID, id)
		if err != nil {
			return err
		}
		ch, err := s.channelServing(ctx, tx, businessID)
		if err != nil {
			return err
		}
		if !ch.Evolution() {
			n, err := tx.CountInboundSince(ctx, businessID, c.CustomerPhone, now.Add(-ReplyWindow))
			if err != nil {
				return err
			}
			if n == 0 {
				return ErrWindowClosed
			}
		}
		if opted, err := s.optedOut(ctx, tx, businessID, c.CustomerPhone); err != nil || opted {
			if err == nil {
				err = ErrOptedOut
			}
			return err
		}
		took := c.TakenBy != p.UserID
		if err := c.Take(p.UserID, name, false, now); err != nil {
			return err
		}
		c.LastMessageAt = now
		if err := tx.SaveConversation(ctx, c); err != nil {
			return err
		}
		if took {
			if err := tx.AppendAudit(ctx, audit.New(ctx, now, AuditConversationTaken, audit.Success).Actor(p.UserID).
				Business(businessID).Resource("assistant_conversation", id.String())); err != nil {
				return err
			}
		}
		out = domain.Message{
			ID: uuid.Must(uuid.NewV7()), BusinessID: businessID, ConversationID: id, Direction: domain.Out, Kind: domain.KindText,
			Body: text, Status: domain.StatusPending, CreatedAt: now, AuthorUserID: p.UserID, AuthorName: c.TakenByName,
		}
		return tx.InsertOutbound(ctx, out)
	})
	return out, err
}

// ReleaseConversation gives a conversation back to the assistant and tells the customer. Any
// member may do it (decision 6).
func (s *Service) ReleaseConversation(ctx context.Context, p identity.Principal, businessID, id uuid.UUID) (domain.Conversation, error) {
	if _, err := s.authz.RequireBusinessRole(ctx, p, businessID, staffRoles...); err != nil {
		return domain.Conversation{}, err
	}
	info, err := s.biz.BusinessInfo(ctx, businessID)
	if err != nil && !errors.Is(err, ErrNotFound) {
		return domain.Conversation{}, err
	}
	now := s.clock.Now()
	var conv domain.Conversation
	err = s.store.WithinTx(ctx, func(tx Tx) error {
		c, err := tx.ConversationForUpdate(ctx, businessID, id)
		if err != nil {
			return err
		}
		previous := c.TakenBy
		if err := c.Release(); err != nil {
			return err
		}
		if err := tx.SaveConversation(ctx, c); err != nil {
			return err
		}
		conv = c
		e := audit.New(ctx, now, AuditConversationReleased, audit.Success).Actor(p.UserID).Business(businessID).
			Resource("assistant_conversation", id.String())
		if previous != uuid.Nil && previous != p.UserID {
			e = e.Meta("from_user", previous.String())
		}
		if err := tx.AppendAudit(ctx, e); err != nil {
			return err
		}
		// Tell the customer, when the number answers and they did not write STOP.
		switch err := s.serving(ctx, tx, businessID); {
		case errors.Is(err, ErrNotLinked) || !s.cfg.Enabled:
			return nil
		case err != nil:
			return err
		}
		if opted, err := s.optedOut(ctx, tx, businessID, c.CustomerPhone); err != nil || opted {
			return err
		}
		return s.insertReplies(ctx, tx, c, []domain.Reply{domain.ReleasedReply(s.business(info))}, now)
	})
	return conv, err
}

// serving checks the business's number answers: ErrNotLinked otherwise.
func (s *Service) serving(ctx context.Context, tx Tx, businessID uuid.UUID) error {
	_, err := s.channelServing(ctx, tx, businessID)
	return err
}

// channelServing is the business's channel when it serves; ErrNotLinked otherwise.
func (s *Service) channelServing(ctx context.Context, tx Tx, businessID uuid.UUID) (domain.Channel, error) {
	c, err := tx.Channel(ctx, businessID)
	if errors.Is(err, ErrNotFound) || (err == nil && !c.Serves()) {
		return domain.Channel{}, ErrNotLinked
	}
	return c, err
}

func (s *Service) optedOut(ctx context.Context, tx Tx, businessID uuid.UUID, phone string) (bool, error) {
	contact, err := tx.ContactForUpdate(ctx, businessID, phone)
	if errors.Is(err, ErrNotFound) {
		return false, nil
	}
	return contact.OptedOut(), err
}

// memberName is how the caller is recorded on what they do in the inbox.
func (s *Service) memberName(ctx context.Context, p identity.Principal, businessID uuid.UUID) string {
	if s.team != nil {
		name, err := s.team.MemberName(ctx, businessID, p.UserID)
		if err == nil {
			return domain.MemberName(name)
		}
		if !errors.Is(err, identity.ErrMemberNotFound) {
			s.logger.WarnContext(ctx, "assistant member name not read", slog.String("business_id", businessID.String()),
				slog.String("error", err.Error()))
		}
	}
	if p.IsPlatformAdmin {
		return "Soporte Booka"
	}
	return domain.MemberName("")
}

// NotifyHandoff emails the team of a business that a customer of a conversation waits for a
// person (worker). Nothing is sent when no one waits any more, someone took it, or the team was
// told about it in the last domain.HandoffNoticeEvery.
func (s *Service) NotifyHandoff(ctx context.Context, businessID, conversationID uuid.UUID) error {
	if s.notifier == nil {
		return nil
	}
	now := s.clock.Now().Truncate(time.Microsecond) // as stored
	claimed := false
	err := s.store.WithinTx(ctx, func(tx Tx) error {
		c, err := tx.ConversationForUpdate(ctx, businessID, conversationID)
		if errors.Is(err, ErrNotFound) {
			return nil
		}
		if err != nil {
			return err
		}
		if !c.Waiting() || (!c.HandoffNotifiedAt.IsZero() && now.Sub(c.HandoffNotifiedAt) < domain.HandoffNoticeEvery) {
			return nil
		}
		c.HandoffNotifiedAt, claimed = now, true
		return tx.SaveConversation(ctx, c)
	})
	if err != nil || !claimed {
		return err
	}
	info, err := s.biz.BusinessInfo(ctx, businessID)
	if err == nil {
		err = s.notifier.HandoffWaiting(ctx, businessID, info.Name)
	}
	if errors.Is(err, ErrNotFound) {
		return nil // the business is gone
	}
	if err == nil {
		return nil
	}
	// Not sent: free the claim so the retry sends it.
	if uerr := s.store.WithinTx(ctx, func(tx Tx) error {
		c, err := tx.ConversationForUpdate(ctx, businessID, conversationID)
		if err != nil || !c.HandoffNotifiedAt.Equal(now) {
			return nil //nolint:nilerr // gone or claimed again: nothing to free
		}
		c.HandoffNotifiedAt = time.Time{}
		return tx.SaveConversation(ctx, c)
	}); uerr != nil {
		s.logger.WarnContext(ctx, "assistant handoff notice claim not freed", slog.String("error", uerr.Error()))
	}
	return err
}
