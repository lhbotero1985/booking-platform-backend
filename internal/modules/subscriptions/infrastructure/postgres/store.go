// Package postgres implements the subscriptions application.Store (sqlc + pgx). WithinTx joins
// the caller's transaction when the context carries one (db.ContextWithTx).
package postgres

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/riverqueue/river"
	"github.com/riverqueue/river/rivertype"

	"github.com/lhbotero1985/booking-platform-backend/internal/modules/subscriptions/application"
	"github.com/lhbotero1985/booking-platform-backend/internal/modules/subscriptions/domain"
	"github.com/lhbotero1985/booking-platform-backend/internal/modules/subscriptions/infrastructure/sqlcgen"
	"github.com/lhbotero1985/booking-platform-backend/internal/modules/subscriptions/infrastructure/worker"
	"github.com/lhbotero1985/booking-platform-backend/internal/platform/audit"
	"github.com/lhbotero1985/booking-platform-backend/internal/platform/db"
)

// JobInserter is the subset of the River client used to enqueue the notices transactionally.
type JobInserter interface {
	InsertTx(ctx context.Context, tx pgx.Tx, args river.JobArgs, opts *river.InsertOpts) (*rivertype.JobInsertResult, error)
}

// Store implements application.Store.
type Store struct {
	pool *pgxpool.Pool
	jobs JobInserter
}

// NewStore builds the store; jobs enqueues the notices to the owners (ADR-0025).
func NewStore(pool *pgxpool.Pool, jobs JobInserter) *Store { return &Store{pool: pool, jobs: jobs} }

// WithinTx implements application.Store.
func (s *Store) WithinTx(ctx context.Context, fn func(ctx context.Context, tx application.Tx) error) error {
	return db.WithTx(ctx, s.pool, func(tx pgx.Tx) error {
		return fn(db.ContextWithTx(ctx, tx), &txStore{tx: tx, q: sqlcgen.New(tx), jobs: s.jobs})
	})
}

type txStore struct {
	tx   pgx.Tx
	q    *sqlcgen.Queries
	jobs JobInserter
}

func (t *txStore) InsertSubscription(ctx context.Context, s domain.Subscription) error {
	if err := t.q.InsertSubscription(ctx, sqlcgen.InsertSubscriptionParams{
		BusinessID: s.BusinessID, Status: string(s.Status), TrialEndsAt: s.TrialEndsAt, ExpiredAt: s.ExpiredAt,
		PlanKey: opt(s.PlanKey), TrialOwnerID: s.TrialOwnerID, OwnerID: s.OwnerID, CreatedAt: s.CreatedAt,
	}); err != nil {
		return err
	}
	return t.statusChange(ctx, s.BusinessID, "", s.MetricStatus(), s.CreatedAt)
}

// statusChange appends to the history of the metrics (ADR-0027); from "" is a creation.
func (t *txStore) statusChange(ctx context.Context, businessID uuid.UUID, from, to string, at time.Time) error {
	return t.q.InsertStatusChange(ctx, sqlcgen.InsertStatusChangeParams{
		ID: uuid.Must(uuid.NewV7()), BusinessID: businessID, FromStatus: opt(from), ToStatus: to, OccurredAt: at,
	})
}

func (t *txStore) SubscriptionByBusiness(ctx context.Context, businessID uuid.UUID, forUpdate bool) (domain.Subscription, error) {
	var r sqlcgen.SubscriptionByBusinessRow
	var err error
	if forUpdate {
		var u sqlcgen.SubscriptionByBusinessForUpdateRow
		u, err = t.q.SubscriptionByBusinessForUpdate(ctx, businessID)
		r = sqlcgen.SubscriptionByBusinessRow(u)
	} else {
		r, err = t.q.SubscriptionByBusiness(ctx, businessID)
	}
	if errors.Is(err, pgx.ErrNoRows) {
		return domain.Subscription{}, application.ErrNotFound
	}
	if err != nil {
		return domain.Subscription{}, err
	}
	return toDomain(r)
}

func (t *txStore) SubscriptionsOf(ctx context.Context, businessIDs []uuid.UUID) ([]domain.Subscription, error) {
	rows, err := t.q.SubscriptionsOf(ctx, businessIDs)
	if err != nil {
		return nil, err
	}
	out := make([]domain.Subscription, 0, len(rows))
	for _, r := range rows {
		sub, err := toDomain(sqlcgen.SubscriptionByBusinessRow(r))
		if err != nil {
			return nil, err
		}
		out = append(out, sub)
	}
	return out, nil
}

func toDomain(r sqlcgen.SubscriptionByBusinessRow) (domain.Subscription, error) {
	st, err := domain.ParseStatus(r.Status)
	if err != nil {
		return domain.Subscription{}, fmt.Errorf("subscription %s: %w", r.BusinessID, err)
	}
	sub := domain.Subscription{
		BusinessID: r.BusinessID, Status: st, TrialEndsAt: r.TrialEndsAt, ExpiredAt: r.ExpiredAt,
		TrialOwnerID: r.TrialOwnerID, PeriodStart: r.PeriodStart, PeriodEnd: r.PeriodEnd, Credit: r.CreditMinor,
		PlanKey: deref(r.PlanKey), PaymentToken: deref(r.PaymentToken), PaymentMethodLabel: deref(r.PaymentMethodLabel),
		RenewalFailures: int(r.RenewalFailures), NextChargeAt: r.NextChargeAt, TrialNoticeAt: r.TrialNoticeAt,
		DeletionNoticeAt: r.DeletionNoticeAt, CancelAtPeriodEnd: r.CancelAtPeriodEnd, CreatedAt: r.CreatedAt, UpdatedAt: r.UpdatedAt,
		OwnerID: r.OwnerID, LastMemberAccessAt: &r.LastMemberAccessAt, InactivityNoticeAt: r.InactivityNoticeAt,
		ArchivedAt: r.ArchivedAt,
	}
	if r.BillingPeriod != nil {
		if sub.Period, err = domain.ParsePeriod(*r.BillingPeriod); err != nil {
			return domain.Subscription{}, fmt.Errorf("subscription %s: %w", r.BusinessID, err)
		}
	}
	if r.PeriodAmountMinor != nil {
		sub.PeriodAmount = *r.PeriodAmountMinor
	}
	return sub, nil
}

func deref(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}

func opt(s string) *string {
	if s == "" {
		return nil
	}
	return &s
}

func (t *txStore) UpdateSubscription(ctx context.Context, s domain.Subscription) error {
	var amount *int64
	if s.Period != "" {
		amount = &s.PeriodAmount
	}
	prev, err := t.q.UpdateSubscription(ctx, sqlcgen.UpdateSubscriptionParams{
		BusinessID: s.BusinessID, Status: string(s.Status), TrialEndsAt: s.TrialEndsAt, ExpiredAt: s.ExpiredAt,
		PlanKey: opt(s.PlanKey), BillingPeriod: opt(string(s.Period)), PeriodStart: s.PeriodStart, PeriodEnd: s.PeriodEnd,
		PeriodAmountMinor: amount, CreditMinor: s.Credit, PaymentToken: opt(s.PaymentToken),
		PaymentMethodLabel: opt(s.PaymentMethodLabel), RenewalFailures: int32(s.RenewalFailures), //nolint:gosec // 0..10 (CHECK)
		NextChargeAt: s.NextChargeAt, TrialNoticeAt: s.TrialNoticeAt, DeletionNoticeAt: s.DeletionNoticeAt,
		CancelAtPeriodEnd: s.CancelAtPeriodEnd, UpdatedAt: s.UpdatedAt,
	})
	switch {
	case errors.Is(err, pgx.ErrNoRows): // no such subscription: nothing changed
		return nil
	case err != nil:
		return err
	}
	// The history records Booka Gratis as FREE (phase PG): ACTIVE on it is not a paid plan.
	from := domain.MetricStatusOf(domain.Status(prev.PreviousStatus), deref(prev.PreviousPlanKey))
	if from == s.MetricStatus() {
		return nil
	}
	return t.statusChange(ctx, s.BusinessID, from, s.MetricStatus(), s.UpdatedAt)
}

func (t *txStore) LockOwnerTrial(ctx context.Context, ownerID uuid.UUID) error {
	return t.q.LockOwnerTrial(ctx, ownerID)
}

func (t *txStore) OwnerHadTrial(ctx context.Context, ownerID uuid.UUID) (bool, error) {
	return t.q.OwnerHadTrial(ctx, &ownerID)
}

func (t *txStore) OwnerHasPendingPayment(ctx context.Context, ownerID uuid.UUID) (bool, error) {
	return t.q.OwnerHasPendingPayment(ctx, &ownerID)
}

func (t *txStore) Plans(ctx context.Context, onlyActive bool) ([]domain.Plan, error) {
	rows, err := t.q.ListPlans(ctx, onlyActive)
	if err != nil {
		return nil, err
	}
	out := make([]domain.Plan, 0, len(rows))
	for _, r := range rows {
		out = append(out, toPlan(r))
	}
	return out, nil
}

func (t *txStore) PlanByKey(ctx context.Context, key string, forUpdate bool) (domain.Plan, error) {
	var r sqlcgen.Plan
	var err error
	if forUpdate {
		r, err = t.q.PlanByKeyForUpdate(ctx, key)
	} else {
		r, err = t.q.PlanByKey(ctx, key)
	}
	if errors.Is(err, pgx.ErrNoRows) {
		return domain.Plan{}, application.ErrPlanNotFound
	}
	if err != nil {
		return domain.Plan{}, err
	}
	return toPlan(r), nil
}

func (t *txStore) UpdatePlan(ctx context.Context, p domain.Plan) error {
	var limit *int32
	if p.MaxProfessionals != nil {
		n := int32(*p.MaxProfessionals) //nolint:gosec // bounded by domain.MaxPlanProfessionals
		limit = &n
	}
	var appts *int32
	if p.MonthlyAppointments != nil {
		n := int32(*p.MonthlyAppointments) //nolint:gosec // bounded by domain.MaxMonthlyAppointments
		appts = &n
	}
	err := t.q.UpdatePlan(ctx, sqlcgen.UpdatePlanParams{
		Key: p.Key, Name: p.Name, MaxProfessionals: limit, MonthlyPriceMinor: p.MonthlyPrice,
		AnnualPriceMinor: p.AnnualPrice, SortOrder: int32(p.SortOrder), Active: p.Active, UpdatedAt: p.UpdatedAt, //nolint:gosec // 0..1000
		MonthlyAppointments: appts, WhatsappMessages: int32(p.WhatsAppMessages), //nolint:gosec // bounded by domain.MaxWhatsAppMessages
		AssistantMessages: int32(p.AssistantMessages), PoweredByBooka: p.PoweredByBooka, //nolint:gosec // bounded by domain.MaxAssistantMessages
	})
	if db.IsUniqueViolation(err) {
		return application.ErrPlanNameTaken
	}
	return err
}

func toPlan(r sqlcgen.Plan) domain.Plan {
	p := domain.Plan{
		Key: r.Key, Name: r.Name, MonthlyPrice: r.MonthlyPriceMinor, AnnualPrice: r.AnnualPriceMinor,
		Currency: r.Currency, SortOrder: int(r.SortOrder), Active: r.Active, CreatedAt: r.CreatedAt, UpdatedAt: r.UpdatedAt,
		WhatsAppMessages: int(r.WhatsappMessages), AssistantMessages: int(r.AssistantMessages),
		PoweredByBooka: r.PoweredByBooka,
	}
	if r.MaxProfessionals != nil {
		n := int(*r.MaxProfessionals)
		p.MaxProfessionals = &n
	}
	if r.MonthlyAppointments != nil {
		n := int(*r.MonthlyAppointments)
		p.MonthlyAppointments = &n
	}
	return p
}

func (t *txStore) ExpireDueTrials(ctx context.Context, now time.Time, limit int) ([]uuid.UUID, error) {
	ids, err := t.q.ExpireDueTrials(ctx, sqlcgen.ExpireDueTrialsParams{Now: now, MaxRows: int32(limit)}) //nolint:gosec // small constant
	if err != nil {
		return nil, err
	}
	for _, id := range ids {
		if err := t.statusChange(ctx, id, string(domain.StatusTrialing), domain.MetricFree, now); err != nil {
			return nil, err
		}
	}
	return ids, nil
}

func (t *txStore) LegacyEndedSubscriptions(ctx context.Context) ([]uuid.UUID, error) {
	return t.q.LegacyEndedSubscriptions(ctx)
}

func (t *txStore) InactivityNoticesDue(ctx context.Context, before time.Time, limit int) ([]uuid.UUID, error) {
	return t.q.InactivityNoticesDue(ctx, sqlcgen.InactivityNoticesDueParams{Before: before, MaxRows: int32(limit)}) //nolint:gosec // small constant
}

func (t *txStore) MarkInactivityNotice(ctx context.Context, businessID uuid.UUID, at, before time.Time) (time.Time, bool, error) {
	last, err := t.q.MarkInactivityNotice(ctx, sqlcgen.MarkInactivityNoticeParams{At: at, BusinessID: businessID, Before: before})
	if errors.Is(err, pgx.ErrNoRows) {
		return time.Time{}, false, nil
	}
	return last, err == nil, err
}

func (t *txStore) ArchivesDue(ctx context.Context, before, noticedBefore time.Time, limit int) ([]uuid.UUID, error) {
	return t.q.ArchivesDue(ctx, sqlcgen.ArchivesDueParams{NoticedBefore: noticedBefore, Before: before, MaxRows: int32(limit)}) //nolint:gosec // small constant
}

func (t *txStore) ArchiveInactive(ctx context.Context, businessID uuid.UUID, at, before, noticedBefore time.Time) (bool, error) {
	n, err := t.q.ArchiveInactive(ctx, sqlcgen.ArchiveInactiveParams{At: at, BusinessID: businessID, NoticedBefore: noticedBefore, Before: before})
	return n == 1, err
}

func (t *txStore) TouchMemberAccess(ctx context.Context, businessIDs []uuid.UUID, at, staleBefore time.Time) ([]uuid.UUID, error) {
	rows, err := t.q.TouchMemberAccess(ctx, sqlcgen.TouchMemberAccessParams{At: at, BusinessIds: businessIDs, StaleBefore: staleBefore})
	if err != nil {
		return nil, err
	}
	var unarchived []uuid.UUID
	for _, r := range rows {
		if r.WasArchived {
			unarchived = append(unarchived, r.BusinessID)
		}
	}
	return unarchived, nil
}

func (t *txStore) AppendAudit(ctx context.Context, e *audit.Entry) error {
	return audit.Append(ctx, t.tx, e)
}

func (t *txStore) InsertPayment(ctx context.Context, p domain.Payment) error {
	err := t.q.InsertPayment(ctx, sqlcgen.InsertPaymentParams{
		ID: p.ID, BusinessID: p.BusinessID, Reference: p.Reference, Kind: string(p.Kind), PlanKey: p.PlanKey,
		BillingPeriod: string(p.Period), PriceMinor: p.Price, CreditAppliedMinor: p.CreditApplied, AmountMinor: p.Amount,
		Currency: p.Currency, Status: string(p.Status), Gateway: p.Gateway, GatewayTransaction: opt(p.GatewayTransaction),
		CheckoutUrl: opt(p.CheckoutURL), PaymentMethodLabel: opt(p.MethodLabel), CreatedBy: p.CreatedBy,
		CreatedAt: p.CreatedAt, UpdatedAt: p.UpdatedAt, DecidedAt: p.DecidedAt,
	})
	if err != nil {
		return err
	}
	return t.ledger(ctx, p)
}

// ledger records a decided payment in the history of the metrics (ADR-0027): once, without the
// reference, the card or who paid.
func (t *txStore) ledger(ctx context.Context, p domain.Payment) error {
	if p.Status == domain.PaymentPending || p.DecidedAt == nil {
		return nil
	}
	return t.q.InsertLedgerEntry(ctx, sqlcgen.InsertLedgerEntryParams{
		PaymentID: p.ID, BusinessID: p.BusinessID, Kind: string(p.Kind), PlanKey: p.PlanKey, BillingPeriod: string(p.Period),
		PriceMinor: p.Price, CreditAppliedMinor: p.CreditApplied, AmountMinor: p.Amount, Currency: p.Currency,
		Status: string(p.Status), DecidedAt: *p.DecidedAt,
	})
}

func (t *txStore) UpdatePayment(ctx context.Context, p domain.Payment) error {
	err := t.q.UpdatePayment(ctx, sqlcgen.UpdatePaymentParams{
		ID: p.ID, Status: string(p.Status), GatewayTransaction: opt(p.GatewayTransaction), CheckoutUrl: opt(p.CheckoutURL),
		PaymentMethodLabel: opt(p.MethodLabel), UpdatedAt: p.UpdatedAt, DecidedAt: p.DecidedAt,
	})
	if db.IsUniqueViolation(err) {
		return application.ErrDuplicateTransaction
	}
	if err != nil {
		return err
	}
	return t.ledger(ctx, p)
}

func (t *txStore) PaymentByReference(ctx context.Context, reference string, forUpdate bool) (domain.Payment, error) {
	var r sqlcgen.Payment
	var err error
	if forUpdate {
		r, err = t.q.PaymentByReferenceForUpdate(ctx, reference)
	} else {
		r, err = t.q.PaymentByReference(ctx, reference)
	}
	return toPayment(r, err)
}

func (t *txStore) PaymentOfBusiness(ctx context.Context, businessID, id uuid.UUID) (domain.Payment, error) {
	r, err := t.q.PaymentOfBusiness(ctx, sqlcgen.PaymentOfBusinessParams{BusinessID: businessID, ID: id})
	return toPayment(r, err)
}

func (t *txStore) PaymentsOfBusiness(ctx context.Context, businessID uuid.UUID, limit int) ([]domain.Payment, error) {
	rows, err := t.q.PaymentsOfBusiness(ctx, sqlcgen.PaymentsOfBusinessParams{BusinessID: businessID, Limit: int32(limit)}) //nolint:gosec // bounded by the service
	if err != nil {
		return nil, err
	}
	out := make([]domain.Payment, 0, len(rows))
	for _, r := range rows {
		p, err := toPayment(r, nil)
		if err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	return out, nil
}

func (t *txStore) RecordPaymentEvent(ctx context.Context, gateway, eventID, reference, status string, at time.Time) (bool, error) {
	n, err := t.q.InsertPaymentEvent(ctx, sqlcgen.InsertPaymentEventParams{
		Gateway: gateway, EventID: eventID, Reference: reference, Status: status, ReceivedAt: at,
	})
	return n == 1, err
}

func (t *txStore) PendingPayments(ctx context.Context, gateway string, from, to time.Time, limit int) ([]string, error) {
	return t.q.PendingGatewayPayments(ctx, sqlcgen.PendingGatewayPaymentsParams{
		Gateway: gateway, CreatedFrom: from, CreatedTo: to, MaxRows: int32(limit), //nolint:gosec // bounded by the service
	})
}

func toPayment(r sqlcgen.Payment, err error) (domain.Payment, error) {
	if errors.Is(err, pgx.ErrNoRows) {
		return domain.Payment{}, application.ErrPaymentNotFound
	}
	if err != nil {
		return domain.Payment{}, err
	}
	st, err := domain.ParsePaymentStatus(r.Status)
	if err != nil {
		return domain.Payment{}, err
	}
	period, err := domain.ParsePeriod(r.BillingPeriod)
	if err != nil {
		return domain.Payment{}, err
	}
	return domain.Payment{
		ID: r.ID, BusinessID: r.BusinessID, Reference: r.Reference, Kind: domain.PaymentKind(r.Kind), PlanKey: r.PlanKey,
		Period: period, Price: r.PriceMinor, CreditApplied: r.CreditAppliedMinor, Amount: r.AmountMinor, Currency: r.Currency,
		Status: st, Gateway: r.Gateway, GatewayTransaction: deref(r.GatewayTransaction), CheckoutURL: deref(r.CheckoutUrl),
		MethodLabel: deref(r.PaymentMethodLabel), CreatedBy: r.CreatedBy, CreatedAt: r.CreatedAt, UpdatedAt: r.UpdatedAt,
		DecidedAt: r.DecidedAt,
	}, nil
}

func (t *txStore) DueRenewals(ctx context.Context, now time.Time, limit int) ([]uuid.UUID, error) {
	return t.q.DueRenewals(ctx, sqlcgen.DueRenewalsParams{Now: now, MaxRows: int32(limit)}) //nolint:gosec // small constant
}

func (t *txStore) TrialsEndingBy(ctx context.Context, until time.Time, limit int) ([]uuid.UUID, error) {
	return t.q.TrialsEndingBy(ctx, sqlcgen.TrialsEndingByParams{Until: until, MaxRows: int32(limit)}) //nolint:gosec // small constant
}

func (t *txStore) DeletionNoticesDue(ctx context.Context, since time.Time, limit int) ([]uuid.UUID, error) {
	return t.q.DeletionNoticesDue(ctx, sqlcgen.DeletionNoticesDueParams{Since: since, MaxRows: int32(limit)}) //nolint:gosec // small constant
}

func (t *txStore) PurgesDue(ctx context.Context, cutoff time.Time, limit int) ([]uuid.UUID, error) {
	return t.q.PurgesDue(ctx, sqlcgen.PurgesDueParams{Cutoff: cutoff, MaxRows: int32(limit)}) //nolint:gosec // small constant
}

// EnqueueNotice enqueues the email to the owners in this transaction: it is sent only if the
// change that caused it commits.
func (t *txStore) EnqueueNotice(ctx context.Context, n application.Notice) error {
	if t.jobs == nil {
		return errors.New("subscriptions: no job inserter for the notices")
	}
	_, err := t.jobs.InsertTx(ctx, t.tx, worker.SendNoticeArgs{BusinessID: n.BusinessID, Notice: n.Kind, Date: n.Date}, nil)
	return err
}
