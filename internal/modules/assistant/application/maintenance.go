package application

import (
	"context"
	"errors"
	"log/slog"
	"time"

	"github.com/lhbotero1985/booking-platform-backend/internal/modules/assistant/domain"
)

// MonitorChannels checks every linked number against the gateway (worker, every MonitorInterval):
// stores its state, keeps its webhook pointed at Booka and deletes the instances of businesses
// whose number is no longer linked (an unlink whose deletion failed, a deleted business).
func (s *Service) MonitorChannels(ctx context.Context) error {
	var channels []domain.Channel
	err := s.store.WithinTx(ctx, func(tx Tx) (err error) {
		channels, err = tx.ActiveChannels(ctx)
		return err
	})
	if err != nil {
		return err
	}
	active := make(map[string]bool, len(channels))
	for _, c := range channels {
		if !c.Evolution() {
			s.monitorMeta(ctx, c) // the numbers businesses connected themselves (BOT7 M4)
			continue
		}
		active[c.Instance] = true
		in, err := s.gw.FetchInstance(ctx, c.Instance)
		if errors.Is(err, ErrNotFound) {
			in, err = GatewayInstance{State: domain.GatewayClose}, nil
		}
		if err != nil {
			s.logger.ErrorContext(ctx, "whatsapp gateway unreachable", slog.String("module", "assistant"), slog.String("code", s.gw.Code(err)))
			return nil // the next check retries; nothing else would work either
		}
		updated, changed := s.observe(ctx, c.BusinessID, c.Instance, in.State, in.Phone)
		switch {
		case changed && c.Status == domain.ChannelConnected && in.Name != "" && in.State == domain.GatewayClose:
			// Linked and closed without Evolution reconnecting it (it never does for an instance
			// it logged out; found on QA, 2026-12-17). The saved session is reopened: no new code.
			// Its "open" event marks it connected again; if the phone unlinked Booka, the instance
			// only waits for a QR and the channel stays disconnected (it is not reopened twice).
			if _, err := s.gw.Connect(ctx, c.Instance, ""); err != nil {
				s.logger.WarnContext(ctx, "assistant number not reopened: the owner must link it again", slog.String("business_id", c.BusinessID.String()),
					slog.String("code", s.gw.Code(err)))
			} else {
				s.logger.InfoContext(ctx, "assistant number closed: reopening its session", slog.String("business_id", c.BusinessID.String()))
			}
		case updated.Status == domain.ChannelDisconnected:
			s.logger.WarnContext(ctx, "assistant number disconnected: the owner must link it again", slog.String("business_id", c.BusinessID.String()))
		}
		if in.Name != "" {
			if err := s.gw.SetWebhook(ctx, c.Instance); err != nil {
				s.logger.ErrorContext(ctx, "assistant webhook not configured", slog.String("business_id", c.BusinessID.String()), slog.String("code", s.gw.Code(err)))
			}
		}
	}
	all, err := s.gw.ListInstances(ctx)
	if err != nil {
		s.logger.ErrorContext(ctx, "whatsapp gateway instances not listed", slog.String("module", "assistant"), slog.String("code", s.gw.Code(err)))
		return nil
	}
	for _, in := range all {
		businessID, ok := domain.BusinessOfInstance(in.Name)
		if !ok || active[in.Name] {
			continue
		}
		s.logger.InfoContext(ctx, "assistant orphan instance deleted", slog.String("business_id", businessID.String()))
		s.deleteInstance(ctx, businessID, in.Name)
	}
	return nil
}

// Retention closes the conversations idle for domain.IdleAfter and deletes the messages older
// than domain.RetentionDays (worker, hourly).
func (s *Service) Retention(ctx context.Context) error {
	now := s.clock.Now()
	var closed, purged int64
	err := s.store.WithinTx(ctx, func(tx Tx) (err error) {
		if closed, err = tx.CloseIdleConversations(ctx, now, now.Add(-domain.IdleAfter)); err != nil {
			return err
		}
		purged, err = tx.PurgeMessages(ctx, now.AddDate(0, 0, -domain.RetentionDays))
		return err
	})
	if err != nil {
		return err
	}
	if closed > 0 || purged > 0 {
		s.logger.InfoContext(ctx, "assistant retention", slog.Int64("conversations_closed", closed), slog.Int64("messages_deleted", purged))
	}
	return nil
}

// MonitorInterval is how often the worker checks the numbers (ADR-0040 §2).
const MonitorInterval = 5 * time.Minute
