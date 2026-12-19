package application

// Inactivity of Booka Gratis (phase PG, PG-B6, ADR-0042, decision D10): when no member of a
// business on the free plan enters Booka for 6 months its owners get a notice; at 12 months (and
// 30 days after the notice at least) the business is archived: not entitled, so it leaves the
// search and its page. Nothing is deleted, and a member entering Booka brings it back. Paid
// plans and demos are never archived.

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"

	"github.com/lhbotero1985/booking-platform-backend/internal/modules/subscriptions/domain"
	"github.com/lhbotero1985/booking-platform-backend/internal/platform/audit"
)

// NoticeInactive tells the owners that the business will be archived (Date) if nobody enters.
const NoticeInactive = "INACTIVE"

// Audited actions of the inactivity.
const (
	AuditInactivityNotice = "subscription.inactivity_notice"
	AuditArchived         = "subscription.archived"
	AuditUnarchived       = "subscription.unarchived"
)

// accessRewrite bounds the writes of the member accesses: one an hour per business.
const accessRewrite = time.Hour

// InactivityTx is the persistence of the inactivity inside a transaction.
type InactivityTx interface {
	// InactivityNoticesDue lists businesses on Booka Gratis without a member access since before
	// and without the notice.
	InactivityNoticesDue(ctx context.Context, before time.Time, limit int) ([]uuid.UUID, error)
	// MarkInactivityNotice records the notice at at if the business still qualifies (ok false
	// otherwise) and returns its last member access.
	MarkInactivityNotice(ctx context.Context, businessID uuid.UUID, at, before time.Time) (lastAccess time.Time, ok bool, err error)
	// ArchivesDue lists noticed (by noticedBefore) businesses on Booka Gratis without a member
	// access since before.
	ArchivesDue(ctx context.Context, before, noticedBefore time.Time, limit int) ([]uuid.UUID, error)
	// ArchiveInactive archives the business if it still qualifies.
	ArchiveInactive(ctx context.Context, businessID uuid.UUID, at, before, noticedBefore time.Time) (bool, error)
	// TouchMemberAccess records a member access at at for the businesses last touched before
	// staleBefore (or noticed or archived): it clears the notice and the archive and returns the
	// businesses that were archived.
	TouchMemberAccess(ctx context.Context, businessIDs []uuid.UUID, at, staleBefore time.Time) ([]uuid.UUID, error)
}

// MembersAccessed implements the identity MemberAccess port: a member of these businesses entered
// Booka at at. The inactivity count starts again and an archived business comes back (audited).
func (s *Service) MembersAccessed(ctx context.Context, businessIDs []uuid.UUID, at time.Time) error {
	if len(businessIDs) == 0 {
		return nil
	}
	return s.store.WithinTx(ctx, func(ctx context.Context, tx Tx) error {
		back, err := tx.TouchMemberAccess(ctx, businessIDs, at, at.Add(-accessRewrite))
		if err != nil {
			return err
		}
		for _, id := range back {
			if err := tx.AppendAudit(ctx, audit.New(ctx, at, AuditUnarchived, audit.Success).Business(id).
				Resource("subscription", id.String()).Meta("source", "member_access")); err != nil {
				return err
			}
		}
		return nil
	})
}

// inactivity is the part of the billing run that sends the notices and archives.
func (s *Service) inactivity(ctx context.Context) error {
	now := s.clock.Now()
	noticeBefore, archiveBefore, noticedBefore := domain.InactivityCutoffs(now)
	var errs []error
	ids, err := s.batch(ctx, func(ctx context.Context, tx Tx) ([]uuid.UUID, error) {
		return tx.InactivityNoticesDue(ctx, noticeBefore, billingBatch)
	})
	errs = append(errs, err)
	for _, id := range ids {
		errs = append(errs, s.store.WithinTx(ctx, func(ctx context.Context, tx Tx) error {
			last, ok, err := tx.MarkInactivityNotice(ctx, id, now, noticeBefore)
			if err != nil || !ok {
				return err
			}
			if err := tx.AppendAudit(ctx, audit.New(ctx, now, AuditInactivityNotice, audit.Success).Business(id).
				Resource("subscription", id.String()).Meta("source", "job")); err != nil {
				return err
			}
			return tx.EnqueueNotice(ctx, Notice{BusinessID: id, Kind: NoticeInactive, Date: domain.ArchiveDate(last, now)})
		}))
	}
	ids, err = s.batch(ctx, func(ctx context.Context, tx Tx) ([]uuid.UUID, error) {
		return tx.ArchivesDue(ctx, archiveBefore, noticedBefore, billingBatch)
	})
	errs = append(errs, err)
	for _, id := range ids {
		errs = append(errs, s.store.WithinTx(ctx, func(ctx context.Context, tx Tx) error {
			ok, err := tx.ArchiveInactive(ctx, id, now, archiveBefore, noticedBefore)
			if err != nil || !ok {
				return err
			}
			return tx.AppendAudit(ctx, audit.New(ctx, now, AuditArchived, audit.Success).Business(id).
				Resource("subscription", id.String()).Meta("source", "job"))
		}))
	}
	return errors.Join(errs...)
}
