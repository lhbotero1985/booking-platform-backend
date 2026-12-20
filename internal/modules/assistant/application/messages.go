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
	if !ok && in.PhoneNumberID == "" {
		return nil
	}
	now := s.clock.Now()
	return s.store.WithinTx(ctx, func(tx Tx) error {
		var c domain.Channel
		var err error
		if in.PhoneNumberID != "" {
			c, err = tx.ChannelByPhoneNumberID(ctx, in.PhoneNumberID)
			businessID = c.BusinessID
		} else {
			c, err = tx.Channel(ctx, businessID)
		}
		if errors.Is(err, ErrNotFound) {
			return nil
		}
		if err != nil {
			return err
		}
		if !c.Receives(in) || !c.Serves() {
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
		if in.Kind == domain.KindAudio {
			// The worker transcribes it (BOT2a); only the reference to download it is kept meanwhile.
			m.AudioSeconds, m.Media, m.Transcript = max(in.AudioSeconds, 0), in.Media, domain.TranscriptPending
			if len(m.Media) > domain.MaxMediaRef {
				m.Media = nil // unusable: the worker answers that it could not hear it
			}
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

// modelTurn is a turn the model answers after the first transaction (BOT2).
type modelTurn struct {
	conv  domain.Conversation
	info  BusinessInfo
	until time.Time
}

// ProcessConversation answers the messages of a conversation received since its last turn
// (worker; one turn at a time per conversation). Fixed words and buttons are answered at once; a
// STOP anywhere wins, and a request for a person hands the conversation to the team. Free text
// goes to the model (when there is one) outside the transaction: the conversation is marked busy
// meanwhile and a turn that finds it busy returns ErrBusy (retried shortly).
func (s *Service) ProcessConversation(ctx context.Context, businessID, conversationID uuid.UUID) error {
	info, err := s.biz.BusinessInfo(ctx, businessID)
	if errors.Is(err, ErrNotFound) {
		info = BusinessInfo{}
	} else if err != nil {
		return err
	}
	q, err := s.quota(ctx, businessID)
	if err != nil {
		return err
	}
	if q.off {
		info.Open = false // Booka Gratis: no answers at all (decision B4)
	}
	if err := s.transcribeReceived(ctx, businessID, conversationID, info, q.capped); err != nil {
		return err
	}
	now := s.clock.Now()
	var ask *modelTurn
	notifyLimit := false
	err = s.store.WithinTx(ctx, func(tx Tx) error {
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
		if conv.BusyUntil.After(now) {
			return ErrBusy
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
		var propErr error
		accept := func(button string) (domain.Reply, bool) {
			r, err := s.acceptProposal(ctx, tx, conv, button, now)
			if err != nil {
				propErr = err
				return domain.Reply{}, false
			}
			return r, true
		}
		before := conv.Status
		replies, wantsModel := s.turn(&conv, &contact, msgs, info, now, s.model != nil, q.capped, accept)
		if propErr != nil {
			return propErr
		}
		if before != domain.ConversationHuman && conv.Status == domain.ConversationHuman {
			if err := tx.QueueHandoffNotice(ctx, businessID, conv.ID); err != nil {
				return err
			}
		}
		if wantsModel && q.capped {
			wantsModel = false
			more, claimed, err := s.capReached(ctx, tx, businessID, &contact, info, now)
			if err != nil {
				return err
			}
			replies, notifyLimit = append(replies, more...), claimed
		}
		if wantsModel {
			n, err := tx.CountInboundSince(ctx, businessID, conv.CustomerPhone, now.Add(-time.Hour))
			if err != nil {
				return err
			}
			if n > s.cfg.MaxMessagesPerHour {
				s.logger.WarnContext(ctx, "assistant hourly cap reached", slog.String("business_id", businessID.String()),
					slog.String("conversation_id", conv.ID.String()))
			} else {
				conv.BusyUntil = now.Add(busyLease).Truncate(time.Microsecond) // as stored
				ask = &modelTurn{conv: conv, info: info, until: conv.BusyUntil}
				units := 0
				for _, m := range msgs {
					units += domain.MessageUnits(m)
				}
				if err := tx.AddUsage(ctx, businessID, monthOf(now), Usage{Messages: units}); err != nil {
					return err
				}
			}
		}
		if err := tx.SaveContact(ctx, contact); err != nil {
			return err
		}
		if err := tx.SaveConversation(ctx, conv); err != nil {
			return err
		}
		return s.insertReplies(ctx, tx, conv, replies, now)
	})
	if err != nil {
		return err
	}
	if notifyLimit {
		s.notifyLimit(ctx, businessID, info, q.limit, now)
	}
	if ask == nil {
		return nil
	}
	return s.answerWithModel(ctx, *ask)
}

// insertReplies stores the replies of a turn, in order.
func (s *Service) insertReplies(ctx context.Context, tx Tx, conv domain.Conversation, replies []domain.Reply, now time.Time) error {
	for i, r := range replies {
		out := domain.Message{
			ID: uuid.Must(uuid.NewV7()), BusinessID: conv.BusinessID, ConversationID: conv.ID, Direction: domain.Out,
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
}

// answerWithModel runs the model for a conversation marked busy and stores its answer; when the
// model fails or declines, the customer gets the menu. The conversation is freed either way.
func (s *Service) answerWithModel(ctx context.Context, t modelTurn) error {
	businessID, conv := t.conv.BusinessID, t.conv
	reply, usage := s.runModel(ctx, t)
	now := s.clock.Now()
	return s.store.WithinTx(ctx, func(tx Tx) error {
		cur, err := tx.ConversationForUpdate(ctx, businessID, conv.ID)
		if errors.Is(err, ErrNotFound) {
			return nil // purged meanwhile
		}
		if err != nil {
			return err
		}
		if !cur.BusyUntil.Equal(t.until) {
			return nil // the lease expired and another turn took it: this answer is late
		}
		cur.BusyUntil = time.Time{}
		var replies []domain.Reply
		switch {
		case cur.Status == domain.ConversationClosed:
		case cur.Status == domain.ConversationHuman && !usage.handOff:
			// The team took it meanwhile (BOT4): nothing from the model.
		default:
			if strings.TrimSpace(reply.Text) != "" || usage.proposal == nil {
				replies = []domain.Reply{reply}
			}
			if usage.handOff && cur.HandOff(now) {
				if err := tx.QueueHandoffNotice(ctx, businessID, cur.ID); err != nil {
					return err
				}
			}
			if p := usage.proposal; p != nil && cur.Status == domain.ConversationBot {
				// One open proposal per conversation: the newest replaces the others.
				if err := tx.ReplaceOpenProposals(ctx, businessID, cur.ID, now); err != nil {
					return err
				}
				if err := tx.InsertProposal(ctx, *p); err != nil {
					return err
				}
				replies = append(replies, domain.ProposalReply(*p))
			}
		}
		if err := tx.SaveConversation(ctx, cur); err != nil {
			return err
		}
		month := time.Date(now.Year(), now.Month(), 1, 0, 0, 0, 0, time.UTC)
		if err := tx.AddUsage(ctx, businessID, month, usage.Usage); err != nil {
			return err
		}
		return s.insertReplies(ctx, tx, cur, replies, now)
	})
}

type modelUsage struct {
	Usage
	handOff bool
	// proposal is sent after the answer, with its buttons (BOT3).
	proposal *domain.Proposal
}

// runModel asks the model; on any failure the answer is the menu.
func (s *Service) runModel(ctx context.Context, t modelTurn) (domain.Reply, modelUsage) {
	businessID := t.conv.BusinessID
	biz := s.business(t.info)
	fallback := func(reason string, err error) (domain.Reply, modelUsage) {
		attrs := []any{slog.String("business_id", businessID.String()), slog.String("conversation_id", t.conv.ID.String()), slog.String("reason", reason)}
		if err != nil {
			attrs = append(attrs, slog.String("error", err.Error()))
		}
		s.logger.WarnContext(ctx, "assistant model fallback to the menu", attrs...)
		return domain.Menu(biz), modelUsage{Usage: Usage{Failures: 1}}
	}
	ctx, cancel := context.WithTimeout(ctx, turnTimeout)
	defer cancel()
	prof, err := s.knowledge.Profile(ctx, businessID)
	if err != nil {
		return fallback("profile", err)
	}
	cat, err := s.knowledge.Catalog(ctx, businessID)
	if err != nil {
		return fallback("catalog", err)
	}
	var customer *Customer
	if c, err := s.knowledge.Customer(ctx, businessID, t.conv.CustomerPhone); err == nil {
		customer = &c
	} else if !errors.Is(err, ErrNotFound) {
		return fallback("customer", err)
	}
	st := &turnState{}
	if s.loyalty != nil {
		lp, ok, err := s.loyalty.Program(ctx, businessID)
		if err != nil {
			return fallback("loyalty", err)
		}
		if ok {
			st.program = &lp
		}
	}
	var msgs []domain.Message
	if err := s.store.WithinTx(ctx, func(tx Tx) (err error) {
		msgs, err = tx.RecentMessages(ctx, businessID, t.conv.ID, historyLimit)
		return err
	}); err != nil {
		return fallback("history", err)
	}
	hist := historyOf(msgs)
	if len(hist) == 0 || !hist[len(hist)-1].FromCustomer {
		return fallback("history", nil)
	}
	if prof.Location == nil {
		prof.Location = time.UTC
	}
	loc := prof.Location
	hist[len(hist)-1].Text += "\n\n(Fecha y hora actual en el negocio: " + whenText(s.clock.Now().In(loc)) + ")"
	ans, err := s.model.Run(ctx, ModelTurn{
		Instructions:  instructions,
		Context:       businessContext(prof, cat, biz.PublicURL, st.program) + customerContext(customer, loc),
		History:       hist,
		Tools:         tools(st.program != nil, s.waitlist != nil),
		MaxToolRounds: maxToolRounds,
	}, s.executor(t, prof, cat, customer, st))
	usage := modelUsage{Usage: Usage{ToolCalls: st.toolCalls, Tokens: ans.Usage}, handOff: st.handOff}
	if err != nil || ans.Refused {
		reply, u := fallback("model", err)
		if ans.Refused {
			reply, u = fallback("refused", nil)
		}
		u.ToolCalls, u.Tokens, u.handOff = usage.ToolCalls, usage.Tokens, st.handOff
		if st.handOff {
			r, _ := domain.Answer(domain.IntentHuman, biz)
			return r, u
		}
		return reply, u
	}
	usage.Replies = 1
	if !st.handOff {
		usage.proposal = st.proposal
	}
	return domain.Reply{Kind: domain.KindText, Text: ans.Text}, usage
}

// turn decides the replies to msgs and updates the conversation and the contact. With chat (a
// model is configured) free text is left to the model: wantsModel, after the replies. The last
// proposal button of the messages is answered by accept (BOT3), after the privacy notice.
func (s *Service) turn(conv *domain.Conversation, contact *domain.Contact, msgs []domain.Message, info BusinessInfo, now time.Time, chat, capped bool,
	accept func(button string) (domain.Reply, bool),
) (replies []domain.Reply, wantsModel bool) {
	intents := make([]domain.Intent, 0, len(msgs))
	proposal := ""
	lastMsg := msgs[len(msgs)-1]
	for _, m := range msgs {
		i := domain.IntentOf(domain.Inbound{Kind: m.Kind, Text: m.Body}, chat)
		if i == domain.IntentProposal {
			proposal = m.Body
		}
		intents = append(intents, i)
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
			return nil, false
		}
		contact.OptedOutAt = now
		r, _ := domain.Answer(domain.IntentStop, biz)
		return []domain.Reply{r}, false
	case has(domain.IntentStart):
		// INICIAR asks for the assistant: it lifts an opt-out and takes the conversation back from
		// the team (otherwise the menu it shows would not answer).
		contact.OptedOutAt = time.Time{}
		if conv.Status == domain.ConversationHuman {
			_ = conv.Release() // HUMAN: never fails
		}
		last = domain.IntentMenu
	case contact.OptedOut():
		return nil, false
	case conv.Status == domain.ConversationHuman:
		return nil, false // the team answers from the inbox or the business's phone (BOT4)
	}
	var out []domain.Reply
	if contact.NoticeVersion == "" {
		contact.NoticeVersion, contact.NoticeSentAt = domain.NoticeVersion, now
		out = append(out, domain.Notice(biz))
	}
	if proposal != "" && accept != nil && !has(domain.IntentHuman) {
		if r, ok := accept(proposal); ok {
			out = append(out, r)
		}
		if last == domain.IntentProposal {
			return out, false
		}
	}
	if has(domain.IntentHuman) {
		conv.HandOff(now)
		last = domain.IntentHuman
	}
	if chat && (last == domain.IntentChat || (capped && lastMsg.Kind == domain.KindAudio)) {
		return out, true // capped: the caller answers with the booking link instead of the model
	}
	if last == domain.IntentUnsupported && lastMsg.Kind == domain.KindAudio {
		out = append(out, domain.AudioReply(lastMsg.Transcript))
	} else if r, ok := domain.Answer(last, biz); ok && last != domain.IntentStart {
		out = append(out, r)
	} else {
		out = append(out, domain.Menu(biz))
	}
	if len(out) > maxRepliesPerTurn {
		out = out[:maxRepliesPerTurn]
	}
	return out, false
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
			msgr := s.messenger(c)
			if msgr == nil {
				m.Status, m.ErrorCode = domain.StatusFailed, CodeProviderOff
				if err := tx.SaveOutboundResult(ctx, m); err != nil {
					return err
				}
				continue
			}
			id, err := s.send(ctx, msgr, c.Line(), conv.CustomerPhone, m)
			switch {
			case err == nil:
				m.Status, m.WAMessageID, m.SentAt = domain.StatusSent, id, s.clock.Now()
			case msgr.Permanent(err):
				m.Status, m.ErrorCode = domain.StatusFailed, msgr.Code(err)
			default:
				s.logger.WarnContext(ctx, "assistant reply not sent; retrying", slog.String("business_id", businessID.String()),
					slog.String("code", msgr.Code(err)))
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

// CodeProviderOff is the error of a message for a channel whose provider is not configured.
const CodeProviderOff = "PROVIDER_OFF"

// messenger is the provider of the channel's messages; nil when it is not configured.
func (s *Service) messenger(c domain.Channel) Messenger {
	if c.Evolution() {
		if s.gw == nil {
			return nil
		}
		return s.gw
	}
	return s.meta
}

func (s *Service) send(ctx context.Context, msgr Messenger, line, to string, m domain.Message) (string, error) {
	if len(m.Buttons) > 0 {
		title, text, _ := strings.Cut(m.Body, "\n")
		footer := domain.MenuFooter
		if m.Kind == domain.KindProposal {
			footer = domain.ProposalFooter
		}
		id, err := msgr.SendButtons(ctx, line, to, title, text, footer, m.Buttons)
		if err == nil || msgr.Code(err) != CodeGatewayRejected {
			return id, err
		}
		// The gateway refused the buttons: the menu's text has the numbers to answer with.
	}
	return msgr.SendText(ctx, line, to, m.Body)
}
