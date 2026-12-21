// Package prospectingtest provides an in-memory prospecting application.Store and a scripted
// Google for unit and contract tests.
package prospectingtest

import (
	"cmp"
	"context"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"

	"github.com/lhbotero1985/booking-platform-backend/internal/modules/prospecting/application"
	"github.com/lhbotero1985/booking-platform-backend/internal/modules/prospecting/domain"
	"github.com/lhbotero1985/booking-platform-backend/internal/platform/audit"
)

// Store is an in-memory application.Store; a transaction holds the lock (no rollback).
type Store struct {
	mu        sync.Mutex
	prospects map[uuid.UUID]*domain.Prospect
	notes     []application.Note
	sweeps    map[uuid.UUID]*domain.Sweep
	usage     map[time.Time]int
	Enqueued  []uuid.UUID
	Audits    []*audit.Entry
}

// NewStore builds an empty store.
func NewStore() *Store {
	return &Store{prospects: map[uuid.UUID]*domain.Prospect{}, sweeps: map[uuid.UUID]*domain.Sweep{}, usage: map[time.Time]int{}}
}

// WithinTx implements application.Store.
func (s *Store) WithinTx(_ context.Context, fn func(tx application.Tx) error) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	return fn(tx{s})
}

// Put stores a prospect directly (tests).
func (s *Store) Put(p domain.Prospect) {
	s.mu.Lock()
	defer s.mu.Unlock()
	c := p
	s.prospects[p.ID] = &c
}

type tx struct{ s *Store }

var _ application.Tx = tx{}

func (t tx) InsertSweep(_ context.Context, sw domain.Sweep) error {
	for _, x := range t.s.sweeps {
		if x.Status == domain.SweepRunning {
			return application.ErrSweepRunning
		}
	}
	c := sw
	t.s.sweeps[sw.ID] = &c
	return nil
}

func (t tx) UpdateSweep(_ context.Context, sw domain.Sweep) error {
	c := sw
	t.s.sweeps[sw.ID] = &c
	return nil
}

func (t tx) Sweep(_ context.Context, id uuid.UUID) (domain.Sweep, error) {
	if x, ok := t.s.sweeps[id]; ok {
		return *x, nil
	}
	return domain.Sweep{}, application.ErrNotFound
}

func (t tx) sortedSweeps() []domain.Sweep {
	out := make([]domain.Sweep, 0, len(t.s.sweeps))
	for _, x := range t.s.sweeps {
		out = append(out, *x)
	}
	slices.SortFunc(out, func(a, b domain.Sweep) int { return b.StartedAt.Compare(a.StartedAt) })
	return out
}

func (t tx) ListSweeps(_ context.Context, limit int) ([]domain.Sweep, error) {
	out := t.sortedSweeps()
	return out[:min(limit, len(out))], nil
}

func (t tx) LastSweep(_ context.Context) (*domain.Sweep, error) {
	if out := t.sortedSweeps(); len(out) > 0 {
		return &out[0], nil
	}
	return nil, nil
}

func (t tx) SweepStartedSince(_ context.Context, since time.Time) (bool, error) {
	for _, x := range t.s.sweeps {
		if !x.StartedAt.Before(since) {
			return true, nil
		}
	}
	return false, nil
}

func (t tx) FailStaleSweeps(_ context.Context, before, now time.Time) (int, error) {
	n := 0
	for _, x := range t.s.sweeps {
		if x.Status == domain.SweepRunning && x.StartedAt.Before(before) {
			x.Status, x.FinishedAt, x.Error = domain.SweepFailed, &now, "INTERRUPTED"
			n++
		}
	}
	return n, nil
}

func (t tx) EnqueueSweep(_ context.Context, id uuid.UUID) error {
	t.s.Enqueued = append(t.s.Enqueued, id)
	return nil
}

func (t tx) UpsertSeen(_ context.Context, id uuid.UUID, placeID, city, category string, now time.Time) (bool, error) {
	for _, p := range t.s.prospects {
		if p.PlaceID == placeID {
			p.LastSeenAt = now
			return false, nil
		}
	}
	t.s.prospects[id] = &domain.Prospect{
		ID: id, PlaceID: placeID, City: city, Category: category, WebsiteKind: domain.WebsiteUnknown,
		Status: domain.StatusNew, AIUse: domain.AIUnknown, FirstSeenAt: now, LastSeenAt: now, UpdatedAt: now,
	}
	return true, nil
}

func (t tx) pending() []domain.Prospect {
	var out []domain.Prospect
	for _, p := range t.s.prospects {
		if p.DetailsAt == nil && p.Status != domain.StatusDoNotContact {
			out = append(out, *p)
		}
	}
	slices.SortFunc(out, func(a, b domain.Prospect) int {
		return cmp.Or(a.FirstSeenAt.Compare(b.FirstSeenAt), strings.Compare(a.ID.String(), b.ID.String()))
	})
	return out
}

func (t tx) PendingDetails(_ context.Context, limit int) ([]domain.Prospect, error) {
	out := t.pending()
	return out[:min(limit, len(out))], nil
}

func (t tx) CountPendingDetails(_ context.Context) (int, error) { return len(t.pending()), nil }

func (t tx) SaveDetails(_ context.Context, p domain.Prospect) error {
	x, ok := t.s.prospects[p.ID]
	if !ok {
		return application.ErrNotFound
	}
	x.Details, x.WebsiteKind, x.InBooka, x.Score, x.Reasons, x.DetailsAt = p.Details, p.WebsiteKind, p.InBooka, p.Score, p.Reasons, p.DetailsAt
	return nil
}

func listed(p *domain.Prospect) bool {
	return p.DetailsAt != nil && !p.InBooka && !p.Closed()
}

func (t tx) ListProspects(_ context.Context, f application.Filter) ([]domain.Prospect, int, error) {
	var out []domain.Prospect
	for _, p := range t.s.prospects {
		d := p.Details
		switch {
		case !listed(p),
			f.City != "" && p.City != f.City,
			f.Category != "" && p.Category != f.Category,
			f.Status == "" && p.Status == domain.StatusDoNotContact,
			f.Status != "" && p.Status != f.Status,
			f.NoWebsite && p.WebsiteKind != domain.WebsiteNone && p.WebsiteKind != domain.WebsiteSocial && p.WebsiteKind != domain.WebsiteWhatsApp,
			f.WithPhone && d.Phone == "",
			d.Rating < f.MinRating, d.RatingsCount < f.MinReviews, p.Score < f.MinScore,
			f.Search != "" && !strings.Contains(strings.ToLower(d.Name), strings.ToLower(f.Search)):
			continue
		}
		out = append(out, *p)
	}
	slices.SortFunc(out, func(a, b domain.Prospect) int {
		var c int
		switch f.Sort {
		case application.SortReviews:
			c = cmp.Compare(b.Details.RatingsCount, a.Details.RatingsCount)
		case application.SortRating:
			c = cmp.Compare(b.Details.Rating, a.Details.Rating)
		case application.SortRecent:
			c = b.FirstSeenAt.Compare(a.FirstSeenAt)
		}
		return cmp.Or(c, cmp.Compare(b.Score, a.Score), cmp.Compare(b.Details.RatingsCount, a.Details.RatingsCount),
			strings.Compare(a.ID.String(), b.ID.String()))
	})
	total := len(out)
	lo, hi := min(f.Offset, total), min(f.Offset+f.Limit, total)
	return out[lo:hi], total, nil
}

func (t tx) Prospect(_ context.Context, id uuid.UUID) (domain.Prospect, error) {
	if p, ok := t.s.prospects[id]; ok {
		return *p, nil
	}
	return domain.Prospect{}, application.ErrNotFound
}

func (t tx) ProspectForUpdate(ctx context.Context, id uuid.UUID) (domain.Prospect, error) {
	return t.Prospect(ctx, id)
}

func (t tx) UpdateTracking(_ context.Context, p domain.Prospect) error {
	x, ok := t.s.prospects[p.ID]
	if !ok {
		return application.ErrNotFound
	}
	x.Status, x.AIUse, x.UpdatedAt, x.UpdatedBy = p.Status, p.AIUse, p.UpdatedAt, p.UpdatedBy
	return nil
}

func (t tx) InsertNote(_ context.Context, n application.Note) error {
	t.s.notes = append(t.s.notes, n)
	return nil
}

func (t tx) Notes(_ context.Context, prospectID uuid.UUID) ([]application.Note, error) {
	var out []application.Note
	for i := len(t.s.notes) - 1; i >= 0; i-- {
		if t.s.notes[i].ProspectID == prospectID {
			out = append(out, t.s.notes[i])
		}
	}
	return out, nil
}

func (t tx) Totals(_ context.Context) (application.Totals, error) {
	var out application.Totals
	byStatus, byCategory, byCity := map[string]int{}, map[string]int{}, map[string]int{}
	for _, p := range t.s.prospects {
		switch {
		case p.DetailsAt == nil:
			if p.Status != domain.StatusDoNotContact {
				out.Pending++
			}
			continue
		case p.InBooka:
			out.InBooka++
		}
		if p.Closed() {
			out.Closed++
		}
		if !listed(p) {
			continue
		}
		out.Total++
		if k := p.WebsiteKind; k == domain.WebsiteNone || k == domain.WebsiteSocial || k == domain.WebsiteWhatsApp {
			out.NoWebsite++
		}
		if p.Details.Phone != "" {
			out.WithPhone++
		}
		if p.Score >= 80 {
			out.ScoreAtLeast80++
		}
		byStatus[string(p.Status)]++
		byCategory[p.Category]++
		byCity[p.City]++
	}
	out.ByStatus, out.ByCategory, out.ByCity = counts(byStatus), counts(byCategory), counts(byCity)
	return out, nil
}

func counts(m map[string]int) []application.Count {
	out := make([]application.Count, 0, len(m))
	for k, n := range m {
		out = append(out, application.Count{Key: k, Count: n})
	}
	slices.SortFunc(out, func(a, b application.Count) int { return strings.Compare(a.Key, b.Key) })
	return out
}

func (t tx) AddDetailCalls(_ context.Context, month time.Time, n int) error {
	t.s.usage[month] += n
	return nil
}

func (t tx) DetailCalls(_ context.Context, month time.Time) (int, error) {
	return t.s.usage[month], nil
}

func (t tx) AppendAudit(_ context.Context, e *audit.Entry) error {
	t.s.Audits = append(t.s.Audits, e)
	return nil
}
