package application

import (
	"context"
	"errors"
	"log/slog"
	"time"

	"github.com/google/uuid"

	"github.com/lhbotero1985/booking-platform-backend/internal/modules/assistant/domain"
	subscriptions "github.com/lhbotero1985/booking-platform-backend/internal/modules/subscriptions/contract"
)

// The assistant follows the plan of the business (phase PG, PG-B4, ADR-0042): a plan without
// assistant messages (Booka Gratis) gets no answers at all; past the plan's monthly messages the
// customer gets the booking link once a day instead of an answer, and the owners an email once a
// month. The cap is soft: turns running at the same moment may pass it by a few messages.

// ErrPlanFeatureUnavailable means the plan of the business does not include the assistant.
var ErrPlanFeatureUnavailable = errors.New("assistant: the plan of the business does not include the assistant")

// SetPlanFeatures links the plans (phase PG); nil (the default) applies no caps. Wiring only,
// before serving.
func (s *Service) SetPlanFeatures(f subscriptions.PlanFeatures) { s.plans = f }

// quota is the state of a business's assistant messages this month.
type quota struct {
	off    bool // the plan does not include the assistant
	capped bool // the month's messages are used up
	limit  int
	used   int
}

// monthOf is the first day of the month of t (UTC), the key of the usage.
func monthOf(t time.Time) time.Time {
	t = t.UTC()
	return time.Date(t.Year(), t.Month(), 1, 0, 0, 0, 0, time.UTC)
}

// quota reads the plan's cap and this month's messages; no plans linked: no caps.
func (s *Service) quota(ctx context.Context, businessID uuid.UUID) (quota, error) {
	if s.plans == nil {
		return quota{}, nil
	}
	f, err := s.plans.FeaturesOf(ctx, businessID)
	if err != nil {
		return quota{}, err
	}
	if f.AssistantMessages <= 0 {
		return quota{off: true}, nil
	}
	var used int
	err = s.store.WithinTx(ctx, func(tx Tx) (err error) {
		used, err = tx.UsageMessages(ctx, businessID, monthOf(s.clock.Now()))
		return err
	})
	return quota{limit: f.AssistantMessages, used: used, capped: used >= f.AssistantMessages}, err
}

// planAllows refuses turning the assistant on when the plan does not include it.
func (s *Service) planAllows(ctx context.Context, businessID uuid.UUID) error {
	q, err := s.quota(ctx, businessID)
	if err != nil {
		return err
	}
	if q.off {
		return ErrPlanFeatureUnavailable
	}
	return nil
}

// PlanView is what the plan of a business gives its assistant this month.
type PlanView struct {
	Included        bool
	MonthlyMessages int
	UsedMessages    int
}

// planView: nil when no plans are linked.
func (s *Service) planView(ctx context.Context, businessID uuid.UUID) (*PlanView, error) {
	if s.plans == nil {
		return nil, nil
	}
	q, err := s.quota(ctx, businessID)
	if err != nil {
		return nil, err
	}
	return &PlanView{Included: !q.off, MonthlyMessages: q.limit, UsedMessages: q.used}, nil
}

// capReached answers a turn the cap stopped: the booking link, at most once a day per customer;
// true when the owners' email of the month is claimed (sent after the transaction).
func (s *Service) capReached(ctx context.Context, tx Tx, businessID uuid.UUID, contact *domain.Contact, info BusinessInfo, now time.Time) ([]domain.Reply, bool, error) {
	var out []domain.Reply
	if contact.LimitReplyAt.IsZero() || now.Sub(contact.LimitReplyAt) >= domain.LimitReplyEvery {
		contact.LimitReplyAt = now
		out = append(out, domain.LimitReply(s.business(info)))
	}
	claimed, err := tx.ClaimLimitNotice(ctx, businessID, monthOf(now), now)
	return out, claimed, err
}

// notifyLimit emails the owners that the month's messages ran out; on failure the claim is freed
// so the next turn tries again.
func (s *Service) notifyLimit(ctx context.Context, businessID uuid.UUID, info BusinessInfo, limit int, at time.Time) {
	if s.notifier == nil {
		return
	}
	err := s.notifier.AssistantLimitReached(ctx, businessID, info.Name, limit)
	if err == nil {
		return
	}
	s.logger.WarnContext(ctx, "assistant limit notice not sent", slog.String("business_id", businessID.String()), slog.String("error", err.Error()))
	if ferr := s.store.WithinTx(ctx, func(tx Tx) error { return tx.FreeLimitNotice(ctx, businessID, monthOf(at), at) }); ferr != nil {
		s.logger.WarnContext(ctx, "assistant limit notice claim not freed", slog.String("error", ferr.Error()))
	}
}
