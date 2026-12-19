// Package postgres implements the assistant's application.Store on PostgreSQL (sqlc + pgx).
// The jobs a change triggers are inserted in the same transaction (River, ADR-0008).
package postgres

import (
	"context"
	"encoding/json"
	"errors"
	"math"
	"slices"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/riverqueue/river"
	"github.com/riverqueue/river/rivertype"

	"github.com/lhbotero1985/booking-platform-backend/internal/modules/assistant/application"
	"github.com/lhbotero1985/booking-platform-backend/internal/modules/assistant/domain"
	"github.com/lhbotero1985/booking-platform-backend/internal/modules/assistant/infrastructure/sqlcgen"
	"github.com/lhbotero1985/booking-platform-backend/internal/modules/assistant/infrastructure/worker"
	"github.com/lhbotero1985/booking-platform-backend/internal/platform/audit"
	"github.com/lhbotero1985/booking-platform-backend/internal/platform/db"
)

// JobInserter inserts River jobs inside a transaction.
type JobInserter interface {
	InsertTx(ctx context.Context, tx pgx.Tx, args river.JobArgs, opts *river.InsertOpts) (*rivertype.JobInsertResult, error)
}

// Store implements application.Store.
type Store struct {
	pool *pgxpool.Pool
	jobs JobInserter
}

// NewStore builds the store; jobs may be nil where nothing is queued.
func NewStore(pool *pgxpool.Pool, jobs JobInserter) *Store { return &Store{pool: pool, jobs: jobs} }

// WithinTx implements application.Store.
func (s *Store) WithinTx(ctx context.Context, fn func(tx application.Tx) error) error {
	return db.WithTx(ctx, s.pool, func(tx pgx.Tx) error {
		return fn(&txStore{tx: tx, q: sqlcgen.New(tx), jobs: s.jobs})
	})
}

type txStore struct {
	tx   pgx.Tx
	q    *sqlcgen.Queries
	jobs JobInserter
}

func notFound(err error) error {
	if errors.Is(err, pgx.ErrNoRows) {
		return application.ErrNotFound
	}
	return err
}

func (t *txStore) LockCapacity(ctx context.Context) error { return t.q.LockCapacity(ctx) }

func (t *txStore) CountActiveChannels(ctx context.Context) (int, error) {
	n, err := t.q.CountActiveChannels(ctx)
	return int(n), err
}

func (t *txStore) ActiveChannels(ctx context.Context) ([]domain.Channel, error) {
	rows, err := t.q.ActiveChannels(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]domain.Channel, 0, len(rows))
	for _, r := range rows {
		out = append(out, toChannel(r))
	}
	return out, nil
}

func (t *txStore) Channel(ctx context.Context, businessID uuid.UUID) (domain.Channel, error) {
	r, err := t.q.Channel(ctx, businessID)
	if err != nil {
		return domain.Channel{}, notFound(err)
	}
	return toChannel(r), nil
}

func (t *txStore) ChannelByPhoneNumberID(ctx context.Context, phoneNumberID string) (domain.Channel, error) {
	r, err := t.q.ChannelByPhoneNumberID(ctx, &phoneNumberID)
	if err != nil {
		return domain.Channel{}, notFound(err)
	}
	return toChannel(r), nil
}

// MetaCredentials implements application.Tx (BOT7 M4).
func (t *txStore) MetaCredentials(ctx context.Context, businessID uuid.UUID) (application.MetaCredentials, error) {
	r, err := t.q.MetaCredentials(ctx, businessID)
	if err != nil {
		return application.MetaCredentials{}, notFound(err)
	}
	return application.MetaCredentials{
		BusinessID: r.BusinessID, Token: r.Token, PIN: r.Pin, KeyVersion: int(r.KeyVersion), CreatedAt: r.CreatedAt, UpdatedAt: r.UpdatedAt,
	}, nil
}

// SaveMetaCredentials implements application.Tx.
func (t *txStore) SaveMetaCredentials(ctx context.Context, c application.MetaCredentials) error {
	return t.q.UpsertMetaCredentials(ctx, sqlcgen.UpsertMetaCredentialsParams{
		BusinessID: c.BusinessID, Token: c.Token, Pin: c.PIN, KeyVersion: int16(c.KeyVersion), //nolint:gosec // G115: a small version number
		CreatedAt: c.CreatedAt, UpdatedAt: c.UpdatedAt,
	})
}

// DeleteMetaCredentials implements application.Tx.
func (t *txStore) DeleteMetaCredentials(ctx context.Context, businessID uuid.UUID) error {
	return t.q.DeleteMetaCredentials(ctx, businessID)
}

func (t *txStore) ChannelForUpdate(ctx context.Context, businessID uuid.UUID) (domain.Channel, error) {
	r, err := t.q.ChannelForUpdate(ctx, businessID)
	if err != nil {
		return domain.Channel{}, notFound(err)
	}
	return toChannel(r), nil
}

func (t *txStore) SaveChannel(ctx context.Context, c domain.Channel) error {
	return t.q.UpsertChannel(ctx, sqlcgen.UpsertChannelParams{
		BusinessID: c.BusinessID, Instance: optString(c.Instance), Status: string(c.Status), Phone: optString(c.Phone),
		Enabled: c.Enabled, LinkedAt: optTime(c.LinkedAt), TermsVersion: c.TermsVersion,
		TermsAcceptedBy: optUUID(c.TermsAcceptedBy), TermsAcceptedAt: c.TermsAcceptedAt,
		CreatedAt: c.CreatedAt, UpdatedAt: c.UpdatedAt, Provider: string(provider(c.Provider)),
		PhoneNumberID: optString(c.PhoneNumberID), WabaID: optString(c.WABAID),
	})
}

func (t *txStore) ContactForUpdate(ctx context.Context, businessID uuid.UUID, phone string) (domain.Contact, error) {
	r, err := t.q.ContactForUpdate(ctx, sqlcgen.ContactForUpdateParams{BusinessID: businessID, Phone: phone})
	if err != nil {
		return domain.Contact{}, notFound(err)
	}
	return domain.Contact{
		BusinessID: r.BusinessID, Phone: r.Phone, NoticeVersion: str(r.NoticeVersion), NoticeSentAt: tm(r.NoticeSentAt),
		OptedOutAt: tm(r.OptedOutAt), CreatedAt: r.CreatedAt, LimitReplyAt: tm(r.LimitReplyAt),
	}, nil
}

func (t *txStore) SaveContact(ctx context.Context, c domain.Contact) error {
	return t.q.UpsertContact(ctx, sqlcgen.UpsertContactParams{
		BusinessID: c.BusinessID, Phone: c.Phone, NoticeVersion: optString(c.NoticeVersion),
		NoticeSentAt: optTime(c.NoticeSentAt), OptedOutAt: optTime(c.OptedOutAt), CreatedAt: c.CreatedAt,
		LimitReplyAt: optTime(c.LimitReplyAt),
	})
}

func (t *txStore) OpenConversationForUpdate(ctx context.Context, businessID uuid.UUID, phone string) (domain.Conversation, error) {
	r, err := t.q.OpenConversationForUpdate(ctx, sqlcgen.OpenConversationForUpdateParams{BusinessID: businessID, CustomerPhone: phone})
	if err != nil {
		return domain.Conversation{}, notFound(err)
	}
	return toConversation(r), nil
}

func (t *txStore) ConversationForUpdate(ctx context.Context, businessID, id uuid.UUID) (domain.Conversation, error) {
	r, err := t.q.ConversationForUpdate(ctx, sqlcgen.ConversationForUpdateParams{BusinessID: businessID, ID: id})
	if err != nil {
		return domain.Conversation{}, notFound(err)
	}
	return toConversation(r), nil
}

func (t *txStore) CreateConversation(ctx context.Context, c domain.Conversation) (bool, error) {
	n, err := t.q.CreateConversation(ctx, sqlcgen.CreateConversationParams{
		ID: c.ID, BusinessID: c.BusinessID, CustomerPhone: c.CustomerPhone, Status: string(c.Status),
		OpenedAt: c.OpenedAt, LastMessageAt: c.LastMessageAt,
	})
	return n == 1, err
}

func (t *txStore) SaveConversation(ctx context.Context, c domain.Conversation) error {
	return t.q.UpdateConversation(ctx, sqlcgen.UpdateConversationParams{
		BusinessID: c.BusinessID, ID: c.ID, Status: string(c.Status), LastMessageAt: c.LastMessageAt,
		HandedOffAt: optTime(c.HandedOffAt), ClosedAt: optTime(c.ClosedAt), BusyUntil: optTime(c.BusyUntil),
		TakenBy: optUUID(c.TakenBy), TakenByName: optString(c.TakenByName), TakenAt: optTime(c.TakenAt),
		HandoffNotifiedAt: optTime(c.HandoffNotifiedAt),
	})
}

func (t *txStore) InsertInbound(ctx context.Context, m domain.Message) (bool, error) {
	p := sqlcgen.InsertInboundParams{
		ID: m.ID, BusinessID: m.BusinessID, ConversationID: m.ConversationID, Kind: string(m.Kind), Body: m.Body,
		WaMessageID: optString(m.WAMessageID), CreatedAt: m.CreatedAt,
		Media: media(m.Media), TranscriptState: optString(string(m.Transcript)),
	}
	if m.Kind == domain.KindAudio {
		secs := int32(min(max(m.AudioSeconds, 0), math.MaxInt32)) //nolint:gosec // bounded
		p.AudioSeconds = &secs
	}
	n, err := t.q.InsertInbound(ctx, p)
	if err != nil || n == 0 {
		return false, err
	}
	_, err = t.jobs.InsertTx(ctx, t.tx, worker.ProcessArgs{BusinessID: m.BusinessID, ConversationID: m.ConversationID, MessageID: m.ID}, nil)
	return err == nil, err
}

func (t *txStore) ReceivedMessages(ctx context.Context, businessID, conversationID uuid.UUID) ([]domain.Message, error) {
	rows, err := t.q.ReceivedMessages(ctx, sqlcgen.ReceivedMessagesParams{BusinessID: businessID, ConversationID: conversationID})
	if err != nil {
		return nil, err
	}
	return toMessages(rows)
}

// RecentMessages returns the last messages of a conversation, oldest first (the model's history).
func (t *txStore) RecentMessages(ctx context.Context, businessID, conversationID uuid.UUID, limit int) ([]domain.Message, error) {
	rows, err := t.q.RecentMessages(ctx, sqlcgen.RecentMessagesParams{
		BusinessID: businessID, ConversationID: conversationID, Limit: int32(min(max(limit, 0), 200)), //nolint:gosec // bounded above
	})
	if err != nil {
		return nil, err
	}
	slices.Reverse(rows)
	return toMessages(rows)
}

func (t *txStore) CountInboundSince(ctx context.Context, businessID uuid.UUID, phone string, since time.Time) (int, error) {
	n, err := t.q.CountInboundSince(ctx, sqlcgen.CountInboundSinceParams{BusinessID: businessID, CustomerPhone: phone, CreatedAt: since})
	return int(n), err
}

func (t *txStore) AddUsage(ctx context.Context, businessID uuid.UUID, month time.Time, u application.Usage) error {
	return t.q.AddUsage(ctx, sqlcgen.AddUsageParams{
		BusinessID: businessID, Month: pgtype.Date{Time: month, Valid: true},
		Replies: int32(u.Replies), Failures: int32(u.Failures), ToolCalls: int32(u.ToolCalls), //nolint:gosec // per turn: tiny
		InputTokens: u.Tokens.InputTokens, OutputTokens: u.Tokens.OutputTokens,
		CacheReadTokens: u.Tokens.CacheReadTokens, CacheWriteTokens: u.Tokens.CacheWriteTokens,
		Transcriptions: int32(u.Transcriptions), AudioSeconds: int32(u.AudioSeconds), //nolint:gosec // per voice note: tiny
		Messages: int32(u.Messages), //nolint:gosec // per turn: tiny
	})
}

// UsageMessages implements application.Tx (phase PG).
func (t *txStore) UsageMessages(ctx context.Context, businessID uuid.UUID, month time.Time) (int, error) {
	n, err := t.q.UsageMessages(ctx, sqlcgen.UsageMessagesParams{BusinessID: businessID, Month: pgtype.Date{Time: month, Valid: true}})
	return int(n), err
}

// ClaimLimitNotice implements application.Tx (phase PG).
func (t *txStore) ClaimLimitNotice(ctx context.Context, businessID uuid.UUID, month, at time.Time) (bool, error) {
	n, err := t.q.ClaimLimitNotice(ctx, sqlcgen.ClaimLimitNoticeParams{
		BusinessID: businessID, Month: pgtype.Date{Time: month, Valid: true}, LimitNotifiedAt: &at,
	})
	return n > 0, err
}

// FreeLimitNotice implements application.Tx (phase PG).
func (t *txStore) FreeLimitNotice(ctx context.Context, businessID uuid.UUID, month, at time.Time) error {
	return t.q.FreeLimitNotice(ctx, sqlcgen.FreeLimitNoticeParams{
		BusinessID: businessID, Month: pgtype.Date{Time: month, Valid: true}, LimitNotifiedAt: &at,
	})
}

// SaveTranscript implements application.Tx (BOT2a).
func (t *txStore) SaveTranscript(ctx context.Context, m domain.Message) (bool, error) {
	n, err := t.q.SaveTranscript(ctx, sqlcgen.SaveTranscriptParams{
		Body: m.Body, TranscriptState: optString(string(m.Transcript)), BusinessID: m.BusinessID, ID: m.ID,
		AudioSeconds: int32(min(max(m.AudioSeconds, 0), 1<<20)), //nolint:gosec // G115: bounded above
	})
	return n > 0, err
}

// CountTranscribedSince implements application.Tx (BOT2a).
func (t *txStore) CountTranscribedSince(ctx context.Context, businessID uuid.UUID, phone string, since time.Time) (int, error) {
	n, err := t.q.CountTranscribedSince(ctx, sqlcgen.CountTranscribedSinceParams{BusinessID: businessID, CustomerPhone: phone, CreatedAt: since})
	return int(n), err
}

// media is the stored reference of a voice note (NULL without one).
func media(raw json.RawMessage) []byte {
	if len(raw) == 0 {
		return nil
	}
	return raw
}

func (t *txStore) MarkProcessed(ctx context.Context, businessID uuid.UUID, ids []uuid.UUID, at time.Time) error {
	return t.q.MarkProcessed(ctx, sqlcgen.MarkProcessedParams{ProcessedAt: &at, BusinessID: businessID, Ids: ids})
}

func (t *txStore) InsertOutbound(ctx context.Context, m domain.Message) error {
	var buttons []byte
	if len(m.Buttons) > 0 {
		b, err := json.Marshal(m.Buttons)
		if err != nil {
			return err
		}
		buttons = b
	}
	if err := t.q.InsertOutbound(ctx, sqlcgen.InsertOutboundParams{
		ID: m.ID, BusinessID: m.BusinessID, ConversationID: m.ConversationID, Kind: string(m.Kind), Body: m.Body,
		Buttons: buttons, CreatedAt: m.CreatedAt, AuthorUserID: optUUID(m.AuthorUserID), AuthorName: optString(m.AuthorName),
	}); err != nil {
		return err
	}
	_, err := t.jobs.InsertTx(ctx, t.tx, worker.SendArgs{BusinessID: m.BusinessID, ConversationID: m.ConversationID}, nil)
	return err
}

func (t *txStore) LockConversationSending(ctx context.Context, conversationID uuid.UUID) error {
	return t.q.LockConversationSending(ctx, conversationID)
}

func (t *txStore) PendingOutbound(ctx context.Context, businessID, conversationID uuid.UUID) ([]domain.Message, error) {
	rows, err := t.q.PendingOutbound(ctx, sqlcgen.PendingOutboundParams{BusinessID: businessID, ConversationID: conversationID})
	if err != nil {
		return nil, err
	}
	return toMessages(rows)
}

func (t *txStore) SaveOutboundResult(ctx context.Context, m domain.Message) error {
	return t.q.SaveOutboundResult(ctx, sqlcgen.SaveOutboundResultParams{
		BusinessID: m.BusinessID, ID: m.ID, Status: string(m.Status), WaMessageID: optString(m.WAMessageID),
		ErrorCode: optString(m.ErrorCode), SentAt: optTime(m.SentAt),
	})
}

func (t *txStore) CloseIdleConversations(ctx context.Context, now, before time.Time) (int64, error) {
	return t.q.CloseIdleConversations(ctx, sqlcgen.CloseIdleConversationsParams{Now: now, Before: before})
}

func (t *txStore) PurgeMessages(ctx context.Context, before time.Time) (int64, error) {
	n, err := t.q.PurgeMessages(ctx, before)
	if err != nil {
		return 0, err
	}
	if _, err := t.q.PurgeConversations(ctx, before); err != nil {
		return 0, err
	}
	return n, nil
}

func (t *txStore) AppendAudit(ctx context.Context, e *audit.Entry) error {
	return audit.Append(ctx, t.tx, e)
}

// --- conversions -------------------------------------------------------------------------------

func toChannel(r sqlcgen.AssistantChannel) domain.Channel {
	c := domain.Channel{
		BusinessID: r.BusinessID, Provider: domain.Provider(r.Provider), Instance: str(r.Instance),
		PhoneNumberID: str(r.PhoneNumberID), WABAID: str(r.WabaID), Status: domain.ChannelStatus(r.Status), Phone: str(r.Phone),
		Enabled: r.Enabled, LinkedAt: tm(r.LinkedAt), TermsVersion: r.TermsVersion, TermsAcceptedAt: r.TermsAcceptedAt,
		CreatedAt: r.CreatedAt, UpdatedAt: r.UpdatedAt,
	}
	if r.TermsAcceptedBy != nil {
		c.TermsAcceptedBy = *r.TermsAcceptedBy
	}
	return c
}

// provider defaults a channel built without one to Evolution (every channel before BOT7).
func provider(p domain.Provider) domain.Provider {
	if p == "" {
		return domain.ProviderEvolution
	}
	return p
}

func toConversation(r sqlcgen.AssistantConversation) domain.Conversation {
	return domain.Conversation{
		ID: r.ID, BusinessID: r.BusinessID, CustomerPhone: r.CustomerPhone, Status: domain.ConversationStatus(r.Status),
		OpenedAt: r.OpenedAt, LastMessageAt: r.LastMessageAt, HandedOffAt: tm(r.HandedOffAt), ClosedAt: tm(r.ClosedAt),
		BusyUntil: tm(r.BusyUntil), TakenBy: uid(r.TakenBy), TakenByName: str(r.TakenByName), TakenAt: tm(r.TakenAt),
		HandoffNotifiedAt: tm(r.HandoffNotifiedAt),
	}
}

func toMessages(rows []sqlcgen.AssistantMessage) ([]domain.Message, error) {
	out := make([]domain.Message, 0, len(rows))
	for _, r := range rows {
		m := domain.Message{
			ID: r.ID, BusinessID: r.BusinessID, ConversationID: r.ConversationID, Direction: domain.Direction(r.Direction),
			Kind: domain.MessageKind(r.Kind), Body: r.Body, WAMessageID: str(r.WaMessageID), Status: domain.MessageStatus(r.Status),
			ErrorCode: str(r.ErrorCode), CreatedAt: r.CreatedAt, ProcessedAt: tm(r.ProcessedAt), SentAt: tm(r.SentAt),
			AuthorUserID: uid(r.AuthorUserID), AuthorName: str(r.AuthorName),
			Media: json.RawMessage(r.Media), Transcript: domain.TranscriptState(str(r.TranscriptState)),
		}
		if r.AudioSeconds != nil {
			m.AudioSeconds = int(*r.AudioSeconds)
		}
		if len(r.Buttons) > 0 {
			if err := json.Unmarshal(r.Buttons, &m.Buttons); err != nil {
				return nil, err
			}
		}
		out = append(out, m)
	}
	return out, nil
}

// InsertProposal implements application.Tx.
func (t *txStore) InsertProposal(ctx context.Context, p domain.Proposal) error {
	var start *time.Time
	if !p.Start.IsZero() {
		start = &p.Start
	}
	return t.q.InsertProposal(ctx, sqlcgen.InsertProposalParams{
		ID: p.ID, BusinessID: p.BusinessID, ConversationID: p.ConversationID, CustomerPhone: p.CustomerPhone, Kind: string(p.Kind),
		ServiceID: optUUID(p.ServiceID), ProfessionalID: optUUID(p.ProfessionalID), AppointmentID: optUUID(p.AppointmentID),
		StartAt: start, CustomerName: optString(p.CustomerName), Summary: p.Summary, ExpiresAt: p.ExpiresAt, CreatedAt: p.CreatedAt,
		UseLoyaltyReward: p.UseLoyaltyReward, WaitlistDate: pgDate(p.WaitlistDate), WaitlistWindow: optString(p.WaitlistWindow),
	})
}

// ProposalForUpdate implements application.Tx.
func (t *txStore) ProposalForUpdate(ctx context.Context, businessID, id uuid.UUID) (domain.Proposal, error) {
	r, err := t.q.ProposalForUpdate(ctx, sqlcgen.ProposalForUpdateParams{BusinessID: businessID, ID: id})
	if errors.Is(err, pgx.ErrNoRows) {
		return domain.Proposal{}, application.ErrNotFound
	}
	if err != nil {
		return domain.Proposal{}, err
	}
	return domain.Proposal{
		ID: r.ID, BusinessID: r.BusinessID, ConversationID: r.ConversationID, CustomerPhone: r.CustomerPhone, Kind: domain.ProposalKind(r.Kind),
		ServiceID: uid(r.ServiceID), ProfessionalID: uid(r.ProfessionalID), AppointmentID: uid(r.AppointmentID),
		Start: tm(r.StartAt).UTC(), CustomerName: str(r.CustomerName), Summary: r.Summary, ExpiresAt: r.ExpiresAt.UTC(),
		UsedAt: tm(r.UsedAt).UTC(), Result: domain.ProposalResult(str(r.Result)), ErrorCode: str(r.ErrorCode), CreatedAt: r.CreatedAt.UTC(),
		UseLoyaltyReward: r.UseLoyaltyReward, WaitlistDate: dateString(r.WaitlistDate), WaitlistWindow: str(r.WaitlistWindow),
	}, nil
}

// pgDate is a YYYY-MM-DD day ("" or invalid: NULL).
func pgDate(s string) pgtype.Date {
	t, err := time.Parse(time.DateOnly, s)
	if err != nil {
		return pgtype.Date{}
	}
	return pgtype.Date{Time: t, Valid: true}
}

func dateString(d pgtype.Date) string {
	if !d.Valid {
		return ""
	}
	return d.Time.Format(time.DateOnly)
}

// CloseProposal implements application.Tx.
func (t *txStore) CloseProposal(ctx context.Context, p domain.Proposal) error {
	return t.q.CloseProposal(ctx, sqlcgen.CloseProposalParams{
		BusinessID: p.BusinessID, ID: p.ID, UsedAt: optTime(p.UsedAt), Result: optString(string(p.Result)),
		ErrorCode: optString(p.ErrorCode), AppointmentID: optUUID(p.AppointmentID),
	})
}

// ReplaceOpenProposals implements application.Tx.
func (t *txStore) ReplaceOpenProposals(ctx context.Context, businessID, conversationID uuid.UUID, at time.Time) error {
	_, err := t.q.ReplaceOpenProposals(ctx, sqlcgen.ReplaceOpenProposalsParams{BusinessID: businessID, ConversationID: conversationID, UsedAt: &at})
	return err
}

// Savepoint implements application.Tx with a nested transaction (SAVEPOINT).
func (t *txStore) Savepoint(ctx context.Context, fn func(ctx context.Context) error) error {
	sp, err := t.tx.Begin(ctx)
	if err != nil {
		return err
	}
	if err := fn(db.ContextWithTx(ctx, sp)); err != nil {
		if rbErr := sp.Rollback(context.WithoutCancel(ctx)); rbErr != nil {
			return errors.Join(err, rbErr)
		}
		return err
	}
	return sp.Commit(ctx)
}

func uid(id *uuid.UUID) uuid.UUID {
	if id == nil {
		return uuid.Nil
	}
	return *id
}

func optString(s string) *string {
	if s == "" {
		return nil
	}
	return &s
}

func optTime(t time.Time) *time.Time {
	if t.IsZero() {
		return nil
	}
	return &t
}

func optUUID(id uuid.UUID) *uuid.UUID {
	if id == uuid.Nil {
		return nil
	}
	return &id
}

func str(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}

func tm(t *time.Time) time.Time {
	if t == nil {
		return time.Time{}
	}
	return *t
}

// Conversation implements application.Tx.
func (t *txStore) Conversation(ctx context.Context, businessID, id uuid.UUID) (domain.Conversation, error) {
	r, err := t.q.Conversation(ctx, sqlcgen.ConversationParams{BusinessID: businessID, ID: id})
	if err != nil {
		return domain.Conversation{}, notFound(err)
	}
	return toConversation(r), nil
}

// InboxConversations implements application.Tx.
func (t *txStore) InboxConversations(ctx context.Context, businessID uuid.UUID, statuses []domain.ConversationStatus,
	after *application.InboxCursor, limit int,
) ([]application.InboxItem, error) {
	arg := sqlcgen.InboxConversationsParams{BusinessID: businessID, MaxRows: int32(min(max(limit, 1), 500))} //nolint:gosec // bounded
	for _, st := range statuses {
		arg.Statuses = append(arg.Statuses, string(st))
	}
	if after != nil {
		arg.BeforeAt, arg.BeforeID = &after.LastMessageAt, &after.ID
	}
	rows, err := t.q.InboxConversations(ctx, arg)
	if err != nil {
		return nil, err
	}
	out := make([]application.InboxItem, 0, len(rows))
	for _, r := range rows {
		it := application.InboxItem{Conversation: toConversation(sqlcgen.AssistantConversation{
			ID: r.ID, BusinessID: r.BusinessID, CustomerPhone: r.CustomerPhone, Status: r.Status, OpenedAt: r.OpenedAt,
			LastMessageAt: r.LastMessageAt, HandedOffAt: r.HandedOffAt, ClosedAt: r.ClosedAt, BusyUntil: r.BusyUntil,
			TakenBy: r.TakenBy, TakenByName: r.TakenByName, TakenAt: r.TakenAt, HandoffNotifiedAt: r.HandoffNotifiedAt,
		})}
		if r.LastDirection != "" {
			it.Last = domain.Message{Direction: domain.Direction(r.LastDirection), Kind: domain.MessageKind(r.LastKind), Body: r.LastBody}
			it.LastAuthor = it.Last.Author()
			if r.LastByStaff {
				it.LastAuthor = domain.AuthorStaff
			}
		}
		out = append(out, it)
	}
	return out, nil
}

// CountWaiting implements application.Tx.
func (t *txStore) CountWaiting(ctx context.Context, businessID uuid.UUID) (int, error) {
	n, err := t.q.CountWaiting(ctx, businessID)
	return int(n), err
}

// QueueHandoffNotice implements application.Tx.
func (t *txStore) QueueHandoffNotice(ctx context.Context, businessID, conversationID uuid.UUID) error {
	_, err := t.jobs.InsertTx(ctx, t.tx, worker.NotifyArgs{BusinessID: businessID, ConversationID: conversationID}, nil)
	return err
}
