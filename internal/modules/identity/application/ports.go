package application

import (
	"context"
	"errors"
	"net/netip"
	"time"

	"github.com/google/uuid"

	"github.com/lhbotero1985/booking-platform-backend/internal/modules/identity/contract"
	"github.com/lhbotero1985/booking-platform-backend/internal/modules/identity/domain"
	"github.com/lhbotero1985/booking-platform-backend/internal/platform/period"
)

// Repository errors returned by Store implementations.
var (
	ErrNotFound   = errors.New("identity: not found")
	ErrEmailTaken = errors.New("identity: email already registered")
)

// Authentication errors. ErrInvalidCredentials is deliberately generic: unknown email, wrong
// password and suspended account are indistinguishable to the caller.
var (
	ErrInvalidCredentials = errors.New("identity: invalid credentials")
	ErrEmailNotVerified   = errors.New("identity: email not verified")
	ErrUnauthenticated    = errors.New("identity: unauthenticated")
)

// PasswordHasher hashes and verifies passwords (implemented with Argon2id, ADR-0006).
type PasswordHasher interface {
	// Hash returns a self-describing hash of p.
	Hash(ctx context.Context, p domain.Password) (domain.PasswordHash, error)
	// Verify reports whether p matches hash in constant time. needsRehash is true when the
	// hash was produced with weaker parameters than the current ones, so the caller can
	// transparently upgrade it after a successful login.
	Verify(ctx context.Context, p domain.Password, hash domain.PasswordHash) (ok, needsRehash bool, err error)
	// VerifyDummy spends the same time as Verify without a stored hash. Login calls it when
	// the account does not exist so response timing does not reveal registered emails.
	VerifyDummy(ctx context.Context, p domain.Password)
}

// Store runs a unit of work in a database transaction.
type Store interface {
	WithinTx(ctx context.Context, fn func(tx Tx) error) error
}

// Tx is the set of persistence operations available inside a transaction. Jobs enqueued
// through it are committed atomically with the data (transactional outbox, ADR-0008).
type Tx interface {
	// UserCounts counts the accounts (the administrator's metrics, ADR-0027).
	UserCounts(ctx context.Context, r period.Range) (contract.UserCounts, error)
	// CreateUser returns ErrEmailTaken if the email is already registered.
	CreateUser(ctx context.Context, u *domain.User) error
	// UserByEmail and UserByID return ErrNotFound when absent.
	UserByEmail(ctx context.Context, email domain.Email) (*domain.User, error)
	UserByID(ctx context.Context, id uuid.UUID) (*domain.User, error)
	MarkEmailVerified(ctx context.Context, userID uuid.UUID, now time.Time) error

	InvalidateEmailVerificationTokens(ctx context.Context, userID uuid.UUID, now time.Time) error
	CreateEmailVerificationToken(ctx context.Context, tokenHash []byte, userID uuid.UUID, now, expiresAt time.Time) error
	// ConsumeEmailVerificationToken marks a valid, unused, unexpired token as used and returns
	// its user; otherwise ErrNotFound.
	ConsumeEmailVerificationToken(ctx context.Context, tokenHash []byte, now time.Time) (uuid.UUID, error)

	// EnqueueVerificationEmail schedules the verification email for userID. Duplicate
	// requests within a short window are coalesced.
	EnqueueVerificationEmail(ctx context.Context, userID uuid.UUID) error

	UpdatePasswordHash(ctx context.Context, userID uuid.UUID, hash domain.PasswordHash) error
	// DeactivateUser pauses an ACTIVE account (ErrNotDeactivatable otherwise) and ReopenUser brings
	// back a DEACTIVATED one (ADR-0029).
	DeactivateUser(ctx context.Context, userID uuid.UUID, now time.Time) error
	ReopenUser(ctx context.Context, userID uuid.UUID, now time.Time) error
	// RequestUserDeletion starts the 30 days of an ACTIVE account before its anonymization
	// (ErrNotDeactivatable otherwise, ADR-0029 T3).
	RequestUserDeletion(ctx context.Context, userID uuid.UUID, now time.Time) error
	// ScheduleInactiveDeletions starts the 30 days before the deletion of up to limit accounts
	// deactivated at or before cutoff (ADR-0029 T4) and returns them.
	ScheduleInactiveDeletions(ctx context.Context, cutoff, now time.Time, limit int) ([]uuid.UUID, error)
	// DeletionsDue lists up to limit accounts whose deletion was requested at or before cutoff.
	DeletionsDue(ctx context.Context, cutoff time.Time, limit int) ([]uuid.UUID, error)
	// EnqueueAccountNotice schedules an email about the account itself (kind: Notice*).
	EnqueueAccountNotice(ctx context.Context, userID uuid.UUID, kind string) error
	// UpdatePhone sets the E.164 phone of a user (T6.3).
	UpdatePhone(ctx context.Context, userID uuid.UUID, phone string) error
	// UpdateFullName sets the display name of a user (P-3).
	UpdateFullName(ctx context.Context, userID uuid.UUID, fullName string) error
	// InsertMembership adds an ACTIVE membership (or reactivates a revoked one with the new
	// role). It returns contract.ErrAlreadyMember if the user is already an active member.
	InsertMembership(ctx context.Context, id, userID, businessID uuid.UUID, role contract.Role, now time.Time) error
	// ActiveMembers lists the active members of a business (OWNERs first).
	ActiveMembers(ctx context.Context, businessID uuid.UUID) ([]contract.Member, error)
	// ActiveMembersAmong returns which userIDs are active members of businessID.
	ActiveMembersAmong(ctx context.Context, businessID uuid.UUID, userIDs []uuid.UUID) ([]uuid.UUID, error)
	// ActiveRole returns the active role of userID in businessID, or contract.ErrMemberNotFound.
	ActiveRole(ctx context.Context, businessID, userID uuid.UUID) (contract.Role, error)
	// LockActiveOwners locks and returns the active OWNERs of a business until the end of the
	// transaction (serializes removals and demotions).
	LockActiveOwners(ctx context.Context, businessID uuid.UUID) ([]uuid.UUID, error)
	UpdateMembershipRole(ctx context.Context, businessID, userID uuid.UUID, role contract.Role, now time.Time) error
	RevokeMembership(ctx context.Context, businessID, userID uuid.UUID, now time.Time) error
	// LockUser locks the user row until the end of the transaction (ErrNotFound if absent).
	LockUser(ctx context.Context, userID uuid.UUID) error
	// SetPlatformAdmin sets or clears the PLATFORM_ADMIN flag (operator command only).
	SetPlatformAdmin(ctx context.Context, userID uuid.UUID, admin bool) error

	// CreateSession stores a session identified by the SHA-256 of its token.
	CreateSession(ctx context.Context, s *domain.Session, tokenHash []byte, ip *netip.Addr, userAgent string) error
	// ActiveSessionByTokenHash returns a non-revoked, unexpired session (at now) and its user,
	// or ErrNotFound.
	ActiveSessionByTokenHash(ctx context.Context, tokenHash []byte, now time.Time) (*domain.Session, *domain.User, error)
	TouchSession(ctx context.Context, sessionID uuid.UUID, now, idleExpiresAt time.Time) error
	RevokeSession(ctx context.Context, sessionID, userID uuid.UUID, now time.Time) error
	RevokeAllUserSessions(ctx context.Context, userID uuid.UUID, now time.Time) (int64, error)
	RevokeOtherUserSessions(ctx context.Context, userID, keepSessionID uuid.UUID, now time.Time) (int64, error)

	InvalidatePasswordResetTokens(ctx context.Context, userID uuid.UUID, now time.Time) error
	CreatePasswordResetToken(ctx context.Context, tokenHash []byte, userID uuid.UUID, now, expiresAt time.Time) error
	// ConsumePasswordResetToken marks a valid, unused, unexpired token as used and returns its
	// user; otherwise ErrNotFound.
	ConsumePasswordResetToken(ctx context.Context, tokenHash []byte, now time.Time) (uuid.UUID, error)

	// EnqueuePasswordResetEmail schedules the reset email (coalesced per user and minute).
	EnqueuePasswordResetEmail(ctx context.Context, userID uuid.UUID) error
	// EnqueuePasswordChangedEmail schedules the "your password changed" notice.
	EnqueuePasswordChangedEmail(ctx context.Context, userID uuid.UUID) error

	// ActiveMembershipsByUser returns the user's ACTIVE memberships (any order; empty if none).
	ActiveMembershipsByUser(ctx context.Context, userID uuid.UUID) ([]contract.Membership, error)

	// AppendAudit records a security event (audit_log). Written in the same transaction as the
	// change it describes, it commits or rolls back with it.
	AppendAudit(ctx context.Context, e AuditEntry) error
}

// Mailer delivers an email with its plain-text body and, when html is not empty, its HTML version
// (mail.SMTP.SendMessage).
type Mailer interface {
	SendMessage(ctx context.Context, to, subject, text, html string) error
}
