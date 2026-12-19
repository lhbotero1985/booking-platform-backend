package domain

import (
	"encoding/json"
	"strings"
	"time"
	"unicode"

	"github.com/google/uuid"
	"golang.org/x/text/runes"
	"golang.org/x/text/transform"
	"golang.org/x/text/unicode/norm"
)

// ConversationStatus is who answers a conversation.
type ConversationStatus string

// Conversation states.
const (
	ConversationBot    ConversationStatus = "BOT"    // the assistant answers
	ConversationHuman  ConversationStatus = "HUMAN"  // the customer asked for a person: the assistant is silent
	ConversationClosed ConversationStatus = "CLOSED" // idle for IdleAfter; the next message opens another
)

// IdleAfter closes a conversation without messages (assistant-plan.md §4).
const IdleAfter = 24 * time.Hour

// RetentionDays is how long conversations and messages are kept (decision 5 of the user).
const RetentionDays = 90

// Conversation is a thread between a business and one WhatsApp number.
type Conversation struct {
	ID            uuid.UUID
	BusinessID    uuid.UUID
	CustomerPhone string // E.164
	Status        ConversationStatus
	OpenedAt      time.Time
	LastMessageAt time.Time
	HandedOffAt   time.Time
	ClosedAt      time.Time
	// BusyUntil: the model is answering a turn until then (BOT2); other turns wait.
	BusyUntil time.Time
	// TakenBy is the member of the team answering it from the inbox (BOT4); uuid.Nil when no one
	// took it. TakenByName is their name when they took it.
	TakenBy     uuid.UUID
	TakenByName string
	TakenAt     time.Time
	// HandoffNotifiedAt: when the team was last told by email that it waits for a person.
	HandoffNotifiedAt time.Time
}

// Contact is a number that wrote to a business: the privacy notice it got and its STOP.
type Contact struct {
	BusinessID    uuid.UUID
	Phone         string
	NoticeVersion string // "" until the notice was sent
	NoticeSentAt  time.Time
	OptedOutAt    time.Time // zero unless it wrote STOP
	CreatedAt     time.Time
	// LimitReplyAt: the last time it got the booking link because the plan's messages ran out
	// (phase PG); zero when never.
	LimitReplyAt time.Time
}

// OptedOut reports whether the number asked not to be answered.
func (c Contact) OptedOut() bool { return !c.OptedOutAt.IsZero() }

// NoticeVersion is the version of the privacy notice sent before the first answer
// (assistant-plan.md §8).
const NoticeVersion = "v1"

// MessageKind is what a message carries.
type MessageKind string

// Message kinds.
const (
	KindText   MessageKind = "TEXT"   // written text
	KindButton MessageKind = "BUTTON" // a reply button the customer pressed
	KindAudio  MessageKind = "AUDIO"  // a voice note; Body is its transcript (BOT2a)
	KindOther  MessageKind = "OTHER"  // image, sticker, location… (not understood)
	KindNotice MessageKind = "NOTICE" // the privacy notice (outbound)
	KindMenu   MessageKind = "MENU"   // the menu with buttons (outbound)
	// KindProposal: a proposal of the assistant with its buttons (outbound, BOT3).
	KindProposal MessageKind = "PROPOSAL"
)

// Direction of a message.
type Direction string

// Directions.
const (
	In  Direction = "IN"
	Out Direction = "OUT"
)

// MessageStatus is where a message is.
type MessageStatus string

// Message states.
const (
	StatusReceived  MessageStatus = "RECEIVED"  // inbound, not answered yet
	StatusProcessed MessageStatus = "PROCESSED" // inbound, answered
	StatusPending   MessageStatus = "PENDING"   // outbound, waiting for the worker
	StatusSent      MessageStatus = "SENT"
	StatusFailed    MessageStatus = "FAILED"
)

// MaxBody bounds the text of a message (longer texts are cut).
const MaxBody = 4096

// Message is one message of a conversation.
type Message struct {
	ID             uuid.UUID
	BusinessID     uuid.UUID
	ConversationID uuid.UUID
	Direction      Direction
	Kind           MessageKind
	Body           string
	Buttons        []Button // outbound menu
	WAMessageID    string   // WhatsApp's id (inbound always; outbound once sent)
	Status         MessageStatus
	ErrorCode      string
	CreatedAt      time.Time
	ProcessedAt    time.Time
	SentAt         time.Time
	// AuthorUserID and AuthorName: the member of the team who wrote it from the inbox (BOT4);
	// uuid.Nil for the customer's messages and the assistant's.
	AuthorUserID uuid.UUID
	AuthorName   string
	// Voice notes (BOT2a): their length, the reference to download them while they wait (never
	// the audio) and how the transcription went; Body is the transcript.
	AudioSeconds int
	Media        json.RawMessage
	Transcript   TranscriptState
}

// Button is a reply button of an outbound message.
type Button struct {
	Label string `json:"label"`
	ID    string `json:"id"`
}

// Inbound is a message a customer sent to a business's number, as the gateway reported it.
type Inbound struct {
	Instance string // Evolution: the instance that received it
	// PhoneNumberID: the Meta number that received it (BOT7); then Instance is empty.
	PhoneNumberID string
	WAMessageID   string
	From          string // E.164
	Kind          MessageKind
	Text          string // TEXT: the text; BUTTON: the button's id
	SentAt        time.Time
	// AUDIO (BOT2a): the length WhatsApp reports and what the gateway needs to download it.
	AudioSeconds int
	Media        json.RawMessage
}

// Truncate cuts s to MaxBody characters.
func Truncate(s string) string {
	r := []rune(s)
	if len(r) <= MaxBody {
		return s
	}
	return string(r[:MaxBody])
}

// Intent is what an inbound message asks the menu assistant (BOT1).
type Intent string

// Intents.
const (
	IntentMenu         Intent = "MENU"         // the word "menú", or anything else without the model
	IntentChat         Intent = "CHAT"         // free text for the model (BOT2)
	IntentServices     Intent = "SERVICES"     // "Servicios" button
	IntentAppointments Intent = "APPOINTMENTS" // "Mis citas" button
	IntentHuman        Intent = "HUMAN"        // "Hablar con una persona" button or HUMANO
	IntentStop         Intent = "STOP"         // STOP: never answer this number again
	IntentStart        Intent = "START"        // INICIAR: undo a STOP
	IntentUnsupported  Intent = "UNSUPPORTED"  // media, or a voice note without a transcript
	IntentProposal     Intent = "PROPOSAL"     // a button of a proposal (BOT3)
)

// Button ids of the menu.
const (
	ButtonServices     = "menu:services"
	ButtonAppointments = "menu:appointments"
	ButtonHuman        = "menu:human"
)

// IntentOf reads what an inbound message asks. With chat (the model answers, BOT2) free text is
// IntentChat and the menu's numbers are left to the model, which sees the menu in the history: a
// "1" may answer one of its own questions.
func IntentOf(m Inbound, chat bool) Intent {
	switch m.Kind {
	case KindButton:
		switch m.Text {
		case ButtonServices:
			return IntentServices
		case ButtonAppointments:
			return IntentAppointments
		case ButtonHuman:
			return IntentHuman
		}
		if _, _, ok := ParseProposalButton(m.Text); ok {
			return IntentProposal
		}
		return IntentMenu
	case KindOther:
		return IntentUnsupported
	case KindAudio: // its transcript reads as written text (BOT2a)
		if strings.TrimSpace(m.Text) == "" {
			return IntentUnsupported
		}
	default: // written text
	}
	switch word(m.Text) {
	case "stop", "parar", "baja":
		return IntentStop
	case "iniciar", "start":
		return IntentStart
	case "humano", "persona", "asesor", "asesora":
		return IntentHuman
	case "menu":
		return IntentMenu
	}
	if chat {
		return IntentChat
	}
	switch word(m.Text) {
	case "1", "servicios":
		return IntentServices
	case "2", "citas", "mis citas":
		return IntentAppointments
	case "3":
		return IntentHuman
	}
	return IntentMenu
}

// word normalizes a short command: lower case, without accents, punctuation or extra spaces.
// Longer texts (more than three words) are not commands.
func word(s string) string {
	t := transform.Chain(norm.NFD, runes.Remove(runes.In(unicode.Mn)), norm.NFC)
	if out, _, err := transform.String(t, s); err == nil {
		s = out
	}
	s = strings.Map(func(r rune) rune {
		if unicode.IsLetter(r) || unicode.IsDigit(r) || unicode.IsSpace(r) {
			return unicode.ToLower(r)
		}
		return -1
	}, s)
	f := strings.Fields(s)
	if len(f) > 3 {
		return ""
	}
	return strings.Join(f, " ")
}
