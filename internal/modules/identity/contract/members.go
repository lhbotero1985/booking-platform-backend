package contract

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"
)

// Errors of MemberAdder.
var (
	// ErrAccountNotEligible: no active (verified, not suspended) account has that email.
	ErrAccountNotEligible = errors.New("identity: no active account with that email")
	// ErrTooManyMemberLookups: the actor looked up too many accounts by email to add them to a
	// business (phase 12, S4: the answer reveals whether an account exists); retry later.
	ErrTooManyMemberLookups = errors.New("identity: too many member lookups, retry later")
	// ErrAlreadyMember: the account already has a membership in the business.
	ErrAlreadyMember = errors.New("identity: already a member of the business")
	// ErrLastOwner: the change would leave the business without an active OWNER (there must
	// always be one person in charge, decision of 2026-11-24).
	ErrLastOwner = errors.New("identity: a business must keep at least one owner")
	// ErrMemberNotFound: the user is not an active member of the business.
	ErrMemberNotFound = errors.New("identity: not a member of the business")
)

// OwnershipClaimer makes the authenticated account the OWNER of a business it has just created
// (self-service onboarding, ADR-0018). Paid businesses have no limit (the subscriptions module
// refuses a new one while another is pending payment). Called with the caller's transaction in
// ctx; audited (membership.granted).
type OwnershipClaimer interface {
	ClaimOwnership(ctx context.Context, actor Principal, businessID uuid.UUID) error
}

// MemberAdder grants a role in a business to an existing account, found by email. It is
// authorized for PLATFORM_ADMIN and for the business OWNER, and audited (membership.granted).
// Called with a context carrying the caller's transaction (db.ContextWithTx), the membership
// is written atomically with the caller's changes.
type MemberAdder interface {
	AddMember(ctx context.Context, actor Principal, businessID uuid.UUID, email string, role Role) (userID uuid.UUID, err error)
}

// Member is an active member of a business as its OWNERs see it.
type Member struct {
	UserID   uuid.UUID
	FullName string
	Email    string
	Role     Role
	Since    time.Time
}

// MemberEnsurer makes sure an account is a member of a business (T5.2): if the account with
// email is already an active member (any role) it returns its ID unchanged; otherwise it adds it
// with role (audited). Authorized for OWNER and PLATFORM_ADMIN. Called with the caller's
// transaction in ctx it is atomic with the caller's changes.
type MemberEnsurer interface {
	EnsureMember(ctx context.Context, actor Principal, businessID uuid.UUID, email string, role Role) (userID uuid.UUID, err error)
}

// MembershipChecker answers which of the given accounts are active members of a business (one
// query). Not authorized: callers use it to derive the state of their own resources.
type MembershipChecker interface {
	ActiveMembersAmong(ctx context.Context, businessID uuid.UUID, userIDs []uuid.UUID) (map[uuid.UUID]bool, error)
}

// OwnerEmails returns the emails of the active OWNERs of a business (the notices of its
// subscription, ADR-0025). Not authorized: the caller is a background job of the platform.
type OwnerEmails interface {
	OwnerEmails(ctx context.Context, businessID uuid.UUID) ([]string, error)
}

// Team reads the active members of a business for the platform's background work and other
// modules (the inbox of the WhatsApp assistant, BOT4). Not authorized: the callers authorize
// their own use cases.
type Team interface {
	// MemberName is the full name of an active member; ErrMemberNotFound otherwise.
	MemberName(ctx context.Context, businessID, userID uuid.UUID) (string, error)
	// MemberEmails are the emails of the active members with one of roles.
	MemberEmails(ctx context.Context, businessID uuid.UUID, roles ...Role) ([]string, error)
}
