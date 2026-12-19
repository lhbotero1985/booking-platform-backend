// Package application holds the use cases of the WhatsApp assistant (BOT1, ADR-0039,
// ADR-0040): the owner links the business's number, the gateway's events are stored once and the
// worker answers each conversation in order with the menu (no AI yet).
//
// Rules (enforced by depguard): may import domain, the contracts of other modules and platform
// packages (audit, clock); no HTTP, database drivers or River.
package application

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	"github.com/google/uuid"

	"github.com/lhbotero1985/booking-platform-backend/internal/modules/assistant/domain"
	identity "github.com/lhbotero1985/booking-platform-backend/internal/modules/identity/contract"
	"github.com/lhbotero1985/booking-platform-backend/internal/platform/audit"
)

// Errors of the use cases.
var (
	ErrNotFound = errors.New("assistant: not found")
	// ErrDisabled: the assistant is switched off for the whole platform (ASSISTANT_ENABLED).
	ErrDisabled = errors.New("assistant: disabled")
	// ErrAlreadyLinked: the number is linked; unlink it first.
	ErrAlreadyLinked = errors.New("assistant: number already linked")
	// ErrNotLinked: the business has no number linked or being linked.
	ErrNotLinked = errors.New("assistant: no number linked")
	// ErrCapacity: the server serves ASSISTANT_MAX_INSTANCES numbers already.
	ErrCapacity = errors.New("assistant: no capacity for another number")
	// ErrGateway: the WhatsApp gateway did not answer or refused the call.
	ErrGateway = errors.New("assistant: whatsapp gateway unavailable")
	// ErrLinkUnavailable: the owner cannot link a number with the platform's provider
	// (ASSISTANT_PROVIDER=meta: the platform's administrator links it, ADR-0041 §5).
	ErrLinkUnavailable = errors.New("assistant: numbers are not linked by their owner with this provider")
)

// Audited actions (audit_log.action).
const (
	AuditLinkStarted   = "assistant.link_started"
	AuditUnlinked      = "assistant.unlinked"
	AuditEnabledChange = "assistant.enabled_changed"
)

// Authorizer is the part of the identity contract these use cases need.
type Authorizer interface {
	RequireBusinessRole(ctx context.Context, p identity.Principal, businessID uuid.UUID, allowed ...identity.Role) (identity.Role, error)
	// RequirePlatformAdmin: Booka's team links the Meta numbers (BOT7 M5).
	RequirePlatformAdmin(ctx context.Context, p identity.Principal) error
}

// GatewayInstance is an instance as the gateway reports it.
type GatewayInstance struct {
	Name  string
	State string // domain.GatewayOpen, GatewayConnecting or GatewayClose
	Phone string // E.164 when open
}

// GatewayLink is what the owner needs to link the phone.
type GatewayLink struct {
	QR          string // data:image/png;base64,…
	PairingCode string
}

// Linker links and watches the numbers served by Evolution instances (ADR-0040). Errors are
// opaque; Code names them.
type Linker interface {
	// CreateInstance creates the instance; an existing one is not an error.
	CreateInstance(ctx context.Context, name string) error
	Connect(ctx context.Context, name, number string) (GatewayLink, error)
	// FetchInstance reads one instance, with the live state of its connection; ErrNotFound when
	// it does not exist.
	FetchInstance(ctx context.Context, name string) (GatewayInstance, error)
	// ResetInstance deletes the instance and creates it again, empty (no session, no webhook).
	ResetInstance(ctx context.Context, name string) error
	ListInstances(ctx context.Context) ([]GatewayInstance, error)
	SetWebhook(ctx context.Context, name string) error
	// Logout unlinks the phone. Evolution never reconnects an instance it logged out (not even
	// after the restart WhatsApp asks for right after a pairing): only before deleting it.
	Logout(ctx context.Context, name string) error
	DeleteInstance(ctx context.Context, name string) error
	// Code is a short, loggable code of an error (never its text).
	Code(err error) string
}

// Messenger sends and fetches the messages of a provider's numbers (ADR-0041 §2); line is
// domain.Channel.Line (the instance for Evolution, the phone number id for Meta). Errors are
// opaque; Permanent tells the ones a retry cannot fix.
type Messenger interface {
	SendText(ctx context.Context, line, to, text string) (string, error)
	SendButtons(ctx context.Context, line, to, title, text, footer string, buttons []domain.Button) (string, error)
	// DownloadAudio fetches the audio of a voice note from its reference (BOT2a); it is kept in
	// memory only.
	DownloadAudio(ctx context.Context, line string, media json.RawMessage) (Audio, error)
	// Permanent reports whether a send error cannot be fixed by retrying (no WhatsApp).
	Permanent(err error) bool
	// Code is a short, loggable code of an error (never its text); CodeGatewayRejected when the
	// gateway refused the request itself.
	Code(err error) string
}

// Gateway is the Evolution API: it links the numbers and carries their messages.
type Gateway interface {
	Linker
	Messenger
}

// MetaNumber is a number of Booka's WhatsApp Business Account as Meta reports it.
type MetaNumber struct {
	Phone string // E.164
}

// MetaNumbers reads the numbers Booka's token can use (BOT7 M5); ErrNotFound when Meta does not
// know the id or the token cannot use it.
type MetaNumbers interface {
	MetaNumber(ctx context.Context, phoneNumberID string) (MetaNumber, error)
}

// MetaSignup is Meta's Embedded Signup (BOT7 M4): what Booka does, server to server, with the
// business token of an owner who connected their own number. Errors are opaque: Code is loggable,
// Rejected tells the ones Meta refused (an expired code, a number the token cannot use) and
// Revoked the ones where the token no longer works (the owner disconnected Booka in Meta).
type MetaSignup interface {
	// Exchange trades the code returned to the browser for the business token.
	Exchange(ctx context.Context, code string) (string, error)
	// Number reads a number of the account wabaID with the business token; ErrNotFound when it
	// is not in that account or the token cannot see it.
	Number(ctx context.Context, token, wabaID, phoneNumberID string) (SignupNumber, error)
	// Subscribe and Unsubscribe point the account's webhooks at Booka's app (and stop them).
	Subscribe(ctx context.Context, token, wabaID string) error
	Unsubscribe(ctx context.Context, token, wabaID string) error
	// Register registers a new number for the Cloud API with its two-step PIN.
	Register(ctx context.Context, token, phoneNumberID, pin string) error
	// Health is the number's state now.
	Health(ctx context.Context, token, phoneNumberID string) (MetaHealth, error)
	Code(err error) string
	Rejected(err error) bool
	Revoked(err error) bool
}

// SignupNumber is a number a business connects.
type SignupNumber struct {
	Phone string // E.164; "" when Meta's display is not a number
	// Registered: already on the Cloud API (a WhatsApp Business app number, coexistence, or one
	// connected before); a new number must be registered.
	Registered bool
}

// MetaHealth is the state of a connected number.
type MetaHealth struct {
	// Serving: Meta lets it send and receive (status CONNECTED).
	Serving bool
	Status  string // Meta's status, for the logs
	Quality string // GREEN, YELLOW, RED or UNKNOWN
}

// Sealer encrypts the secrets kept in the database, bound to their owner (the business id).
type Sealer interface {
	Seal(plaintext, owner []byte) ([]byte, error)
	Open(sealed, owner []byte) ([]byte, error)
}

// MetaCredentials are the sealed business token (and the PIN Booka set when it registered a new
// number) of a business that connected its own Meta number.
type MetaCredentials struct {
	BusinessID uuid.UUID
	Token      []byte // sealed
	PIN        []byte // sealed; nil for a number that was already registered
	KeyVersion int
	CreatedAt  time.Time
	UpdatedAt  time.Time
}

// CodeGatewayRejected is Gateway.Code of a request the gateway refused (a 4xx other than a
// number without WhatsApp).
const CodeGatewayRejected = "REJECTED"

// BusinessInfo is what the assistant says about a business.
type BusinessInfo struct {
	Name string
	Slug string
	// Open: ACTIVE and not paused by its owner; a closed business gets no answers.
	Open bool
}

// Businesses reads the businesses (no authorization).
type Businesses interface {
	// BusinessInfo returns the business; ErrNotFound when it does not exist.
	BusinessInfo(ctx context.Context, businessID uuid.UUID) (BusinessInfo, error)
}

// Store runs a unit of work in a database transaction.
type Store interface {
	WithinTx(ctx context.Context, fn func(tx Tx) error) error
}

// Tx is the persistence available inside a transaction. Every read and write names the business.
type Tx interface {
	// LockCapacity serializes the links of new numbers (the count against the cap).
	LockCapacity(ctx context.Context) error
	CountActiveChannels(ctx context.Context) (int, error)
	ActiveChannels(ctx context.Context) ([]domain.Channel, error)
	// Channel reads (ChannelForUpdate also locks) the channel of a business; ErrNotFound.
	Channel(ctx context.Context, businessID uuid.UUID) (domain.Channel, error)
	ChannelForUpdate(ctx context.Context, businessID uuid.UUID) (domain.Channel, error)
	// ChannelByPhoneNumberID reads the active channel of a Meta number (BOT7); ErrNotFound.
	ChannelByPhoneNumberID(ctx context.Context, phoneNumberID string) (domain.Channel, error)
	SaveChannel(ctx context.Context, c domain.Channel) error
	// MetaCredentials reads the sealed credentials of a business that connected its own Meta
	// number (BOT7 M4); ErrNotFound for the other channels.
	MetaCredentials(ctx context.Context, businessID uuid.UUID) (MetaCredentials, error)
	SaveMetaCredentials(ctx context.Context, c MetaCredentials) error
	DeleteMetaCredentials(ctx context.Context, businessID uuid.UUID) error

	// Contact reads (and locks) a number of a business; ErrNotFound.
	ContactForUpdate(ctx context.Context, businessID uuid.UUID, phone string) (domain.Contact, error)
	SaveContact(ctx context.Context, c domain.Contact) error

	// OpenConversationForUpdate locks the open conversation of a number; ErrNotFound.
	OpenConversationForUpdate(ctx context.Context, businessID uuid.UUID, phone string) (domain.Conversation, error)
	// ConversationForUpdate locks a conversation; ErrNotFound.
	ConversationForUpdate(ctx context.Context, businessID, id uuid.UUID) (domain.Conversation, error)
	// CreateConversation inserts c; false when another open one for the number won the race.
	CreateConversation(ctx context.Context, c domain.Conversation) (bool, error)
	SaveConversation(ctx context.Context, c domain.Conversation) error

	// InsertInbound stores an inbound message and queues its processing; false when its WhatsApp
	// id was stored already.
	InsertInbound(ctx context.Context, m domain.Message) (bool, error)
	// ReceivedMessages are the inbound messages of a conversation not answered yet, oldest first.
	ReceivedMessages(ctx context.Context, businessID, conversationID uuid.UUID) ([]domain.Message, error)
	MarkProcessed(ctx context.Context, businessID uuid.UUID, ids []uuid.UUID, at time.Time) error
	// InsertOutbound stores an outbound message and queues the sending of the conversation.
	InsertOutbound(ctx context.Context, m domain.Message) error
	// LockConversationSending serializes the senders of a conversation (advisory lock).
	LockConversationSending(ctx context.Context, conversationID uuid.UUID) error
	// PendingOutbound are the outbound messages of a conversation to send, oldest first.
	PendingOutbound(ctx context.Context, businessID, conversationID uuid.UUID) ([]domain.Message, error)
	SaveOutboundResult(ctx context.Context, m domain.Message) error

	// CloseIdleConversations closes, at now, the open conversations without messages since before.
	CloseIdleConversations(ctx context.Context, now, before time.Time) (int64, error)
	// PurgeMessages deletes the messages created before, and the closed conversations whose last
	// message was before.
	PurgeMessages(ctx context.Context, before time.Time) (int64, error)

	AppendAudit(ctx context.Context, e *audit.Entry) error

	// RecentMessages returns the last limit messages of a conversation, oldest first (BOT2).
	RecentMessages(ctx context.Context, businessID, conversationID uuid.UUID, limit int) ([]domain.Message, error)
	// CountInboundSince counts the messages a number sent to the business since a time.
	CountInboundSince(ctx context.Context, businessID uuid.UUID, phone string, since time.Time) (int, error)
	// SaveTranscript stores how a voice note waiting to be transcribed went (its transcript in
	// Body) and drops its reference; false when it was not waiting anymore (BOT2a).
	SaveTranscript(ctx context.Context, m domain.Message) (bool, error)
	// CountTranscribedSince counts the voice notes of a number transcribed since a time.
	CountTranscribedSince(ctx context.Context, businessID uuid.UUID, phone string, since time.Time) (int, error)
	// AddUsage adds to the business's usage of the month (first day, UTC).
	AddUsage(ctx context.Context, businessID uuid.UUID, month time.Time, u Usage) error
	// UsageMessages is the business's Usage.Messages of the month (phase PG).
	UsageMessages(ctx context.Context, businessID uuid.UUID, month time.Time) (int, error)
	// ClaimLimitNotice marks the month's email about the cap as sent; false when it already was.
	ClaimLimitNotice(ctx context.Context, businessID uuid.UUID, month, at time.Time) (bool, error)
	// FreeLimitNotice undoes a claim made at "at" (the email failed).
	FreeLimitNotice(ctx context.Context, businessID uuid.UUID, month, at time.Time) error

	// InsertProposal stores a proposal (BOT3).
	InsertProposal(ctx context.Context, p domain.Proposal) error
	// ProposalForUpdate locks a proposal of the business; ErrNotFound.
	ProposalForUpdate(ctx context.Context, businessID, id uuid.UUID) (domain.Proposal, error)
	// CloseProposal stores the use of an open proposal (UsedAt, Result, ErrorCode, AppointmentID).
	CloseProposal(ctx context.Context, p domain.Proposal) error
	// ReplaceOpenProposals closes, as replaced, the open proposals of a conversation.
	ReplaceOpenProposals(ctx context.Context, businessID, conversationID uuid.UUID, at time.Time) error
	// Savepoint runs fn in a savepoint of this transaction: fn's ctx carries the transaction, so
	// other modules' contracts join it (db.ContextWithTx), and an error of fn undoes only what fn
	// did, leaving the transaction usable.
	Savepoint(ctx context.Context, fn func(ctx context.Context) error) error

	// Conversation reads a conversation without locking it; ErrNotFound (BOT4).
	Conversation(ctx context.Context, businessID, id uuid.UUID) (domain.Conversation, error)
	// InboxConversations lists the conversations of a business in the given states, the most
	// recent first, after the cursor (nil: from the start), with their last message.
	InboxConversations(ctx context.Context, businessID uuid.UUID, statuses []domain.ConversationStatus, after *InboxCursor, limit int) ([]InboxItem, error)
	// CountWaiting counts the conversations passed to a person that no one took yet.
	CountWaiting(ctx context.Context, businessID uuid.UUID) (int, error)
	// QueueHandoffNotice queues the email to the team about a conversation passed to a person.
	QueueHandoffNotice(ctx context.Context, businessID, conversationID uuid.UUID) error
}

// InboxCursor is where a page of the inbox ends (the last conversation's last_message_at and id).
type InboxCursor struct {
	LastMessageAt time.Time
	ID            uuid.UUID
}

// InboxItem is a conversation of the inbox with its last message.
type InboxItem struct {
	Conversation domain.Conversation
	// Last is the last message (only Direction, Kind and Body) and LastAuthor who wrote it; zero
	// when the conversation has none left.
	Last       domain.Message
	LastAuthor domain.Author
}

// Team reads the members of a business (BOT4).
type Team interface {
	// MemberName is the full name of an active member; identity's ErrMemberNotFound otherwise.
	MemberName(ctx context.Context, businessID, userID uuid.UUID) (string, error)
}

// TeamNotifier tells the team of a business that a customer waits for a person (BOT4).
type TeamNotifier interface {
	HandoffWaiting(ctx context.Context, businessID uuid.UUID, businessName string) error
	// AssistantLimitReached tells the owners the assistant used the month's messages of the plan
	// (phase PG).
	AssistantLimitReached(ctx context.Context, businessID uuid.UUID, businessName string, limit int) error
}

// Usage is what the model did for a business (assistant_usage).
type Usage struct {
	Replies, Failures, ToolCalls int
	Tokens                       ModelUsage
	// Transcriptions and AudioSeconds: the voice notes transcribed (BOT2a).
	Transcriptions, AudioSeconds int
	// Messages: the customer messages answered, against the plan's cap (phase PG; a voice note
	// counts one per started 30 seconds).
	Messages int
}
