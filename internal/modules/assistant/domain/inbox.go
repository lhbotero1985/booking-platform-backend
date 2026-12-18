package domain

import (
	"errors"
	"strings"
	"time"

	"github.com/google/uuid"
)

// Errors of the team's inbox (BOT4).
var (
	// ErrConversationClosed: the conversation ended (idle); a new message of the customer opens
	// another one.
	ErrConversationClosed = errors.New("assistant: conversation closed")
	// ErrTakenByOther: another member of the team answers this conversation.
	ErrTakenByOther = errors.New("assistant: conversation taken by another member")
	// ErrNotTaken: the conversation is not with the team.
	ErrNotTaken = errors.New("assistant: conversation not with the team")
)

// HandoffNoticeEvery bounds the emails to the team about one conversation: a customer who goes
// back and forth between the assistant and a person is told once in this time.
const HandoffNoticeEvery = 30 * time.Minute

// MaxNameLength bounds a member's name as recorded on conversations and messages.
const MaxNameLength = 200

// Author is who wrote a message.
type Author string

// Authors.
const (
	AuthorCustomer  Author = "CUSTOMER"
	AuthorAssistant Author = "ASSISTANT"
	AuthorStaff     Author = "STAFF"
)

// Author returns who wrote m.
func (m Message) Author() Author {
	switch {
	case m.Direction == In:
		return AuthorCustomer
	case m.AuthorUserID != uuid.Nil:
		return AuthorStaff
	default:
		return AuthorAssistant
	}
}

// Waiting reports whether the conversation waits for someone of the team to take it.
func (c Conversation) Waiting() bool { return c.Status == ConversationHuman && c.TakenBy == uuid.Nil }

// HandOff passes the conversation to the team (the customer asked for a person); true when it was
// with the assistant.
func (c *Conversation) HandOff(now time.Time) bool {
	if c.Status != ConversationBot {
		return false
	}
	c.Status, c.HandedOffAt = ConversationHuman, now
	return true
}

// Take makes a member of the team the one who answers the conversation. A conversation with the
// assistant passes to the team. Taking one another member has needs force.
func (c *Conversation) Take(userID uuid.UUID, name string, force bool, now time.Time) error {
	if c.Status == ConversationClosed {
		return ErrConversationClosed
	}
	if c.TakenBy == userID {
		return nil
	}
	if c.TakenBy != uuid.Nil && !force {
		return ErrTakenByOther
	}
	c.HandOff(now)
	c.TakenBy, c.TakenByName, c.TakenAt = userID, MemberName(name), now
	return nil
}

// Release gives the conversation back to the assistant.
func (c *Conversation) Release() error {
	switch c.Status {
	case ConversationClosed:
		return ErrConversationClosed
	case ConversationBot:
		return ErrNotTaken
	default:
	}
	c.Status, c.HandedOffAt = ConversationBot, time.Time{}
	c.TakenBy, c.TakenByName, c.TakenAt = uuid.Nil, "", time.Time{}
	return nil
}

// MemberName is a member's name as recorded: one line, bounded, never empty.
func MemberName(s string) string {
	s = strings.Join(strings.Fields(s), " ")
	if r := []rune(s); len(r) > MaxNameLength {
		s = string(r[:MaxNameLength])
	}
	if s == "" {
		return "Equipo"
	}
	return s
}

// ReleasedReply tells the customer the assistant answers again.
func ReleasedReply(b Business) Reply {
	return Reply{Kind: KindText, Text: "Te vuelve a atender el asistente virtual de *" + clean(b.Name) + "*. ¿En qué más te puedo ayudar?"}
}

// ButtonText is what a button the customer pressed says, for people (the inbox).
func ButtonText(id string) string {
	switch id {
	case ButtonServices:
		return "📋 Servicios"
	case ButtonAppointments:
		return "📅 Mis citas"
	case ButtonHuman:
		return "🙋 Una persona"
	}
	if _, yes, ok := ParseProposalButton(id); ok {
		if yes {
			return "✅ Sí (aceptó la propuesta)"
		}
		return "❌ No (no aceptó la propuesta)"
	}
	return id
}
