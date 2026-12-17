package application

import (
	"context"
	"errors"
	"log/slog"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/lhbotero1985/booking-platform-backend/internal/modules/assistant/domain"
)

// ConnectionEvent is a change of an instance's connection the gateway reported.
type ConnectionEvent struct {
	Instance string
	State    string
}

// ReceiveConnection stores the new state of a business's number (webhook). Events of unknown
// instances are ignored.
func (s *Service) ReceiveConnection(ctx context.Context, e ConnectionEvent) error {
	businessID, ok := domain.BusinessOfInstance(e.Instance)
	if !ok {
		return nil
	}
	phone := ""
	if e.State == domain.GatewayOpen {
		// The event does not carry the number reliably: ask for it (best effort).
		cctx, cancel := context.WithTimeout(ctx, 5*time.Second)
		if in, err := s.gw.FetchInstance(cctx, e.Instance); err == nil {
			phone = in.Phone
		}
		cancel()
	}
	s.observe(ctx, businessID, e.Instance, e.State, phone)
	return nil
}

// ReceiveMessage stores a message a customer sent to a business's number, once per WhatsApp id,
// and queues its answer (webhook). It is dropped when the assistant is off (platform or business),
// the number is not linked, the instance is unknown or the sender is not on the allowlist.
func (s *Service) ReceiveMessage(ctx context.Context, in domain.Inbound) error {
	if !s.cfg.Enabled {
		return nil
	}
	if !s.allowed(in.From) {
		s.logger.DebugContext(ctx, "assistant message dropped", slog.String("reason", "not_in_allowlist"), slog.String("instance", in.Instance))
		return nil
	}
	businessID, ok := domain.BusinessOfInstance(in.Instance)
	if !ok {
		return nil
	}
	now := s.clock.Now()
	return s.store.WithinTx(ctx, func(tx Tx) error {
		c, err := tx.Channel(ctx, businessID)
		if errors.Is(err, ErrNotFound) {
			return nil
		}
		if err != nil {
			return err
		}
		if c.Instance != in.Instance || !c.Serves() {
			s.logger.DebugContext(ctx, "assistant message dropped", slog.String("reason", "channel_not_serving"), slog.String("instance", in.Instance))
			return nil
		}
		conv, err := s.openConversation(ctx, tx, businessID, in.From, now)
		if err != nil {
			return err
		}
		body := in.Text
		if in.Kind == domain.KindAudio || in.Kind == domain.KindOther {
			body = ""
		}
		m := domain.Message{
			ID: uuid.Must(uuid.NewV7()), BusinessID: businessID, ConversationID: conv.ID, Direction: domain.In,
			Kind: in.Kind, Body: domain.Truncate(body), WAMessageID: in.WAMessageID, Status: domain.StatusReceived, CreatedAt: now,
		}
		inserted, err := tx.InsertInbound(ctx, m)
		if err != nil || !inserted {
			return err
		}
		conv.LastMessageAt = now
		return tx.SaveConversation(ctx, conv)
	})
}

// openConversation returns the open conversation of a number, opening one when there is none.
func (s *Service) openConversation(ctx context.Context, tx Tx, businessID uuid.UUID, phone string, now time.Time) (domain.Conversation, error) {
	for range 2 {
		conv, err := tx.OpenConversationForUpdate(ctx, businessID, phone)
		if err == nil {
			return conv, nil
		}
		if !errors.Is(err, ErrNotFound) {
			return domain.Conversation{}, err
		}
		conv = domain.Conversation{
			ID: uuid.Must(uuid.NewV7()), BusinessID: businessID, CustomerPhone: phone, Status: domain.ConversationBot,
			OpenedAt: now, LastMessageAt: now,
		}
		created, err := tx.CreateConversation(ctx, conv)
		if err != nil {
			return domain.Conversation{}, err
		}
		if created {
			return conv, nil
		}
		// Another message of the same number opened it first: read that one.
	}
	return domain.Conversation{}, errors.New("assistant: conversation could not be opened")
}

// maxRepliesPerTurn bounds what one turn sends (the notice and one answer, or the menu).
const maxRepliesPerTurn = 2

// ProcessConversation answers the messages of a conversation received since its last turn
// (worker; one turn at a time per conversation). The menu assistant answers the last message;
// a STOP anywhere wins, and a request for a person hands the conversation to the team.
func (s *Service) ProcessConversation(ctx context.Context, businessID, conversationID uuid.UUID) error {
	info, err := s.biz.BusinessInfo(ctx, businessID)
	if errors.Is(err, ErrNotFound) {
		info = BusinessInfo{}
	} else if err != nil {
		return err
	}
	now := s.clock.Now()
	return s.store.WithinTx(ctx, func(tx Tx) error {
		conv, err := tx.ConversationForUpdate(ctx, businessID, conversationID)
		if errors.Is(err, ErrNotFound) {
			return nil
		}
		if err != nil {
			return err
		}
		msgs, err := tx.ReceivedMessages(ctx, businessID, conversationID)
		if err != nil || len(msgs) == 0 {
			return err
		}
		ids := make([]uuid.UUID, 0, len(msgs))
		for _, m := range msgs {
			ids = append(ids, m.ID)
		}
		if err := tx.MarkProcessed(ctx, businessID, ids, now); err != nil {
			return err
		}
		c, err := tx.Channel(ctx, businessID)
		if errors.Is(err, ErrNotFound) || (err == nil && !c.Serves()) || !info.Open || !s.cfg.Enabled {
			return nil // received while it was on; nothing is answered now
		}
		if err != nil {
			return err
		}
		contact, err := tx.ContactForUpdate(ctx, businessID, conv.CustomerPhone)
		if errors.Is(err, ErrNotFound) {
			contact, err = domain.Contact{BusinessID: businessID, Phone: conv.CustomerPhone, CreatedAt: now}, nil
		}
		if err != nil {
			return err
		}
		replies := s.turn(&conv, &contact, msgs, info, now)
		if err := tx.SaveContact(ctx, contact); err != nil {
			return err
		}
		if err := tx.SaveConversation(ctx, conv); err != nil {
			return err
		}
		for i, r := range replies {
			out := domain.Message{
				ID: uuid.Must(uuid.NewV7()), BusinessID: businessID, ConversationID: conv.ID, Direction: domain.Out,
				Kind: r.Kind, Body: domain.Truncate(r.Text), Buttons: r.Buttons, Status: domain.StatusPending,
				CreatedAt: now.Add(time.Duration(i) * time.Microsecond),
			}
			if r.Title != "" {
				out.Body = domain.Truncate(r.Title + "\n" + r.Text)
			}
			if err := tx.InsertOutbound(ctx, out); err != nil {
				return err
			}
		}
		return nil
	})
}

// turn decides the replies to msgs and updates the conversation and the contact.
func (s *Service) turn(conv *domain.Conversation, contact *domain.Contact, msgs []domain.Message, info BusinessInfo, now time.Time) []domain.Reply {
	intents := make([]domain.Intent, 0, len(msgs))
	for _, m := range msgs {
		intents = append(intents, domain.IntentOf(domain.Inbound{Kind: m.Kind, Text: m.Body}))
	}
	last := intents[len(intents)-1]
	has := func(i domain.Intent) bool {
		for _, x := range intents {
			if x == i {
				return true
			}
		}
		return false
	}
	biz := s.business(info)
	switch {
	case has(domain.IntentStop):
		if contact.OptedOut() {
			return nil
		}
		contact.OptedOutAt = now
		r, _ := domain.Answer(domain.IntentStop, biz)
		return []domain.Reply{r}
	case has(domain.IntentStart):
		// INICIAR asks for the assistant: it lifts an opt-out and takes the conversation back from
		// the team (otherwise the menu it shows would not answer).
		contact.OptedOutAt = time.Time{}
		if conv.Status == domain.ConversationHuman {
			conv.Status, conv.HandedOffAt = domain.ConversationBot, time.Time{}
		}
		last = domain.IntentMenu
	case contact.OptedOut():
		return nil
	case conv.Status == domain.ConversationHuman:
		return nil // the team answers from the business's phone (the inbox comes in BOT4)
	}
	var out []domain.Reply
	if contact.NoticeVersion == "" {
		contact.NoticeVersion, contact.NoticeSentAt = domain.NoticeVersion, now
		out = append(out, domain.Notice(biz))
	}
	if has(domain.IntentHuman) {
		conv.Status, conv.HandedOffAt = domain.ConversationHuman, now
		last = domain.IntentHuman
	}
	if r, ok := domain.Answer(last, biz); ok && last != domain.IntentStart {
		out = append(out, r)
	} else {
		out = append(out, domain.Menu(biz))
	}
	if len(out) > maxRepliesPerTurn {
		out = out[:maxRepliesPerTurn]
	}
	return out
}

// business is what the replies say about a business.
func (s *Service) business(info BusinessInfo) domain.Business {
	base := strings.TrimRight(s.cfg.PublicAppURL, "/")
	b := domain.Business{Name: info.Name}
	if base != "" {
		b.PrivacyURL = base + "/privacidad"
		if info.Slug != "" {
			b.PublicURL = base + "/" + info.Slug
		}
	}
	return b
}

// SendPending sends the outbound messages of a conversation in order (worker; one sender at a
// time per conversation). A failure that a retry may fix stops the run with an error (River
// retries it); a permanent one marks the message FAILED and goes on.
func (s *Service) SendPending(ctx context.Context, businessID, conversationID uuid.UUID) error {
	var retry error
	err := s.store.WithinTx(ctx, func(tx Tx) error {
		if err := tx.LockConversationSending(ctx, conversationID); err != nil {
			return err
		}
		msgs, err := tx.PendingOutbound(ctx, businessID, conversationID)
		if err != nil || len(msgs) == 0 {
			return err
		}
		conv, err := tx.ConversationForUpdate(ctx, businessID, conversationID)
		if err != nil {
			return err
		}
		c, err := tx.Channel(ctx, businessID)
		if err != nil && !errors.Is(err, ErrNotFound) {
			return err
		}
		for _, m := range msgs {
			if !c.Serves() || !s.cfg.Enabled {
				m.Status, m.ErrorCode = domain.StatusFailed, "CHANNEL_OFF"
				if err := tx.SaveOutboundResult(ctx, m); err != nil {
					return err
				}
				continue
			}
			id, err := s.send(ctx, c.Instance, conv.CustomerPhone, m)
			switch {
			case err == nil:
				m.Status, m.WAMessageID, m.SentAt = domain.StatusSent, id, s.clock.Now()
			case s.gw.Permanent(err):
				m.Status, m.ErrorCode = domain.StatusFailed, s.gw.Code(err)
			default:
				s.logger.WarnContext(ctx, "assistant reply not sent; retrying", slog.String("business_id", businessID.String()),
					slog.String("code", s.gw.Code(err)))
				retry = err
				return nil // keep what was sent; the job is retried
			}
			if err := tx.SaveOutboundResult(ctx, m); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return err
	}
	return retry
}

func (s *Service) send(ctx context.Context, instance, to string, m domain.Message) (string, error) {
	if len(m.Buttons) > 0 {
		title, text, _ := strings.Cut(m.Body, "\n")
		id, err := s.gw.SendButtons(ctx, instance, to, title, text, domain.MenuFooter, m.Buttons)
		if err == nil || s.gw.Code(err) != CodeGatewayRejected {
			return id, err
		}
		// The gateway refused the buttons: the menu's text has the numbers to answer with.
	}
	return s.gw.SendText(ctx, instance, to, m.Body)
}
