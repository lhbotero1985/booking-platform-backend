package application

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"

	"github.com/lhbotero1985/booking-platform-backend/internal/modules/prospecting/domain"
)

// maxPages and pageSize are how Text Search pages its results (60 at most).
const (
	maxPages = 3
	pageSize = 20
)

// detailsBatch is how many prospects are detailed per database round.
const detailsBatch = 50

// maxConsecutiveErrors stops a sweep whose calls keep failing.
const maxConsecutiveErrors = 10

// Tick runs every hour in the worker. It starts the weekly sweep (Monday 06:00 Bogota) unless one
// already started in this week's slot; otherwise, from 07:00 each day, a details-only run when
// places wait for details and the month's budget allows more (none started since today's slot).
// Without a key it does nothing.
func (s *Service) Tick(ctx context.Context) (bool, error) {
	if !s.cfg.Configured {
		return false, nil
	}
	now := s.clock.Now()
	weekly, daily := domain.WeeklySlot(now, s.cfg.Location), domain.DailySlot(now, s.cfg.Location)
	var trigger domain.SweepTrigger
	err := s.store.WithinTx(ctx, func(tx Tx) error {
		started, err := tx.SweepStartedSince(ctx, weekly)
		if err != nil || !started {
			trigger = domain.TriggerScheduled
			return err
		}
		if started, err = tx.SweepStartedSince(ctx, daily); err != nil || started {
			return err
		}
		pending, err := tx.CountPendingDetails(ctx)
		if err != nil || pending == 0 {
			return err
		}
		calls, err := tx.DetailCalls(ctx, monthOf(now))
		if err != nil || domain.DetailsAllowed(calls, s.cfg.BudgetMicros) <= 0 {
			return err
		}
		trigger = domain.TriggerDetails
		return nil
	})
	if err != nil || trigger == "" {
		return false, err
	}
	_, err = s.start(ctx, trigger, nil)
	if errors.Is(err, ErrSweepRunning) {
		return false, nil
	}
	return err == nil, err
}

// RunSweep runs a sweep (worker): it finds the places of each city and category (free; skipped by
// the daily details run) and then details the pending ones within the month's budget. Google's
// daily cap on details ends it DONE with error QUOTA: the rest wait for the next run. Any other
// failure ends it FAILED.
func (s *Service) RunSweep(ctx context.Context, id uuid.UUID) error {
	var sw domain.Sweep
	err := s.store.WithinTx(ctx, func(tx Tx) (err error) {
		sw, err = tx.Sweep(ctx, id)
		return err
	})
	if err != nil || sw.Status != domain.SweepRunning {
		return err
	}
	if !s.cfg.Configured {
		return s.finish(ctx, sw, ErrNotConfigured)
	}
	var runErr error
	if sw.Trigger != domain.TriggerDetails {
		runErr = s.discover(ctx, &sw)
	}
	if runErr == nil {
		runErr = s.detail(ctx, &sw)
		if errors.Is(runErr, ErrQuota) {
			sw.Error, runErr = errorCode(runErr), nil
		}
	}
	return s.finish(ctx, sw, runErr)
}

func (s *Service) finish(ctx context.Context, sw domain.Sweep, runErr error) error {
	// A canceled context (shutdown) must still close the row.
	ctx = context.WithoutCancel(ctx)
	now := s.clock.Now()
	sw.FinishedAt = &now
	sw.Status = domain.SweepDone
	if runErr != nil {
		sw.Status, sw.Error = domain.SweepFailed, errorCode(runErr)
	}
	err := s.store.WithinTx(ctx, func(tx Tx) (err error) {
		if sw.Pending, err = tx.CountPendingDetails(ctx); err != nil {
			return err
		}
		return tx.UpdateSweep(ctx, sw)
	})
	if runErr != nil {
		return errors.Join(runErr, err)
	}
	return err
}

// errorCode is the stored reason of a failed sweep (no Google bodies, no keys).
func errorCode(err error) string {
	switch {
	case errors.Is(err, ErrNotConfigured):
		return "NOT_CONFIGURED"
	case errors.Is(err, ErrKeyRejected):
		return "KEY_REJECTED"
	case errors.Is(err, ErrQuota):
		return "QUOTA"
	case errors.Is(err, context.Canceled), errors.Is(err, context.DeadlineExceeded):
		return "INTERRUPTED"
	}
	return "GOOGLE_ERROR"
}

// discover asks Google for the place IDs of every city and category, splitting the cells that hit
// the 60-result cap, and records them.
func (s *Service) discover(ctx context.Context, sw *domain.Sweep) error {
	failures := 0
	for _, key := range sw.Cities {
		city, err := domain.CityByKey(key)
		if err != nil {
			continue
		}
		for _, cat := range domain.Categories {
			queue := city.Area.Grid(domain.CellDegrees)
			for len(queue) > 0 {
				cell := queue[0]
				queue = queue[1:]
				ids, full, err := s.searchCell(ctx, sw, cat, cell)
				if err != nil {
					if errors.Is(err, ErrKeyRejected) || errors.Is(err, ErrQuota) || ctx.Err() != nil {
						return err
					}
					if failures++; failures >= maxConsecutiveErrors {
						return err
					}
					continue
				}
				failures = 0
				if full && cell.SideDegrees()/2 >= domain.MinCellDegrees {
					sub := cell.Split()
					queue = append(queue, sub[:]...)
				}
				if err := s.recordSeen(ctx, sw, ids, city.Key, cat.Key); err != nil {
					return err
				}
			}
		}
	}
	return nil
}

// searchCell pages through a cell; full reports that it hit the cap (more places may hide there).
func (s *Service) searchCell(ctx context.Context, sw *domain.Sweep, cat domain.Category, cell domain.Rect) ([]string, bool, error) {
	var ids []string
	token := ""
	for page := 1; page <= maxPages; page++ {
		res, err := s.places.SearchIDs(ctx, SearchRequest{Query: cat.Query, Type: cat.Type, Area: cell, PageToken: token})
		sw.SearchCalls++
		if err != nil {
			return nil, false, err
		}
		ids = append(ids, res.IDs...)
		if res.NextPageToken == "" {
			// Google stops at 60 results without saying there are more: a full last page means
			// the cell may hide others.
			return ids, page == maxPages && len(ids) >= maxPages*pageSize, nil
		}
		token = res.NextPageToken
	}
	return ids, true, nil
}

func (s *Service) recordSeen(ctx context.Context, sw *domain.Sweep, ids []string, city, category string) error {
	if len(ids) == 0 {
		return nil
	}
	now := s.clock.Now()
	return s.store.WithinTx(ctx, func(tx Tx) error {
		for _, placeID := range ids {
			isNew, err := tx.UpsertSeen(ctx, uuid.Must(uuid.NewV7()), placeID, city, category, now)
			if err != nil {
				return err
			}
			sw.Found++
			if isNew {
				sw.NewPlaces++
			}
		}
		return nil
	})
}

// detail loads the Google details of the prospects that have none, taking the categories in turn
// (oldest first within each), as long as the month's budget allows (D6); the rest wait for the
// next run.
func (s *Service) detail(ctx context.Context, sw *domain.Sweep) error {
	known, err := s.known(ctx)
	if err != nil {
		return err
	}
	failures, startCalls := 0, -1
	for {
		now := s.clock.Now()
		month := monthOf(now)
		var calls int
		var batch []domain.Prospect
		err := s.store.WithinTx(ctx, func(tx Tx) (err error) {
			if calls, err = tx.DetailCalls(ctx, month); err != nil {
				return err
			}
			batch, err = tx.PendingDetails(ctx, detailsBatch)
			return err
		})
		if err != nil {
			return err
		}
		if startCalls < 0 {
			startCalls = calls
		}
		allowed := domain.DetailsAllowed(calls, s.cfg.BudgetMicros)
		if len(batch) == 0 || allowed <= 0 {
			return nil
		}
		if len(batch) > allowed {
			batch = batch[:allowed]
		}
		progress := false
		for _, pr := range batch {
			d, err := s.places.Details(ctx, pr.PlaceID)
			switch {
			case errors.Is(err, ErrPlaceNotFound):
				d = domain.Details{GoogleStatus: domain.GoogleClosedPermanently}
			case errors.Is(err, ErrKeyRejected), errors.Is(err, ErrQuota), ctx.Err() != nil:
				return err
			case err != nil:
				if failures++; failures >= maxConsecutiveErrors {
					return fmt.Errorf("details: %w", err)
				}
				continue
			}
			failures = 0
			pr.Apply(d, known.match(d, pr.City), s.clock.Now())
			if err := s.store.WithinTx(ctx, func(tx Tx) error {
				if err := tx.AddDetailCalls(ctx, monthOf(s.clock.Now()), 1); err != nil {
					return err
				}
				return tx.SaveDetails(ctx, pr)
			}); err != nil {
				return err
			}
			sw.DetailCalls++
			sw.Detailed++
			sw.CostMicros = domain.MonthCostMicros(startCalls+sw.DetailCalls) - domain.MonthCostMicros(startCalls)
			progress = true
		}
		if !progress {
			return nil
		}
	}
}

// SweepTimeout is how long a sweep job may run.
const SweepTimeout = 2 * time.Hour
