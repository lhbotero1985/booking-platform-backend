// Package subtest provides an in-memory store for the subscriptions use cases.
package subtest

import (
	"context"
	"maps"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"

	"github.com/lhbotero1985/booking-platform-backend/internal/modules/subscriptions/application"
	"github.com/lhbotero1985/booking-platform-backend/internal/modules/subscriptions/domain"
	"github.com/lhbotero1985/booking-platform-backend/internal/platform/audit"
	"github.com/lhbotero1985/booking-platform-backend/internal/platform/period"
)

// Store is an in-memory application.Store: changes commit only when fn succeeds.
type Store struct {
	mu       sync.Mutex
	subs     map[uuid.UUID]domain.Subscription
	plans    map[string]domain.Plan
	payments map[string]domain.Payment // by reference
	events   map[string]bool
	Audit    []audit.Entry
	Notices  []application.Notice
	// Metrics are the canned rows of the aggregates (their SQL is tested on PostgreSQL);
	// Purges the deletions recorded in the history.
	Metrics Metrics
	Purges  []application.StatusChangeRow
	// Acquisitions are the channels recorded per business; Spend the spend entries (task M3).
	Acquisitions map[uuid.UUID]string
	spend        map[string]domain.Spend // by month, channel and currency
	clinical     map[uuid.UUID]domain.ClinicalProduct
}

// Metrics are the rows the metrics queries return.
type Metrics struct {
	Ledger  []application.LedgerRow
	ByPlan  []application.PlanRevenueRow
	Changes []application.StatusChangeRow
	Firsts  []application.CountRow
	Cohorts []application.CohortRow
	Paying  int
	// Task M3: registrations and first payments per channel, and the history of the MRR series.
	Registrations   []application.ChannelCountRow
	FirstsByChannel []application.ChannelCountRow
	Paid            []application.PaidRow
	StatusAt        []application.StatusAtRow
}

// NewStore returns a store with the plans of migrations 00032 and 00066 and no subscriptions.
func NewStore() *Store {
	one, five, fifty := 1, 5, 50
	t0 := time.Date(2026, 11, 28, 0, 0, 0, 0, time.UTC)
	plans := map[string]domain.Plan{}
	for _, p := range []domain.Plan{
		{Key: "gratis", Name: "Booka Gratis", MaxProfessionals: &one, MonthlyAppointments: &fifty, PoweredByBooka: true},
		{Key: "solo", Name: "Booka Solo", MaxProfessionals: &one, MonthlyPrice: 2990000, AnnualPrice: 28704000, SortOrder: 10,
			WhatsAppMessages: 500, AssistantMessages: 250},
		{Key: "pro", Name: "Booka Pro", MaxProfessionals: &five, MonthlyPrice: 5990000, AnnualPrice: 57504000, SortOrder: 20,
			WhatsAppMessages: 1200, AssistantMessages: 400},
		{Key: "premium", Name: "Booka Premium", MonthlyPrice: 8990000, AnnualPrice: 86208000, SortOrder: 30,
			WhatsAppMessages: 2000, AssistantMessages: 550},
	} {
		p.Currency, p.Active, p.CreatedAt, p.UpdatedAt = "COP", true, t0, t0
		plans[p.Key] = p
	}
	return &Store{subs: map[uuid.UUID]domain.Subscription{}, plans: plans, payments: map[string]domain.Payment{}, events: map[string]bool{},
		Acquisitions: map[uuid.UUID]string{}, spend: map[string]domain.Spend{}, clinical: map[uuid.UUID]domain.ClinicalProduct{}}
}

// Get returns the stored subscription of a business (test helper).
func (s *Store) Get(businessID uuid.UUID) (domain.Subscription, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	sub, ok := s.subs[businessID]
	return sub, ok
}

// AuditActions lists the audited actions in order.
func (s *Store) AuditActions() []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make([]string, len(s.Audit))
	for i, e := range s.Audit {
		out[i] = e.Action
	}
	return out
}

// WithinTx implements application.Store.
func (s *Store) WithinTx(ctx context.Context, fn func(context.Context, application.Tx) error) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	t := &tx{subs: maps.Clone(s.subs), plans: maps.Clone(s.plans), payments: maps.Clone(s.payments), events: maps.Clone(s.events), metrics: s.Metrics,
		acquisitions: maps.Clone(s.Acquisitions), spend: maps.Clone(s.spend), clinical: maps.Clone(s.clinical)}
	if err := fn(ctx, t); err != nil {
		return err
	}
	s.subs, s.plans, s.payments, s.events = t.subs, t.plans, t.payments, t.events
	s.Acquisitions, s.spend, s.clinical = t.acquisitions, t.spend, t.clinical
	s.Notices = append(s.Notices, t.notices...)
	s.Audit = append(s.Audit, t.audit...)
	s.Purges = append(s.Purges, t.purges...)
	return nil
}

type tx struct {
	acquisitions map[uuid.UUID]string
	spend        map[string]domain.Spend
	subs         map[uuid.UUID]domain.Subscription
	plans        map[string]domain.Plan
	payments     map[string]domain.Payment
	events       map[string]bool
	audit        []audit.Entry
	notices      []application.Notice
	metrics      Metrics
	purges       []application.StatusChangeRow
	clinical     map[uuid.UUID]domain.ClinicalProduct
}

func (t *tx) AllSubscriptions(context.Context) ([]domain.Subscription, error) {
	out := make([]domain.Subscription, 0, len(t.subs))
	for _, s := range t.subs {
		out = append(out, s)
	}
	return out, nil
}

func (t *tx) LedgerByPeriod(context.Context, period.Range) ([]application.LedgerRow, error) {
	return t.metrics.Ledger, nil
}

func (t *tx) RevenueByPlan(context.Context, period.Range) ([]application.PlanRevenueRow, error) {
	return t.metrics.ByPlan, nil
}

func (t *tx) StatusChangesByPeriod(context.Context, period.Range) ([]application.StatusChangeRow, error) {
	return t.metrics.Changes, nil
}

func (t *tx) FirstPaymentsByPeriod(context.Context, period.Range) ([]application.CountRow, error) {
	return t.metrics.Firsts, nil
}

func (t *tx) TrialCohortsByPeriod(context.Context, period.Range) ([]application.CohortRow, error) {
	return t.metrics.Cohorts, nil
}

func (t *tx) PayingAt(context.Context, time.Time) (int, error) { return t.metrics.Paying, nil }

func (t *tx) RecordPurge(_ context.Context, businessID uuid.UUID, from domain.Status, _ time.Time) error {
	t.purges = append(t.purges, application.StatusChangeRow{Period: businessID.String(), From: string(from), To: application.StatusPurged, Changes: 1})
	return nil
}

// Purge removes a subscription (what the purge of a business does to it).
func (s *Store) Purge(businessID uuid.UUID) {
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.subs, businessID)
}

func (t *tx) EnqueueNotice(_ context.Context, n application.Notice) error {
	t.notices = append(t.notices, n)
	return nil
}

func (t *tx) ids(match func(domain.Subscription) bool, order func(domain.Subscription) time.Time, limit int) []uuid.UUID {
	var subs []domain.Subscription
	for _, s := range t.subs {
		if match(s) {
			subs = append(subs, s)
		}
	}
	sort.Slice(subs, func(i, j int) bool { return order(subs[i]).Before(order(subs[j])) })
	out := make([]uuid.UUID, 0, len(subs))
	for i, s := range subs {
		if i == limit {
			break
		}
		out = append(out, s.BusinessID)
	}
	return out
}

func (t *tx) DueRenewals(_ context.Context, now time.Time, limit int) ([]uuid.UUID, error) {
	return t.ids(func(s domain.Subscription) bool { return s.RenewalDue(now) },
		func(s domain.Subscription) time.Time { return *s.PeriodEnd }, limit), nil
}

func (t *tx) TrialsEndingBy(_ context.Context, until time.Time, limit int) ([]uuid.UUID, error) {
	return t.ids(func(s domain.Subscription) bool {
		return s.Status == domain.StatusTrialing && s.TrialNoticeAt == nil && s.TrialEndsAt != nil && !s.TrialEndsAt.After(until)
	}, func(s domain.Subscription) time.Time { return *s.TrialEndsAt }, limit), nil
}

func (t *tx) DeletionNoticesDue(_ context.Context, since time.Time, limit int) ([]uuid.UUID, error) {
	return t.ids(func(s domain.Subscription) bool {
		return !t.hasClinical(s.BusinessID) && s.DeletionNoticeAt == nil && ((s.Status == domain.StatusExpired && s.ExpiredAt != nil && !s.ExpiredAt.After(since)) ||
			(s.Status == domain.StatusPendingPayment && !s.CreatedAt.After(since)))
	}, func(s domain.Subscription) time.Time { return s.CreatedAt }, limit), nil
}

func (t *tx) PurgesDue(_ context.Context, cutoff time.Time, limit int) ([]uuid.UUID, error) {
	return t.ids(func(s domain.Subscription) bool {
		return !t.hasClinical(s.BusinessID) && ((s.Status == domain.StatusExpired && s.ExpiredAt != nil && !s.ExpiredAt.After(cutoff)) ||
			(s.Status == domain.StatusPendingPayment && !s.CreatedAt.After(cutoff)))
	}, func(s domain.Subscription) time.Time { return s.CreatedAt }, limit), nil
}

// Payment returns a stored payment by reference (test helper).
func (s *Store) Payment(reference string) (domain.Payment, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	p, ok := s.payments[reference]
	return p, ok
}

func (t *tx) InsertPayment(_ context.Context, p domain.Payment) error {
	t.payments[p.Reference] = p
	return nil
}

func (t *tx) UpdatePayment(_ context.Context, p domain.Payment) error {
	for _, o := range t.payments {
		if o.ID != p.ID && p.GatewayTransaction != "" && o.Gateway == p.Gateway && o.GatewayTransaction == p.GatewayTransaction {
			return application.ErrDuplicateTransaction
		}
	}
	t.payments[p.Reference] = p
	return nil
}

func (t *tx) PaymentByReference(_ context.Context, reference string, _ bool) (domain.Payment, error) {
	p, ok := t.payments[reference]
	if !ok {
		return domain.Payment{}, application.ErrPaymentNotFound
	}
	return p, nil
}

func (t *tx) PaymentOfBusiness(_ context.Context, businessID, id uuid.UUID) (domain.Payment, error) {
	for _, p := range t.payments {
		if p.ID == id && p.BusinessID == businessID {
			return p, nil
		}
	}
	return domain.Payment{}, application.ErrPaymentNotFound
}

func (t *tx) PaymentsOfBusiness(_ context.Context, businessID uuid.UUID, limit int) ([]domain.Payment, error) {
	var out []domain.Payment
	for _, p := range t.payments {
		if p.BusinessID == businessID {
			out = append(out, p)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID.String() > out[j].ID.String() })
	if len(out) > limit {
		out = out[:limit]
	}
	return out, nil
}

func (t *tx) RecordPaymentEvent(_ context.Context, gateway, eventID, _, _ string, _ time.Time) (bool, error) {
	k := gateway + "/" + eventID
	if t.events[k] {
		return false, nil
	}
	t.events[k] = true
	return true, nil
}

func (t *tx) PendingPayments(_ context.Context, gateway string, from, to time.Time, limit int) ([]string, error) {
	var ps []domain.Payment
	for _, p := range t.payments {
		if p.Status == domain.PaymentPending && p.Gateway == gateway && !p.CreatedAt.Before(from) && !p.CreatedAt.After(to) {
			ps = append(ps, p)
		}
	}
	sort.Slice(ps, func(i, j int) bool { return ps[i].CreatedAt.Before(ps[j].CreatedAt) })
	out := make([]string, 0, len(ps))
	for _, p := range ps {
		if len(out) == limit {
			break
		}
		out = append(out, p.Reference)
	}
	return out, nil
}

func (t *tx) LockOwnerTrial(context.Context, uuid.UUID) error { return nil }

func (t *tx) OwnerHasPendingPayment(_ context.Context, ownerID uuid.UUID) (bool, error) {
	for _, s := range t.subs {
		if s.OwnerID != nil && *s.OwnerID == ownerID && (s.Status == domain.StatusPendingPayment || (s.OnFree() && s.TrialOwnerID == nil)) {
			return true, nil
		}
	}
	return false, nil
}

func (t *tx) OwnerHadTrial(_ context.Context, ownerID uuid.UUID) (bool, error) {
	for _, s := range t.subs {
		if s.TrialOwnerID != nil && *s.TrialOwnerID == ownerID {
			return true, nil
		}
	}
	return false, nil
}

func (t *tx) Plans(_ context.Context, onlyActive bool) ([]domain.Plan, error) {
	var out []domain.Plan
	for _, p := range t.plans {
		if p.Active || !onlyActive {
			out = append(out, p)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].SortOrder < out[j].SortOrder })
	return out, nil
}

func (t *tx) PlanByKey(_ context.Context, key string, _ bool) (domain.Plan, error) {
	p, ok := t.plans[key]
	if !ok {
		return domain.Plan{}, application.ErrPlanNotFound
	}
	return p, nil
}

func (t *tx) UpdatePlan(_ context.Context, p domain.Plan) error {
	for k, o := range t.plans {
		if k != p.Key && strings.EqualFold(o.Name, p.Name) {
			return application.ErrPlanNameTaken
		}
	}
	t.plans[p.Key] = p
	return nil
}

func (t *tx) InsertSubscription(_ context.Context, s domain.Subscription) error {
	if s.LastMemberAccessAt == nil { // as the column: the opening counts as an access
		at := s.CreatedAt
		s.LastMemberAccessAt = &at
	}
	t.subs[s.BusinessID] = s
	return nil
}

// freeIdle tells whether s is on Booka Gratis, not archived, without a member access since before.
func freeIdle(s domain.Subscription, before time.Time) bool {
	return s.OnFree() && s.ArchivedAt == nil && s.LastMemberAccessAt != nil && !s.LastMemberAccessAt.After(before)
}

// InactivityNoticesDue implements application.Tx (phase PG).
func (t *tx) InactivityNoticesDue(_ context.Context, before time.Time, limit int) ([]uuid.UUID, error) {
	var ids []uuid.UUID
	for _, s := range t.subs {
		if freeIdle(s, before) && s.InactivityNoticeAt == nil && len(ids) < limit {
			ids = append(ids, s.BusinessID)
		}
	}
	return ids, nil
}

// MarkInactivityNotice implements application.Tx (phase PG).
func (t *tx) MarkInactivityNotice(_ context.Context, id uuid.UUID, at, before time.Time) (time.Time, bool, error) {
	s, ok := t.subs[id]
	if !ok || !freeIdle(s, before) || s.InactivityNoticeAt != nil {
		return time.Time{}, false, nil
	}
	s.InactivityNoticeAt = &at
	t.subs[id] = s
	return *s.LastMemberAccessAt, true, nil
}

// ArchivesDue implements application.Tx (phase PG).
func (t *tx) ArchivesDue(_ context.Context, before, noticedBefore time.Time, limit int) ([]uuid.UUID, error) {
	var ids []uuid.UUID
	for _, s := range t.subs {
		if freeIdle(s, before) && s.InactivityNoticeAt != nil && !s.InactivityNoticeAt.After(noticedBefore) && len(ids) < limit {
			ids = append(ids, s.BusinessID)
		}
	}
	return ids, nil
}

// ArchiveInactive implements application.Tx (phase PG).
func (t *tx) ArchiveInactive(_ context.Context, id uuid.UUID, at, before, noticedBefore time.Time) (bool, error) {
	s, ok := t.subs[id]
	if !ok || !freeIdle(s, before) || s.InactivityNoticeAt == nil || s.InactivityNoticeAt.After(noticedBefore) {
		return false, nil
	}
	s.ArchivedAt = &at
	t.subs[id] = s
	return true, nil
}

// TouchMemberAccess implements application.Tx (phase PG).
func (t *tx) TouchMemberAccess(_ context.Context, ids []uuid.UUID, at, staleBefore time.Time) ([]uuid.UUID, error) {
	var back []uuid.UUID
	for _, id := range ids {
		s, ok := t.subs[id]
		if !ok {
			continue
		}
		stale := s.LastMemberAccessAt == nil || s.LastMemberAccessAt.Before(staleBefore)
		if !stale && s.InactivityNoticeAt == nil && s.ArchivedAt == nil {
			continue
		}
		if s.ArchivedAt != nil {
			back = append(back, id)
		}
		s.LastMemberAccessAt, s.InactivityNoticeAt, s.ArchivedAt = &at, nil, nil
		t.subs[id] = s
	}
	return back, nil
}

func (t *tx) SubscriptionByBusiness(_ context.Context, id uuid.UUID, _ bool) (domain.Subscription, error) {
	s, ok := t.subs[id]
	if !ok {
		return domain.Subscription{}, application.ErrNotFound
	}
	return s, nil
}

func (t *tx) SubscriptionsOf(_ context.Context, ids []uuid.UUID) ([]domain.Subscription, error) {
	var out []domain.Subscription
	for _, id := range ids {
		if s, ok := t.subs[id]; ok {
			out = append(out, s)
		}
	}
	return out, nil
}

// Set stores a subscription directly (test helper).
func (s *Store) Set(sub domain.Subscription) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.subs[sub.BusinessID] = sub
}

func (t *tx) UpdateSubscription(_ context.Context, s domain.Subscription) error {
	t.subs[s.BusinessID] = s
	return nil
}

func (t *tx) ExpireDueTrials(_ context.Context, now time.Time, limit int) ([]uuid.UUID, error) {
	var due []domain.Subscription
	for _, s := range t.subs {
		if s.Status == domain.StatusTrialing && !s.TrialEndsAt.After(now) {
			due = append(due, s)
		}
	}
	sort.Slice(due, func(i, j int) bool { return due[i].TrialEndsAt.Before(*due[j].TrialEndsAt) })
	if len(due) > limit {
		due = due[:limit]
	}
	ids := make([]uuid.UUID, 0, len(due))
	for _, s := range due {
		s.DowngradeToFree(now) // phase PG
		t.subs[s.BusinessID] = s
		ids = append(ids, s.BusinessID)
	}
	return ids, nil
}

// LegacyEndedSubscriptions implements application.Tx (phase PG).
func (t *tx) LegacyEndedSubscriptions(context.Context) ([]uuid.UUID, error) {
	var ids []uuid.UUID
	for _, s := range t.subs {
		if s.Status == domain.StatusExpired || s.Status == domain.StatusPendingPayment {
			ids = append(ids, s.BusinessID)
		}
	}
	sort.Slice(ids, func(i, j int) bool { return ids[i].String() < ids[j].String() })
	return ids, nil
}

func (t *tx) AppendAudit(_ context.Context, e *audit.Entry) error {
	t.audit = append(t.audit, *e)
	return nil
}

// ---------------------------------------------------------------------------------------------
// Task M3: acquisition and the MRR series

func (t *tx) InsertAcquisition(_ context.Context, businessID uuid.UUID, channel string, _ time.Time) error {
	if _, ok := t.acquisitions[businessID]; !ok {
		t.acquisitions[businessID] = channel
	}
	return nil
}

func spendKey(s domain.Spend) string { return s.MonthLabel() + "/" + s.Channel + "/" + s.Currency }

func (t *tx) UpsertSpend(_ context.Context, s domain.Spend) (domain.Spend, error) {
	if prev, ok := t.spend[spendKey(s)]; ok {
		s.ID, s.CreatedAt = prev.ID, prev.CreatedAt
	}
	t.spend[spendKey(s)] = s
	return s, nil
}

func (t *tx) DeleteSpend(_ context.Context, id uuid.UUID) (bool, error) {
	for k, s := range t.spend {
		if s.ID == id {
			delete(t.spend, k)
			return true, nil
		}
	}
	return false, nil
}

func (t *tx) SpendBetween(_ context.Context, from, to time.Time) ([]domain.Spend, error) {
	out := []domain.Spend{}
	for _, s := range t.spend {
		if !s.Month.Before(from) && !s.Month.After(to) {
			out = append(out, s)
		}
	}
	sort.Slice(out, func(i, j int) bool { return spendKey(out[i]) < spendKey(out[j]) })
	return out, nil
}

func (t *tx) NewBusinessesByChannel(context.Context, period.Range) ([]application.ChannelCountRow, error) {
	return t.metrics.Registrations, nil
}

func (t *tx) FirstPaymentsByChannel(context.Context, period.Range) ([]application.ChannelCountRow, error) {
	return t.metrics.FirstsByChannel, nil
}

func (t *tx) ApprovedLedgerBefore(_ context.Context, end time.Time) ([]application.PaidRow, error) {
	var out []application.PaidRow
	for _, p := range t.metrics.Paid {
		if p.DecidedAt.Before(end) {
			out = append(out, p)
		}
	}
	return out, nil
}

func (t *tx) StatusChangesBefore(_ context.Context, end time.Time) ([]application.StatusAtRow, error) {
	var out []application.StatusAtRow
	for _, c := range t.metrics.StatusAt {
		if c.At.Before(end) {
			out = append(out, c)
		}
	}
	return out, nil
}

// Booka Clínica (C1.5).

func (t *tx) hasClinical(id uuid.UUID) bool { _, ok := t.clinical[id]; return ok }

// Clinical returns the stored Booka Clínica product of a business (test helper).
func (s *Store) Clinical(businessID uuid.UUID) (domain.ClinicalProduct, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	c, ok := s.clinical[businessID]
	return c, ok
}

func (t *tx) ClinicalProduct(_ context.Context, id uuid.UUID, _ bool) (domain.ClinicalProduct, error) {
	c, ok := t.clinical[id]
	if !ok {
		return domain.ClinicalProduct{}, application.ErrNotFound
	}
	return c, nil
}

func (t *tx) SaveClinicalProduct(_ context.Context, c domain.ClinicalProduct) error {
	t.clinical[c.BusinessID] = c
	return nil
}

func (t *tx) MarkClinicalIncluded(_ context.Context, id uuid.UUID, now time.Time) (bool, error) {
	c, ok := t.clinical[id]
	if ok && c.Included {
		return false, nil
	}
	if !ok {
		c = domain.ClinicalProduct{BusinessID: id, Since: now, CreatedAt: now}
	}
	c.Included, c.UpdatedAt = true, now
	t.clinical[id] = c
	return true, nil
}

func (t *tx) ClinicalBusinessesAmong(_ context.Context, ids []uuid.UUID) (map[uuid.UUID]bool, error) {
	out := map[uuid.UUID]bool{}
	for _, id := range ids {
		if t.hasClinical(id) {
			out[id] = true
		}
	}
	return out, nil
}
