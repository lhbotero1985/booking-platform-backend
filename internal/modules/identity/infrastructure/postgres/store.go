// Package postgres implements the identity application.Store on PostgreSQL (sqlc + pgx) and
// enqueues jobs with River in the same transaction (ADR-0008).
package postgres

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/netip"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/riverqueue/river"
	"github.com/riverqueue/river/rivertype"

	"github.com/lhbotero1985/booking-platform-backend/internal/modules/identity/application"
	"github.com/lhbotero1985/booking-platform-backend/internal/modules/identity/contract"
	"github.com/lhbotero1985/booking-platform-backend/internal/modules/identity/domain"
	"github.com/lhbotero1985/booking-platform-backend/internal/modules/identity/infrastructure/sqlcgen"
	"github.com/lhbotero1985/booking-platform-backend/internal/modules/identity/infrastructure/worker"
	"github.com/lhbotero1985/booking-platform-backend/internal/platform/db"
)

// JobInserter is the subset of the River client used to enqueue jobs transactionally.
type JobInserter interface {
	InsertTx(ctx context.Context, tx pgx.Tx, args river.JobArgs, opts *river.InsertOpts) (*rivertype.JobInsertResult, error)
}

// Store implements application.Store.
type Store struct {
	pool *pgxpool.Pool
	jobs JobInserter
}

// NewStore builds the store.
func NewStore(pool *pgxpool.Pool, jobs JobInserter) *Store {
	return &Store{pool: pool, jobs: jobs}
}

// WithinTx implements application.Store.
func (s *Store) WithinTx(ctx context.Context, fn func(tx application.Tx) error) error {
	return db.WithTx(ctx, s.pool, func(tx pgx.Tx) error {
		return fn(&txStore{tx: tx, q: sqlcgen.New(tx), jobs: s.jobs})
	})
}

type txStore struct {
	tx   pgx.Tx
	q    *sqlcgen.Queries
	jobs JobInserter
}

func (t *txStore) CreateUser(ctx context.Context, u *domain.User) error {
	var phone *string
	if p := u.Phone(); p != "" {
		phone = &p
	}
	_, err := t.q.CreateUser(ctx, sqlcgen.CreateUserParams{
		ID: u.ID(), Email: u.Email().String(), Phone: phone, PasswordHash: string(u.PasswordHash()),
		FullName: u.FullName(), Status: string(u.Status()), Locale: "es",
	})
	if db.IsUniqueViolation(err) && db.ConstraintName(err) == "users_email_unique" {
		return application.ErrEmailTaken
	}
	return err
}

func (t *txStore) UserByEmail(ctx context.Context, email domain.Email) (*domain.User, error) {
	row, err := t.q.GetUserByEmail(ctx, email.String())
	if err != nil {
		return nil, notFound(err)
	}
	return toDomain(row)
}

func (t *txStore) UserByID(ctx context.Context, id uuid.UUID) (*domain.User, error) {
	row, err := t.q.GetUserByID(ctx, id)
	if err != nil {
		return nil, notFound(err)
	}
	return toDomain(row)
}

func (t *txStore) MarkEmailVerified(ctx context.Context, userID uuid.UUID, now time.Time) error {
	return t.q.MarkUserEmailVerified(ctx, sqlcgen.MarkUserEmailVerifiedParams{ID: userID, Now: now})
}

func (t *txStore) InvalidateEmailVerificationTokens(ctx context.Context, userID uuid.UUID, now time.Time) error {
	return t.q.InvalidateEmailVerificationTokens(ctx, sqlcgen.InvalidateEmailVerificationTokensParams{UserID: userID, Now: now})
}

func (t *txStore) CreateEmailVerificationToken(ctx context.Context, hash []byte, userID uuid.UUID, now, expiresAt time.Time) error {
	return t.q.CreateEmailVerificationToken(ctx, sqlcgen.CreateEmailVerificationTokenParams{
		TokenHash: hash, UserID: userID, Now: now, ExpiresAt: expiresAt,
	})
}

func (t *txStore) ConsumeEmailVerificationToken(ctx context.Context, hash []byte, now time.Time) (uuid.UUID, error) {
	id, err := t.q.ConsumeEmailVerificationToken(ctx, sqlcgen.ConsumeEmailVerificationTokenParams{TokenHash: hash, Now: now})
	if err != nil {
		return uuid.Nil, notFound(err)
	}
	return id, nil
}

func (t *txStore) EnqueueVerificationEmail(ctx context.Context, userID uuid.UUID) error {
	if _, err := t.jobs.InsertTx(ctx, t.tx, worker.SendVerificationEmailArgs{UserID: userID}, nil); err != nil {
		return fmt.Errorf("enqueue verification email: %w", err)
	}
	return nil
}

func notFound(err error) error {
	if errors.Is(err, pgx.ErrNoRows) {
		return application.ErrNotFound
	}
	return err
}

func toDomain(r sqlcgen.User) (*domain.User, error) {
	status, err := domain.ParseUserStatus(r.Status)
	if err != nil {
		return nil, err
	}
	u := domain.RehydrateUser(r.ID, domain.Email(r.Email), r.FullName, domain.PasswordHash(r.PasswordHash),
		status, r.IsPlatformAdmin, r.EmailVerifiedAt, r.CreatedAt, r.UpdatedAt)
	if r.Phone != nil {
		u.WithPhone(*r.Phone)
	}
	return u, nil
}

func (t *txStore) UpdatePhone(ctx context.Context, userID uuid.UUID, phone string) error {
	return t.q.UpdateUserPhone(ctx, sqlcgen.UpdateUserPhoneParams{ID: userID, Phone: &phone})
}

func (t *txStore) UpdateFullName(ctx context.Context, userID uuid.UUID, fullName string) error {
	return t.q.UpdateUserFullName(ctx, sqlcgen.UpdateUserFullNameParams{ID: userID, FullName: fullName})
}

func (t *txStore) UpdatePasswordHash(ctx context.Context, userID uuid.UUID, hash domain.PasswordHash) error {
	return t.q.UpdateUserPasswordHash(ctx, sqlcgen.UpdateUserPasswordHashParams{ID: userID, PasswordHash: string(hash)})
}

func (t *txStore) InsertMembership(ctx context.Context, id, userID, businessID uuid.UUID, role contract.Role, now time.Time) error {
	n, err := t.q.UpsertMembership(ctx, sqlcgen.UpsertMembershipParams{ID: id, UserID: userID, BusinessID: businessID, Role: string(role), CreatedAt: now})
	if err != nil {
		return err
	}
	if n == 0 {
		return contract.ErrAlreadyMember
	}
	return nil
}

func (t *txStore) ActiveMembers(ctx context.Context, businessID uuid.UUID) ([]contract.Member, error) {
	rows, err := t.q.ListActiveMembersOfBusiness(ctx, businessID)
	if err != nil {
		return nil, err
	}
	out := make([]contract.Member, 0, len(rows))
	for _, r := range rows {
		role, err := domain.ParseRole(r.Role)
		if err != nil {
			return nil, fmt.Errorf("membership role %q: %w", r.Role, err)
		}
		out = append(out, contract.Member{UserID: r.UserID, FullName: r.FullName, Email: r.Email, Role: contract.Role(role), Since: r.UpdatedAt})
	}
	return out, nil
}

func (t *txStore) ActiveMembersAmong(ctx context.Context, businessID uuid.UUID, userIDs []uuid.UUID) ([]uuid.UUID, error) {
	return t.q.ActiveMembersAmong(ctx, sqlcgen.ActiveMembersAmongParams{BusinessID: businessID, UserIds: userIDs})
}

func (t *txStore) ActiveRole(ctx context.Context, businessID, userID uuid.UUID) (contract.Role, error) {
	r, err := t.q.ActiveMembershipRole(ctx, sqlcgen.ActiveMembershipRoleParams{BusinessID: businessID, UserID: userID})
	if errors.Is(err, pgx.ErrNoRows) {
		return "", contract.ErrMemberNotFound
	}
	if err != nil {
		return "", err
	}
	role, err := domain.ParseRole(r)
	if err != nil {
		return "", fmt.Errorf("membership role %q: %w", r, err)
	}
	return contract.Role(role), nil
}

func (t *txStore) LockActiveOwners(ctx context.Context, businessID uuid.UUID) ([]uuid.UUID, error) {
	return t.q.LockActiveOwners(ctx, businessID)
}

func (t *txStore) UpdateMembershipRole(ctx context.Context, businessID, userID uuid.UUID, role contract.Role, now time.Time) error {
	return t.q.UpdateMembershipRole(ctx, sqlcgen.UpdateMembershipRoleParams{BusinessID: businessID, UserID: userID, Role: string(role), UpdatedAt: now})
}

func (t *txStore) RevokeMembership(ctx context.Context, businessID, userID uuid.UUID, now time.Time) error {
	return t.q.RevokeMembership(ctx, sqlcgen.RevokeMembershipParams{BusinessID: businessID, UserID: userID, UpdatedAt: now})
}

func (t *txStore) LockUser(ctx context.Context, userID uuid.UUID) error {
	_, err := t.q.LockUser(ctx, userID)
	if errors.Is(err, pgx.ErrNoRows) {
		return application.ErrNotFound
	}
	return err
}

func (t *txStore) SetPlatformAdmin(ctx context.Context, userID uuid.UUID, admin bool) error {
	return t.q.SetUserPlatformAdmin(ctx, sqlcgen.SetUserPlatformAdminParams{ID: userID, IsPlatformAdmin: admin})
}

func (t *txStore) CreateSession(ctx context.Context, s *domain.Session, tokenHash []byte, ip *netip.Addr, userAgent string) error {
	var ua *string
	if userAgent != "" {
		ua = &userAgent
	}
	_, err := t.q.CreateSession(ctx, sqlcgen.CreateSessionParams{
		ID: s.ID(), UserID: s.UserID(), TokenHash: tokenHash, ClientType: string(s.ClientType()),
		IdleExpiresAt: s.IdleExpiresAt(), AbsoluteExpiresAt: s.AbsoluteExpiresAt(), Ip: ip, UserAgent: ua,
	})
	return err
}

func (t *txStore) ActiveSessionByTokenHash(ctx context.Context, tokenHash []byte, now time.Time) (*domain.Session, *domain.User, error) {
	row, err := t.q.GetActiveSessionByTokenHash(ctx, sqlcgen.GetActiveSessionByTokenHashParams{TokenHash: tokenHash, Now: now})
	if err != nil {
		return nil, nil, notFound(err)
	}
	ct, err := domain.ParseClientType(row.Session.ClientType)
	if err != nil {
		return nil, nil, err
	}
	u, err := toDomain(row.User)
	if err != nil {
		return nil, nil, err
	}
	s := row.Session
	return domain.RehydrateSession(s.ID, s.UserID, ct, s.CreatedAt, s.LastSeenAt, s.IdleExpiresAt, s.AbsoluteExpiresAt), u, nil
}

func (t *txStore) TouchSession(ctx context.Context, sessionID uuid.UUID, now, idleExpiresAt time.Time) error {
	return t.q.TouchSession(ctx, sqlcgen.TouchSessionParams{ID: sessionID, Now: now, IdleExpiresAt: idleExpiresAt})
}

func (t *txStore) RevokeSession(ctx context.Context, sessionID, userID uuid.UUID, now time.Time) error {
	_, err := t.q.RevokeSession(ctx, sqlcgen.RevokeSessionParams{ID: sessionID, UserID: userID, Now: now})
	return err
}

func (t *txStore) RevokeAllUserSessions(ctx context.Context, userID uuid.UUID, now time.Time) (int64, error) {
	return t.q.RevokeAllUserSessions(ctx, sqlcgen.RevokeAllUserSessionsParams{UserID: userID, Now: now})
}

func (t *txStore) RevokeOtherUserSessions(ctx context.Context, userID, keepSessionID uuid.UUID, now time.Time) (int64, error) {
	return t.q.RevokeOtherUserSessions(ctx, sqlcgen.RevokeOtherUserSessionsParams{UserID: userID, KeepSessionID: keepSessionID, Now: now})
}

func (t *txStore) InvalidatePasswordResetTokens(ctx context.Context, userID uuid.UUID, now time.Time) error {
	return t.q.InvalidatePasswordResetTokens(ctx, sqlcgen.InvalidatePasswordResetTokensParams{UserID: userID, Now: now})
}

func (t *txStore) CreatePasswordResetToken(ctx context.Context, hash []byte, userID uuid.UUID, now, expiresAt time.Time) error {
	return t.q.CreatePasswordResetToken(ctx, sqlcgen.CreatePasswordResetTokenParams{TokenHash: hash, UserID: userID, Now: now, ExpiresAt: expiresAt})
}

func (t *txStore) ConsumePasswordResetToken(ctx context.Context, hash []byte, now time.Time) (uuid.UUID, error) {
	id, err := t.q.ConsumePasswordResetToken(ctx, sqlcgen.ConsumePasswordResetTokenParams{TokenHash: hash, Now: now})
	if err != nil {
		return uuid.Nil, notFound(err)
	}
	return id, nil
}

func (t *txStore) EnqueuePasswordResetEmail(ctx context.Context, userID uuid.UUID) error {
	if _, err := t.jobs.InsertTx(ctx, t.tx, worker.SendPasswordResetEmailArgs{UserID: userID}, nil); err != nil {
		return fmt.Errorf("enqueue password reset email: %w", err)
	}
	return nil
}

func (t *txStore) DeactivateUser(ctx context.Context, userID uuid.UUID, now time.Time) error {
	n, err := t.q.DeactivateUser(ctx, sqlcgen.DeactivateUserParams{ID: userID, DeactivatedAt: &now})
	if err != nil {
		return err
	}
	if n == 0 {
		return application.ErrNotDeactivatable
	}
	return nil
}

func (t *txStore) ReopenUser(ctx context.Context, userID uuid.UUID, now time.Time) error {
	n, err := t.q.ReopenUser(ctx, sqlcgen.ReopenUserParams{ID: userID, UpdatedAt: now})
	if err != nil {
		return err
	}
	if n == 0 {
		return domain.ErrUserNotDeactivated
	}
	return nil
}

func (t *txStore) RequestUserDeletion(ctx context.Context, userID uuid.UUID, now time.Time) error {
	n, err := t.q.RequestUserDeletion(ctx, sqlcgen.RequestUserDeletionParams{ID: userID, DeletionRequestedAt: &now})
	if err != nil {
		return err
	}
	if n == 0 {
		return application.ErrNotDeactivatable
	}
	return nil
}

func (t *txStore) ScheduleInactiveDeletions(ctx context.Context, cutoff, now time.Time, limit int) ([]uuid.UUID, error) {
	return t.q.ScheduleDeletionOfInactive(ctx, sqlcgen.ScheduleDeletionOfInactiveParams{Now: &now, Cutoff: cutoff, MaxRows: int32(limit)}) //nolint:gosec // bounded by the caller
}

func (t *txStore) DeletionsDue(ctx context.Context, cutoff time.Time, limit int) ([]uuid.UUID, error) {
	return t.q.DeletionsDue(ctx, sqlcgen.DeletionsDueParams{Cutoff: cutoff, MaxRows: int32(limit)}) //nolint:gosec // bounded by the caller
}

func (t *txStore) EnqueueAccountNotice(ctx context.Context, userID uuid.UUID, kind string) error {
	if _, err := t.jobs.InsertTx(ctx, t.tx, worker.SendAccountNoticeArgs{UserID: userID, Notice: kind}, nil); err != nil {
		return fmt.Errorf("enqueue account notice: %w", err)
	}
	return nil
}

func (t *txStore) EnqueuePasswordChangedEmail(ctx context.Context, userID uuid.UUID) error {
	if _, err := t.jobs.InsertTx(ctx, t.tx, worker.SendPasswordChangedEmailArgs{UserID: userID}, nil); err != nil {
		return fmt.Errorf("enqueue password changed email: %w", err)
	}
	return nil
}

func (t *txStore) ActiveMembershipsByUser(ctx context.Context, userID uuid.UUID) ([]contract.Membership, error) {
	rows, err := t.q.ListActiveMembershipsByUser(ctx, userID)
	if err != nil {
		return nil, err
	}
	out := make([]contract.Membership, 0, len(rows))
	for _, r := range rows {
		// The CHECK constraint already restricts roles; parsing again fails closed if the
		// schema and the code ever drift.
		role, err := domain.ParseRole(r.Role)
		if err != nil {
			return nil, fmt.Errorf("membership role %q: %w", r.Role, err)
		}
		out = append(out, contract.Membership{BusinessID: r.BusinessID, Role: contract.Role(role)})
	}
	return out, nil
}

func (t *txStore) AppendAudit(ctx context.Context, e application.AuditEntry) error {
	meta, err := json.Marshal(e.Metadata)
	if err != nil {
		return fmt.Errorf("audit metadata: %w", err)
	}
	if e.Metadata == nil {
		meta = []byte("{}")
	}
	return t.q.InsertAuditEntry(ctx, sqlcgen.InsertAuditEntryParams{
		ID: e.ID, OccurredAt: e.OccurredAt, ActorUserID: e.ActorUserID, BusinessID: e.BusinessID,
		Action: e.Action, ResourceType: optional(e.ResourceType), ResourceID: optional(e.ResourceID),
		Ip: e.IP, Outcome: string(e.Outcome), Metadata: meta,
	})
}

func optional(s string) *string {
	if s == "" {
		return nil
	}
	return &s
}

// ErrDeletionNotDue means the account is no longer waiting for its deletion (reactivated) or not yet.
var ErrDeletionNotDue = errors.New("identity: deletion not due")

// AnonymizeAccount removes the person from a deleted account, in the transaction ctx carries
// (ADR-0029, T3): it locks the account and checks its deletion is still due (ErrDeletionNotDue
// otherwise), then empties its name, email, phone and password, deletes its sessions, tokens and
// addresses and revokes its memberships. audit is appended in the same transaction.
func (s *Store) AnonymizeAccount(ctx context.Context, userID uuid.UUID, cutoff, now time.Time, audit application.AuditEntry) error {
	return db.WithTx(ctx, s.pool, func(tx pgx.Tx) error {
		q := sqlcgen.New(tx)
		if _, err := q.LockPendingDeletion(ctx, sqlcgen.LockPendingDeletionParams{ID: userID, Cutoff: cutoff}); errors.Is(err, pgx.ErrNoRows) {
			return ErrDeletionNotDue
		} else if err != nil {
			return err
		}
		for _, del := range []func(context.Context, uuid.UUID) error{
			q.DeleteSessionsOfUser, q.DeleteVerificationTokensOfUser, q.DeletePasswordResetTokensOfUser, q.DeleteAddressesOfUser,
		} {
			if err := del(ctx, userID); err != nil {
				return err
			}
		}
		if err := q.RevokeMembershipsOfUser(ctx, sqlcgen.RevokeMembershipsOfUserParams{UserID: userID, UpdatedAt: now}); err != nil {
			return err
		}
		if err := q.AnonymizeUser(ctx, sqlcgen.AnonymizeUserParams{ID: userID, UpdatedAt: now}); err != nil {
			return err
		}
		return (&txStore{tx: tx, q: q, jobs: s.jobs}).AppendAudit(ctx, audit)
	})
}

// PurgeBusiness deletes this module's rows of a business whose retention ended (ADR-0025). It
// joins the transaction ctx carries (db.ContextWithTx): the deletion of a business is one
// transaction across the modules.
func (s *Store) PurgeBusiness(ctx context.Context, businessID uuid.UUID) error {
	return db.WithTx(ctx, s.pool, func(tx pgx.Tx) error {
		q := sqlcgen.New(tx)
		if err := q.PurgeMemberships(ctx, businessID); err != nil {
			return err
		}
		return nil
	})
}

// InsertClinicalAnchor implements application.ClinicalAnchorStore (C3.0).
func (s *Store) InsertClinicalAnchor(ctx context.Context, a application.ClinicalAnchor) (bool, []byte, error) {
	q := sqlcgen.New(s.pool)
	n, err := q.InsertClinicalAnchor(ctx, sqlcgen.InsertClinicalAnchorParams{BusinessID: a.BusinessID, Seq: a.Seq, Hash: a.Hash, ReceivedAt: a.ReceivedAt})
	if err != nil || n == 1 {
		return n == 1, nil, err
	}
	existing, err := q.ClinicalAnchorHash(ctx, sqlcgen.ClinicalAnchorHashParams{BusinessID: a.BusinessID, Seq: a.Seq})
	return false, existing, err
}

// ClinicalAnchors implements application.ClinicalAnchorStore (C3.0).
func (s *Store) ClinicalAnchors(ctx context.Context, businessID uuid.UUID, afterSeq int64) ([]application.ClinicalAnchor, error) {
	rows, err := sqlcgen.New(s.pool).ClinicalAnchors(ctx, sqlcgen.ClinicalAnchorsParams{
		BusinessID: businessID, AfterSeq: afterSeq, PageSize: application.ClinicalAnchorsPage,
	})
	if err != nil {
		return nil, err
	}
	out := make([]application.ClinicalAnchor, 0, len(rows))
	for _, r := range rows {
		out = append(out, application.ClinicalAnchor{BusinessID: businessID, Seq: r.Seq, Hash: r.Hash, ReceivedAt: r.ReceivedAt.UTC()})
	}
	return out, nil
}

// LatestClinicalAnchors implements application.ClinicalAnchorStore (C3B.5).
func (s *Store) LatestClinicalAnchors(ctx context.Context, businessIDs []uuid.UUID) ([]application.ClinicalAnchor, error) {
	rows, err := sqlcgen.New(s.pool).LatestClinicalAnchors(ctx, businessIDs)
	if err != nil {
		return nil, err
	}
	out := make([]application.ClinicalAnchor, 0, len(rows))
	for _, r := range rows {
		out = append(out, application.ClinicalAnchor{BusinessID: r.BusinessID, Seq: r.Seq, Hash: r.Hash, ReceivedAt: r.ReceivedAt.UTC()})
	}
	return out, nil
}
