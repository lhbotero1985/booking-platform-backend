// Package subtest provides an in-memory store for the subscriptions use cases.
package subtest

import (
	"context"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"

	"github.com/lhbotero1985/booking-platform-backend/internal/modules/subscriptions/application"
	"github.com/lhbotero1985/booking-platform-backend/internal/modules/subscriptions/domain"
	"github.com/lhbotero1985/booking-platform-backend/internal/platform/audit"
)

// Store is an in-memory application.Store: changes commit only when fn succeeds.
type Store struct {
	mu    sync.Mutex
	subs  map[uuid.UUID]domain.Subscription
	plans map[string]domain.Plan
	Audit []audit.Entry
}

// NewStore returns a store with the initial plans of migration 00032 and no subscriptions.
func NewStore() *Store {
	one, five := 1, 5
	t0 := time.Date(2026, 11, 28, 0, 0, 0, 0, time.UTC)
	plans := map[string]domain.Plan{}
	for _, p := range []domain.Plan{
		{Key: "solo", Name: "Booka Solo", MaxProfessionals: &one, MonthlyPrice: 2990000, AnnualPrice: 28704000, SortOrder: 10},
		{Key: "pro", Name: "Booka Pro", MaxProfessionals: &five, MonthlyPrice: 5990000, AnnualPrice: 57504000, SortOrder: 20},
		{Key: "premium", Name: "Booka Premium", MonthlyPrice: 8990000, AnnualPrice: 86208000, SortOrder: 30},
	} {
		p.Currency, p.Active, p.CreatedAt, p.UpdatedAt = "COP", true, t0, t0
		plans[p.Key] = p
	}
	return &Store{subs: map[uuid.UUID]domain.Subscription{}, plans: plans}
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
	t := &tx{subs: make(map[uuid.UUID]domain.Subscription, len(s.subs)), plans: make(map[string]domain.Plan, len(s.plans))}
	for k, v := range s.subs {
		t.subs[k] = v
	}
	for k, v := range s.plans {
		t.plans[k] = v
	}
	if err := fn(ctx, t); err != nil {
		return err
	}
	s.subs, s.plans = t.subs, t.plans
	s.Audit = append(s.Audit, t.audit...)
	return nil
}

type tx struct {
	subs  map[uuid.UUID]domain.Subscription
	plans map[string]domain.Plan
	audit []audit.Entry
}

func (t *tx) LockOwnerTrial(context.Context, uuid.UUID) error { return nil }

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
	t.subs[s.BusinessID] = s
	return nil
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
		at := now
		s.Status, s.ExpiredAt, s.UpdatedAt = domain.StatusExpired, &at, now
		t.subs[s.BusinessID] = s
		ids = append(ids, s.BusinessID)
	}
	return ids, nil
}

func (t *tx) AppendAudit(_ context.Context, e *audit.Entry) error {
	t.audit = append(t.audit, *e)
	return nil
}
