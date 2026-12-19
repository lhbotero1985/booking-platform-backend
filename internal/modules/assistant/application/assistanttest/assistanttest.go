// Package assistanttest provides in-memory fakes of the assistant's ports for tests: the store
// (one lock for the whole store, like a serializable database) and the WhatsApp gateway.
package assistanttest

import (
	"context"
	"errors"
	"maps"
	"slices"
	"sort"
	"sync"
	"time"

	"github.com/google/uuid"

	"github.com/lhbotero1985/booking-platform-backend/internal/modules/assistant/application"
	"github.com/lhbotero1985/booking-platform-backend/internal/modules/assistant/domain"
	"github.com/lhbotero1985/booking-platform-backend/internal/platform/audit"
)

// Job is a job the store queued.
type Job struct {
	Kind                       string // "process" or "send"
	BusinessID, ConversationID uuid.UUID
}

// Store is an in-memory application.Store.
type Store struct {
	mu            sync.Mutex
	Channels      map[uuid.UUID]domain.Channel
	Contacts      map[string]domain.Contact // key: business|phone
	Conversations map[uuid.UUID]domain.Conversation
	Messages      []domain.Message
	Audits        []*audit.Entry
	Jobs          []Job
	Usage         map[string]application.Usage // key: business|2006-01
	LimitNotices  map[string]time.Time         // key: business|2006-01 (phase PG)
	Proposals     map[uuid.UUID]domain.Proposal
	// Credentials are the sealed Meta credentials of the businesses (BOT7 M4).
	Credentials map[uuid.UUID]application.MetaCredentials
}

// NewStore returns an empty store.
func NewStore() *Store {
	return &Store{
		Channels: map[uuid.UUID]domain.Channel{}, Contacts: map[string]domain.Contact{},
		Conversations: map[uuid.UUID]domain.Conversation{}, Usage: map[string]application.Usage{}, LimitNotices: map[string]time.Time{},
		Proposals: map[uuid.UUID]domain.Proposal{}, Credentials: map[uuid.UUID]application.MetaCredentials{},
	}
}

// WithinTx implements application.Store: the changes apply only when fn succeeds.
func (s *Store) WithinTx(_ context.Context, fn func(tx application.Tx) error) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	snap := s.copy()
	if err := fn(&tx{s: s}); err != nil {
		s.restore(snap)
		return err
	}
	return nil
}

type snapshot struct {
	channels      map[uuid.UUID]domain.Channel
	contacts      map[string]domain.Contact
	conversations map[uuid.UUID]domain.Conversation
	messages      []domain.Message
	audits        int
	jobs          int
	usage         map[string]application.Usage
	proposals     map[uuid.UUID]domain.Proposal
	credentials   map[uuid.UUID]application.MetaCredentials
}

func (s *Store) copy() snapshot {
	sn := snapshot{
		channels: map[uuid.UUID]domain.Channel{}, contacts: map[string]domain.Contact{},
		conversations: map[uuid.UUID]domain.Conversation{}, messages: slices.Clone(s.Messages),
		audits: len(s.Audits), jobs: len(s.Jobs), usage: maps.Clone(s.Usage), proposals: maps.Clone(s.Proposals),
		credentials: maps.Clone(s.Credentials),
	}
	for k, v := range s.Channels {
		sn.channels[k] = v
	}
	for k, v := range s.Contacts {
		sn.contacts[k] = v
	}
	for k, v := range s.Conversations {
		sn.conversations[k] = v
	}
	return sn
}

func (s *Store) restore(sn snapshot) {
	s.Channels, s.Contacts, s.Conversations, s.Messages = sn.channels, sn.contacts, sn.conversations, sn.messages
	s.Audits, s.Jobs, s.Usage = s.Audits[:sn.audits], s.Jobs[:sn.jobs], sn.usage
	s.Proposals, s.Credentials = sn.proposals, sn.credentials
}

// Outbound returns the outbound messages of a business, oldest first.
func (s *Store) Outbound(businessID uuid.UUID) []domain.Message {
	s.mu.Lock()
	defer s.mu.Unlock()
	var out []domain.Message
	for _, m := range s.Messages {
		if m.BusinessID == businessID && m.Direction == domain.Out {
			out = append(out, m)
		}
	}
	return out
}

// TakeJobs returns the queued jobs and empties the queue.
func (s *Store) TakeJobs() []Job {
	s.mu.Lock()
	defer s.mu.Unlock()
	j := s.Jobs
	s.Jobs = nil
	return j
}

type tx struct{ s *Store }

func key(businessID uuid.UUID, phone string) string { return businessID.String() + "|" + phone }

func (t *tx) LockCapacity(context.Context) error { return nil }

func (t *tx) CountActiveChannels(context.Context) (int, error) {
	n := 0
	for _, c := range t.s.Channels {
		if c.Active() && c.Evolution() {
			n++
		}
	}
	return n, nil
}

func (t *tx) ChannelByPhoneNumberID(_ context.Context, phoneNumberID string) (domain.Channel, error) {
	for _, c := range t.s.Channels {
		if c.Provider == domain.ProviderMeta && c.PhoneNumberID == phoneNumberID && c.Active() {
			return c, nil
		}
	}
	return domain.Channel{}, application.ErrNotFound
}

// MetaCredentials implements application.Tx.
func (t *tx) MetaCredentials(_ context.Context, businessID uuid.UUID) (application.MetaCredentials, error) {
	c, ok := t.s.Credentials[businessID]
	if !ok {
		return application.MetaCredentials{}, application.ErrNotFound
	}
	return c, nil
}

// SaveMetaCredentials implements application.Tx.
func (t *tx) SaveMetaCredentials(_ context.Context, c application.MetaCredentials) error {
	if _, ok := t.s.Channels[c.BusinessID]; !ok {
		return errors.New("assistanttest: credentials of a business without a channel")
	}
	t.s.Credentials[c.BusinessID] = c
	return nil
}

// DeleteMetaCredentials implements application.Tx.
func (t *tx) DeleteMetaCredentials(_ context.Context, businessID uuid.UUID) error {
	delete(t.s.Credentials, businessID)
	return nil
}

func (t *tx) ActiveChannels(context.Context) ([]domain.Channel, error) {
	var out []domain.Channel
	for _, c := range t.s.Channels {
		if c.Active() {
			out = append(out, c)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].BusinessID.String() < out[j].BusinessID.String() })
	return out, nil
}

func (t *tx) Channel(_ context.Context, businessID uuid.UUID) (domain.Channel, error) {
	c, ok := t.s.Channels[businessID]
	if !ok {
		return domain.Channel{}, application.ErrNotFound
	}
	return c, nil
}

func (t *tx) ChannelForUpdate(ctx context.Context, businessID uuid.UUID) (domain.Channel, error) {
	return t.Channel(ctx, businessID)
}

func (t *tx) SaveChannel(_ context.Context, c domain.Channel) error {
	for id, o := range t.s.Channels {
		if id != c.BusinessID && c.Instance != "" && o.Instance == c.Instance {
			return errors.New("duplicate instance")
		}
		// A Meta number is unique among the active channels (migration 00064).
		if id != c.BusinessID && c.PhoneNumberID != "" && o.PhoneNumberID == c.PhoneNumberID && o.Active() && c.Active() {
			return errors.New("duplicate phone number id")
		}
	}
	t.s.Channels[c.BusinessID] = c
	return nil
}

func (t *tx) ContactForUpdate(_ context.Context, businessID uuid.UUID, phone string) (domain.Contact, error) {
	c, ok := t.s.Contacts[key(businessID, phone)]
	if !ok {
		return domain.Contact{}, application.ErrNotFound
	}
	return c, nil
}

func (t *tx) SaveContact(_ context.Context, c domain.Contact) error {
	t.s.Contacts[key(c.BusinessID, c.Phone)] = c
	return nil
}

func (t *tx) OpenConversationForUpdate(_ context.Context, businessID uuid.UUID, phone string) (domain.Conversation, error) {
	for _, c := range t.s.Conversations {
		if c.BusinessID == businessID && c.CustomerPhone == phone && c.Status != domain.ConversationClosed {
			return c, nil
		}
	}
	return domain.Conversation{}, application.ErrNotFound
}

func (t *tx) ConversationForUpdate(_ context.Context, businessID, id uuid.UUID) (domain.Conversation, error) {
	c, ok := t.s.Conversations[id]
	if !ok || c.BusinessID != businessID {
		return domain.Conversation{}, application.ErrNotFound
	}
	return c, nil
}

func (t *tx) CreateConversation(ctx context.Context, c domain.Conversation) (bool, error) {
	if _, err := t.OpenConversationForUpdate(ctx, c.BusinessID, c.CustomerPhone); err == nil {
		return false, nil
	}
	t.s.Conversations[c.ID] = c
	return true, nil
}

func (t *tx) SaveConversation(_ context.Context, c domain.Conversation) error {
	if o, ok := t.s.Conversations[c.ID]; !ok || o.BusinessID != c.BusinessID {
		return nil
	}
	t.s.Conversations[c.ID] = c
	return nil
}

func (t *tx) InsertInbound(_ context.Context, m domain.Message) (bool, error) {
	for _, o := range t.s.Messages {
		if o.Direction == domain.In && o.BusinessID == m.BusinessID && o.WAMessageID == m.WAMessageID {
			return false, nil
		}
	}
	t.s.Messages = append(t.s.Messages, m)
	t.s.Jobs = append(t.s.Jobs, Job{Kind: "process", BusinessID: m.BusinessID, ConversationID: m.ConversationID})
	return true, nil
}

func (t *tx) ReceivedMessages(_ context.Context, businessID, conversationID uuid.UUID) ([]domain.Message, error) {
	var out []domain.Message
	for _, m := range t.s.Messages {
		if m.BusinessID == businessID && m.ConversationID == conversationID && m.Direction == domain.In && m.Status == domain.StatusReceived {
			out = append(out, m)
		}
	}
	return out, nil
}

func (t *tx) MarkProcessed(_ context.Context, businessID uuid.UUID, ids []uuid.UUID, at time.Time) error {
	for i, m := range t.s.Messages {
		if m.BusinessID == businessID && slices.Contains(ids, m.ID) {
			t.s.Messages[i].Status, t.s.Messages[i].ProcessedAt = domain.StatusProcessed, at
			t.s.Messages[i].Media = nil
			if m.Transcript == domain.TranscriptPending {
				t.s.Messages[i].Transcript = domain.TranscriptSkipped
			}
		}
	}
	return nil
}

func (t *tx) InsertOutbound(_ context.Context, m domain.Message) error {
	t.s.Messages = append(t.s.Messages, m)
	t.s.Jobs = append(t.s.Jobs, Job{Kind: "send", BusinessID: m.BusinessID, ConversationID: m.ConversationID})
	return nil
}

func (t *tx) LockConversationSending(context.Context, uuid.UUID) error { return nil }

func (t *tx) PendingOutbound(_ context.Context, businessID, conversationID uuid.UUID) ([]domain.Message, error) {
	var out []domain.Message
	for _, m := range t.s.Messages {
		if m.BusinessID == businessID && m.ConversationID == conversationID && m.Direction == domain.Out && m.Status == domain.StatusPending {
			out = append(out, m)
		}
	}
	return out, nil
}

func (t *tx) SaveOutboundResult(_ context.Context, m domain.Message) error {
	for i, o := range t.s.Messages {
		if o.ID == m.ID && o.BusinessID == m.BusinessID {
			t.s.Messages[i].Status, t.s.Messages[i].WAMessageID = m.Status, m.WAMessageID
			t.s.Messages[i].ErrorCode, t.s.Messages[i].SentAt = m.ErrorCode, m.SentAt
		}
	}
	return nil
}

func (t *tx) CloseIdleConversations(_ context.Context, now, before time.Time) (int64, error) {
	var n int64
	for id, c := range t.s.Conversations {
		if c.Status != domain.ConversationClosed && c.LastMessageAt.Before(before) {
			c.Status, c.ClosedAt = domain.ConversationClosed, now
			t.s.Conversations[id] = c
			n++
		}
	}
	return n, nil
}

func (t *tx) PurgeMessages(_ context.Context, before time.Time) (int64, error) {
	var kept []domain.Message
	var n int64
	for _, m := range t.s.Messages {
		if m.CreatedAt.Before(before) {
			n++
			continue
		}
		kept = append(kept, m)
	}
	t.s.Messages = kept
	return n, nil
}

func (t *tx) AppendAudit(_ context.Context, e *audit.Entry) error {
	t.s.Audits = append(t.s.Audits, e)
	return nil
}

// Sent is a message the fake gateway sent.
type Sent struct {
	Instance, To, Title, Text, Footer string
	Buttons                           []domain.Button
}

// GatewayError is an error of the fake gateway.
type GatewayError struct {
	Code      string
	Permanent bool
}

func (e *GatewayError) Error() string { return "gateway: " + e.Code }

// Gateway is an in-memory application.Gateway.
type Gateway struct {
	mu        sync.Mutex
	Instances map[string]application.GatewayInstance
	Webhooks  map[string]int // name → times set
	Deleted   []string
	Sent      []Sent
	// Downloads are the instances voice notes were downloaded from (BOT2a).
	Downloads []string
	// AudioSeconds is the length the downloaded audios report (Meta's case: 0 in the event).
	AudioSeconds int
	// Fail, when set, is returned by the calls named by its key ("create", "connect", "text",
	// "buttons", "fetch", "list", "reset").
	Fail map[string]error
	// Connects, Logouts and Resets count the calls to Connect, Logout and ResetInstance, by
	// instance.
	Connects, Logouts, Resets map[string]int
	// sessions holds the number a connecting instance started with ("" for a QR): like
	// Evolution, a session started for a QR gives no pairing code until it is started again.
	sessions map[string]string
	// stuck marks the instances logged out: like Evolution, they never reconnect by themselves
	// until deleted (found on QA, 2026-12-17).
	stuck map[string]bool
}

// NewGateway returns an empty gateway.
func NewGateway() *Gateway {
	return &Gateway{Instances: map[string]application.GatewayInstance{}, Webhooks: map[string]int{}, Fail: map[string]error{},
		Connects: map[string]int{}, Logouts: map[string]int{}, Resets: map[string]int{}, sessions: map[string]string{},
		stuck: map[string]bool{}}
}

// Open marks an instance as linked to phone.
func (g *Gateway) Open(name, phone string) {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.Instances[name] = application.GatewayInstance{Name: name, State: domain.GatewayOpen, Phone: phone}
}

// Close marks an instance as closed with its session kept, as Evolution leaves it when it does
// not reconnect after WhatsApp asks for a restart (code 515) right after the pairing.
func (g *Gateway) Close(name string) {
	g.mu.Lock()
	defer g.mu.Unlock()
	in := g.Instances[name]
	in.State = domain.GatewayClose
	g.Instances[name] = in
}

// Drop is WhatsApp closing a linked instance's connection, as it does now and then: Evolution
// reconnects it by itself, except an instance it logged out, which stays closed.
func (g *Gateway) Drop(name string) {
	g.mu.Lock()
	defer g.mu.Unlock()
	if in, ok := g.Instances[name]; ok && g.stuck[name] {
		in.State = domain.GatewayClose
		g.Instances[name] = in
	}
}

// Messages returns what was sent.
func (g *Gateway) Messages() []Sent {
	g.mu.Lock()
	defer g.mu.Unlock()
	return slices.Clone(g.Sent)
}

// CreateInstance creates the instance, or fails like Evolution when it exists.
func (g *Gateway) CreateInstance(_ context.Context, name string) error {
	g.mu.Lock()
	defer g.mu.Unlock()
	if err := g.Fail["create"]; err != nil {
		return err
	}
	if _, ok := g.Instances[name]; !ok {
		g.Instances[name] = application.GatewayInstance{Name: name, State: domain.GatewayClose}
	}
	return nil
}

// Connect returns a fake QR and pairing code.
func (g *Gateway) Connect(_ context.Context, name, number string) (application.GatewayLink, error) {
	g.mu.Lock()
	defer g.mu.Unlock()
	if err := g.Fail["connect"]; err != nil {
		return application.GatewayLink{}, err
	}
	g.Connects[name]++
	in := g.Instances[name]
	if in.State == domain.GatewayOpen {
		return application.GatewayLink{}, nil // linked: neither QR nor code
	}
	if in.State != domain.GatewayConnecting {
		g.sessions[name] = number
	}
	in.State = domain.GatewayConnecting
	g.Instances[name] = in
	l := application.GatewayLink{QR: "data:image/png;base64,QR"}
	if g.sessions[name] != "" {
		l.PairingCode = "ABCD1234"
	}
	return l, nil
}

// FetchInstance returns the instance state and phone.
func (g *Gateway) FetchInstance(_ context.Context, name string) (application.GatewayInstance, error) {
	g.mu.Lock()
	defer g.mu.Unlock()
	if err := g.Fail["fetch"]; err != nil {
		return application.GatewayInstance{}, err
	}
	in, ok := g.Instances[name]
	if !ok {
		return application.GatewayInstance{}, application.ErrNotFound
	}
	return in, nil
}

// ListInstances returns every instance.
func (g *Gateway) ListInstances(context.Context) ([]application.GatewayInstance, error) {
	g.mu.Lock()
	defer g.mu.Unlock()
	if err := g.Fail["list"]; err != nil {
		return nil, err
	}
	var out []application.GatewayInstance
	for _, in := range g.Instances {
		out = append(out, in)
	}
	return out, nil
}

// SetWebhook records the webhook of the instance.
func (g *Gateway) SetWebhook(_ context.Context, name string) error {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.Webhooks[name]++
	return nil
}

// Logout unlinks the number of the instance.
func (g *Gateway) Logout(_ context.Context, name string) error {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.Logouts[name]++
	g.stuck[name] = true
	delete(g.sessions, name)
	if in, ok := g.Instances[name]; ok {
		in.State, in.Phone = domain.GatewayClose, ""
		g.Instances[name] = in
	}
	return nil
}

// DeleteInstance removes the instance.
func (g *Gateway) DeleteInstance(_ context.Context, name string) error {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.remove(name)
	g.Deleted = append(g.Deleted, name)
	return nil
}

// ResetInstance deletes the instance and creates it again, empty.
func (g *Gateway) ResetInstance(_ context.Context, name string) error {
	g.mu.Lock()
	defer g.mu.Unlock()
	if err := g.Fail["reset"]; err != nil {
		return err
	}
	g.Resets[name]++
	g.remove(name)
	g.Instances[name] = application.GatewayInstance{Name: name, State: domain.GatewayClose}
	return nil
}

func (g *Gateway) remove(name string) {
	delete(g.Instances, name)
	delete(g.sessions, name)
	delete(g.stuck, name)
	delete(g.Webhooks, name)
}

// SendText records a text message.
func (g *Gateway) SendText(_ context.Context, name, to, text string) (string, error) {
	g.mu.Lock()
	defer g.mu.Unlock()
	if err := g.Fail["text"]; err != nil {
		return "", err
	}
	g.Sent = append(g.Sent, Sent{Instance: name, To: to, Text: text})
	return uuid.NewString(), nil
}

// SendButtons records a message with buttons.
func (g *Gateway) SendButtons(_ context.Context, name, to, title, text, footer string, buttons []domain.Button) (string, error) {
	g.mu.Lock()
	defer g.mu.Unlock()
	if err := g.Fail["buttons"]; err != nil {
		return "", err
	}
	g.Sent = append(g.Sent, Sent{Instance: name, To: to, Title: title, Text: text, Footer: footer, Buttons: buttons})
	return uuid.NewString(), nil
}

// Permanent reports whether err is a permanent GatewayError.
func (g *Gateway) Permanent(err error) bool {
	var e *GatewayError
	return errors.As(err, &e) && e.Permanent
}

// Code returns the code of a GatewayError.
func (g *Gateway) Code(err error) string {
	var e *GatewayError
	if errors.As(err, &e) {
		return e.Code
	}
	return "ERROR"
}

// Businesses is an in-memory application.Businesses.
type Businesses map[uuid.UUID]application.BusinessInfo

// BusinessInfo implements application.Businesses.
func (b Businesses) BusinessInfo(_ context.Context, id uuid.UUID) (application.BusinessInfo, error) {
	info, ok := b[id]
	if !ok {
		return application.BusinessInfo{}, application.ErrNotFound
	}
	return info, nil
}
