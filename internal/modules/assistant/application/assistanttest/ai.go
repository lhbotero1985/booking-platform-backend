package assistanttest

import (
	"context"
	"encoding/json"
	"slices"
	"sync"
	"time"

	"github.com/google/uuid"

	"github.com/lhbotero1985/booking-platform-backend/internal/modules/assistant/application"
	"github.com/lhbotero1985/booking-platform-backend/internal/modules/assistant/domain"
)

// RecentMessages implements application.Tx (oldest first).
func (t *tx) RecentMessages(_ context.Context, businessID, conversationID uuid.UUID, limit int) ([]domain.Message, error) {
	var out []domain.Message
	for _, m := range t.s.Messages {
		if m.BusinessID == businessID && m.ConversationID == conversationID {
			out = append(out, m)
		}
	}
	slices.SortStableFunc(out, func(a, b domain.Message) int { return a.CreatedAt.Compare(b.CreatedAt) })
	if len(out) > limit {
		out = out[len(out)-limit:]
	}
	return out, nil
}

// CountInboundSince implements application.Tx.
func (t *tx) CountInboundSince(_ context.Context, businessID uuid.UUID, phone string, since time.Time) (int, error) {
	n := 0
	for _, m := range t.s.Messages {
		c, ok := t.s.Conversations[m.ConversationID]
		if ok && m.BusinessID == businessID && c.CustomerPhone == phone && m.Direction == domain.In && !m.CreatedAt.Before(since) {
			n++
		}
	}
	return n, nil
}

// AddUsage implements application.Tx.
func (t *tx) AddUsage(_ context.Context, businessID uuid.UUID, month time.Time, u application.Usage) error {
	k := businessID.String() + "|" + month.Format("2006-01")
	o := t.s.Usage[k]
	t.s.Usage[k] = application.Usage{
		Replies: o.Replies + u.Replies, Failures: o.Failures + u.Failures, ToolCalls: o.ToolCalls + u.ToolCalls,
		Tokens: o.Tokens.Add(u.Tokens),
	}
	return nil
}

// UsageOf returns the usage of a business in a month.
func (s *Store) UsageOf(businessID uuid.UUID, month time.Time) application.Usage {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.Usage[businessID.String()+"|"+month.Format("2006-01")]
}

// ToolCall is a tool the fake model asks for.
type ToolCall struct {
	Name  string
	Input string // JSON
}

// Step is one round of the fake model: tool calls, or (when Calls is empty) the final answer.
type Step struct {
	Calls   []ToolCall
	Text    string
	Refused bool
	Err     error
}

// ToolResult is what a tool returned to the fake model.
type ToolResult struct {
	Name, Result string
	IsError      bool
}

// Model is a scripted application.Model: each Run plays Script from the start.
type Model struct {
	mu      sync.Mutex
	Script  []Step
	Usage   application.ModelUsage // per Run
	Turns   []application.ModelTurn
	Results []ToolResult
	// Before runs at the start of Run (e.g. to change the store while the model "thinks").
	Before func()
}

// Run implements application.Model.
func (m *Model) Run(ctx context.Context, t application.ModelTurn, exec application.ToolExecutor) (application.ModelAnswer, error) {
	m.mu.Lock()
	m.Turns = append(m.Turns, t)
	script, before := m.Script, m.Before
	m.mu.Unlock()
	if before != nil {
		before()
	}
	ans := application.ModelAnswer{Usage: m.Usage}
	for _, st := range script {
		if st.Err != nil {
			return ans, st.Err
		}
		if len(st.Calls) == 0 {
			ans.Text, ans.Refused = st.Text, st.Refused
			return ans, nil
		}
		if ans.ToolRounds >= t.MaxToolRounds {
			return ans, application.ErrModelUnavailable
		}
		ans.ToolRounds++
		for _, c := range st.Calls {
			res, isErr := exec(ctx, c.Name, json.RawMessage(c.Input))
			m.mu.Lock()
			m.Results = append(m.Results, ToolResult{Name: c.Name, Result: res, IsError: isErr})
			m.mu.Unlock()
		}
	}
	return ans, application.ErrModelUnavailable
}

// LastTurn returns the last turn the model was asked.
func (m *Model) LastTurn() application.ModelTurn {
	m.mu.Lock()
	defer m.mu.Unlock()
	if len(m.Turns) == 0 {
		return application.ModelTurn{}
	}
	return m.Turns[len(m.Turns)-1]
}

// Knowledge is an in-memory application.Knowledge.
type Knowledge struct {
	Profiles  map[uuid.UUID]application.BusinessProfile
	Catalogs  map[uuid.UUID]application.Catalog
	Customers map[string]application.Customer // key: business|phone
	// Slots: key business|service|professional|date → starts (UTC).
	Slots map[string][]time.Time
	// Window: last bookable date (YYYY-MM-DD) per business; later dates are outside the window.
	Window map[uuid.UUID]string
	Err    error
}

// NewKnowledge returns an empty knowledge.
func NewKnowledge() *Knowledge {
	return &Knowledge{
		Profiles: map[uuid.UUID]application.BusinessProfile{}, Catalogs: map[uuid.UUID]application.Catalog{},
		Customers: map[string]application.Customer{}, Slots: map[string][]time.Time{}, Window: map[uuid.UUID]string{},
	}
}

// SlotKey is the key of Knowledge.Slots.
func SlotKey(businessID, serviceID, professionalID uuid.UUID, date string) string {
	return businessID.String() + "|" + serviceID.String() + "|" + professionalID.String() + "|" + date
}

// Profile implements application.Knowledge.
func (k *Knowledge) Profile(_ context.Context, businessID uuid.UUID) (application.BusinessProfile, error) {
	if k.Err != nil {
		return application.BusinessProfile{}, k.Err
	}
	p, ok := k.Profiles[businessID]
	if !ok {
		return p, application.ErrNotFound
	}
	return p, nil
}

// Catalog implements application.Knowledge.
func (k *Knowledge) Catalog(_ context.Context, businessID uuid.UUID) (application.Catalog, error) {
	return k.Catalogs[businessID], k.Err
}

// DaySlots implements application.Knowledge.
func (k *Knowledge) DaySlots(_ context.Context, businessID, serviceID, professionalID uuid.UUID, date string) ([]time.Time, error) {
	if k.Err != nil {
		return nil, k.Err
	}
	if w, ok := k.Window[businessID]; ok && date > w {
		return nil, application.ErrOutsideWindow
	}
	return k.Slots[SlotKey(businessID, serviceID, professionalID, date)], nil
}

// Customer implements application.Knowledge.
func (k *Knowledge) Customer(_ context.Context, businessID uuid.UUID, phone string) (application.Customer, error) {
	c, ok := k.Customers[key(businessID, phone)]
	if !ok {
		return c, application.ErrNotFound
	}
	return c, nil
}
