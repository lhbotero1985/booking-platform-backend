package application

// The administrator's metrics of the messages of the appointments (phase 12, task 12.1,
// ADR-0027): WhatsApp, email and push by period and status (WhatsApp is the one with a cost).

import (
	"context"

	identity "github.com/lhbotero1985/booking-platform-backend/internal/modules/identity/contract"
	"github.com/lhbotero1985/booking-platform-backend/internal/modules/notifications/domain"
	"github.com/lhbotero1985/booking-platform-backend/internal/platform/period"
)

// MessageCount counts the messages of one period, channel and status.
type MessageCount struct {
	Period  string
	Channel domain.Channel
	Status  domain.Status
	Count   int
}

// MetricsTx is the persistence of the metrics.
type MetricsTx interface {
	MessagesByPeriod(ctx context.Context, r period.Range) ([]MessageCount, error)
}

// MessageFigures are the messages of one channel. Sent counts every message handed to the
// provider (SENT, DELIVERED or READ); Delivered the ones confirmed (DELIVERED or READ).
type MessageFigures struct {
	Total, Sent, Delivered, Read, Failed, Skipped, Pending int
}

func (f *MessageFigures) add(st domain.Status, n int) {
	f.Total += n
	switch st {
	case domain.StatusSent:
		f.Sent += n
	case domain.StatusDelivered:
		f.Sent += n
		f.Delivered += n
	case domain.StatusRead:
		f.Sent += n
		f.Delivered += n
		f.Read += n
	case domain.StatusFailed:
		f.Failed += n
	case domain.StatusSkipped:
		f.Skipped += n
	case domain.StatusPending:
		f.Pending += n
	}
}

// ChannelMessages are the messages of one channel in the range.
type ChannelMessages struct {
	Channel domain.Channel
	Totals  MessageFigures
	Series  []period.Point[MessageFigures]
}

// MessagesMetrics is the result of MessagesMetrics: WhatsApp, email and push, always.
type MessagesMetrics struct {
	Range    period.Range
	Channels []ChannelMessages
}

// MessagesMetrics returns the messages of every business in the range grouped by day, month or
// year (PLATFORM_ADMIN).
func (s *Service) MessagesMetrics(ctx context.Context, p identity.Principal, q period.Query) (MessagesMetrics, error) {
	if s.d.Authz == nil {
		return MessagesMetrics{}, ErrMessageNotFound
	}
	if err := s.d.Authz.RequirePlatformAdmin(ctx, p); err != nil {
		return MessagesMetrics{}, err
	}
	r, err := period.Parse(q)
	if err != nil {
		return MessagesMetrics{}, err
	}
	var rows []MessageCount
	if err := s.d.Store.WithinTx(ctx, func(ctx context.Context, tx Tx) (err error) {
		rows, err = tx.MessagesByPeriod(ctx, r)
		return err
	}); err != nil {
		return MessagesMetrics{}, err
	}
	channels := []domain.Channel{domain.ChannelWhatsApp, domain.ChannelEmail, domain.ChannelPush}
	totals := map[domain.Channel]*MessageFigures{}
	series := map[domain.Channel]map[string]MessageFigures{}
	for _, c := range channels {
		totals[c], series[c] = &MessageFigures{}, map[string]MessageFigures{}
	}
	for _, row := range rows {
		t, ok := totals[row.Channel]
		if !ok {
			continue
		}
		t.add(row.Status, row.Count)
		f := series[row.Channel][row.Period]
		f.add(row.Status, row.Count)
		series[row.Channel][row.Period] = f
	}
	out := MessagesMetrics{Range: r}
	for _, c := range channels {
		out.Channels = append(out.Channels, ChannelMessages{Channel: c, Totals: *totals[c], Series: period.Series(r, series[c])})
	}
	return out, nil
}
