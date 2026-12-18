package httpapi

import (
	"context"
	"encoding/base64"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/lhbotero1985/booking-platform-backend/internal/modules/assistant/application"
	"github.com/lhbotero1985/booking-platform-backend/internal/modules/assistant/domain"
	"github.com/lhbotero1985/booking-platform-backend/internal/modules/identity/contract"
	"github.com/lhbotero1985/booking-platform-backend/internal/platform/httpx"
)

// Problem codes of the inbox (BOT4).
const (
	CodeConversationClosed   = "CONVERSATION_CLOSED"
	CodeConversationTaken    = "CONVERSATION_TAKEN"
	CodeConversationNotTaken = "CONVERSATION_NOT_TAKEN"
	CodeCustomerOptedOut     = "CUSTOMER_OPTED_OUT"
	// CodeWindowClosed: a Meta number writes only within 24 h of the customer's last message.
	CodeWindowClosed          = "WINDOW_CLOSED"
	inboxBase                 = "/api/v1/business/{businessId}/assistant/conversations"
	inboxConversationSegments = inboxBase + "/{conversationId}"
)

// Inbox is the part of the application the team's inbox uses.
type Inbox interface {
	Inbox(ctx context.Context, p contract.Principal, businessID uuid.UUID, q application.InboxQuery) (application.InboxPage, error)
	InboxConversation(ctx context.Context, p contract.Principal, businessID, id uuid.UUID) (application.ConversationView, error)
	TakeConversation(ctx context.Context, p contract.Principal, businessID, id uuid.UUID, force bool) (domain.Conversation, error)
	ReplyConversation(ctx context.Context, p contract.Principal, businessID, id uuid.UUID, text string) (domain.Message, error)
	ReleaseConversation(ctx context.Context, p contract.Principal, businessID, id uuid.UUID) (domain.Conversation, error)
}

func (h *Handler) inboxRoutes(rt *httpx.Router) {
	auth := func(f http.HandlerFunc) http.Handler { return h.requireAuth(f) }
	rt.Handle("GET "+inboxBase, auth(h.listConversations))
	rt.Handle("GET "+inboxConversationSegments, auth(h.getConversation))
	rt.Handle("POST "+inboxConversationSegments+"/take", auth(h.takeConversation))
	rt.Handle("POST "+inboxConversationSegments+"/messages", auth(h.replyConversation))
	rt.Handle("POST "+inboxConversationSegments+"/release", auth(h.releaseConversation))
}

type takenByDTO struct {
	UserID uuid.UUID `json:"userId"`
	Name   string    `json:"name"`
	At     time.Time `json:"at"`
}

type lastMessageDTO struct {
	Author string    `json:"author"` // CUSTOMER, ASSISTANT or STAFF
	Kind   string    `json:"kind"`
	Text   string    `json:"text"`
	At     time.Time `json:"at"`
}

type conversationDTO struct {
	ID            uuid.UUID       `json:"id"`
	CustomerPhone string          `json:"customerPhone"`
	Status        string          `json:"status"` // BOT, HUMAN or CLOSED
	Waiting       bool            `json:"waiting"`
	TakenBy       *takenByDTO     `json:"takenBy"`
	HandedOffAt   *time.Time      `json:"handedOffAt"`
	OpenedAt      time.Time       `json:"openedAt"`
	LastMessageAt time.Time       `json:"lastMessageAt"`
	ClosedAt      *time.Time      `json:"closedAt"`
	LastMessage   *lastMessageDTO `json:"lastMessage,omitempty"`
}

func optTime(t time.Time) *time.Time {
	if t.IsZero() {
		return nil
	}
	return &t
}

func toConversationDTO(c domain.Conversation) conversationDTO {
	d := conversationDTO{
		ID: c.ID, CustomerPhone: c.CustomerPhone, Status: string(c.Status), Waiting: c.Waiting(),
		HandedOffAt: optTime(c.HandedOffAt), OpenedAt: c.OpenedAt, LastMessageAt: c.LastMessageAt, ClosedAt: optTime(c.ClosedAt),
	}
	if c.TakenBy != uuid.Nil {
		d.TakenBy = &takenByDTO{UserID: c.TakenBy, Name: c.TakenByName, At: c.TakenAt}
	}
	return d
}

type inboxDTO struct {
	Items      []conversationDTO `json:"items"`
	NextCursor *string           `json:"nextCursor"`
	Waiting    int               `json:"waiting"`
}

// encodeCursor and decodeCursor keep the page's end opaque: "<unix nanos>_<id>" in base64url.
func encodeCursor(c application.InboxCursor) string {
	return base64.RawURLEncoding.EncodeToString([]byte(strconv.FormatInt(c.LastMessageAt.UnixNano(), 10) + "_" + c.ID.String()))
}

func decodeCursor(s string) (*application.InboxCursor, bool) {
	raw, err := base64.RawURLEncoding.DecodeString(s)
	if err != nil {
		return nil, false
	}
	at, id, ok := strings.Cut(string(raw), "_")
	if !ok {
		return nil, false
	}
	n, err := strconv.ParseInt(at, 10, 64)
	if err != nil {
		return nil, false
	}
	u, err := uuid.Parse(id)
	if err != nil {
		return nil, false
	}
	return &application.InboxCursor{LastMessageAt: time.Unix(0, n).UTC(), ID: u}, true
}

func invalidField(w http.ResponseWriter, r *http.Request, field, code string) {
	p := httpx.NewProblem(http.StatusBadRequest, httpx.CodeInvalidRequest, "one or more fields are invalid")
	p.Errors = []httpx.FieldError{{Field: field, Message: code}}
	httpx.WriteProblem(w, r, p)
}

func (h *Handler) listConversations(w http.ResponseWriter, r *http.Request) {
	id, ok := businessIDParam(r)
	if !ok {
		notFound(w, r)
		return
	}
	q := application.InboxQuery{Status: strings.ToUpper(r.URL.Query().Get("status"))}
	if c := r.URL.Query().Get("cursor"); c != "" {
		if q.After, ok = decodeCursor(c); !ok {
			invalidField(w, r, "cursor", application.CodeInvalidCursor)
			return
		}
	}
	if l := r.URL.Query().Get("limit"); l != "" {
		n, err := strconv.Atoi(l)
		if err != nil || n < 1 {
			invalidField(w, r, "limit", httpx.CodeInvalidRequest)
			return
		}
		q.Limit = n
	}
	p, _ := contract.PrincipalFrom(r.Context())
	page, err := h.inbox.Inbox(r.Context(), p, id, q)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	out := inboxDTO{Items: make([]conversationDTO, 0, len(page.Items)), Waiting: page.Waiting}
	for _, it := range page.Items {
		d := toConversationDTO(it.Conversation)
		if it.Last.Direction != "" {
			d.LastMessage = &lastMessageDTO{Author: string(it.LastAuthor), Kind: string(it.Last.Kind), Text: it.Last.Body, At: it.Conversation.LastMessageAt}
		}
		out.Items = append(out.Items, d)
	}
	if page.Next != nil {
		c := encodeCursor(*page.Next)
		out.NextCursor = &c
	}
	w.Header().Set("Cache-Control", "no-store")
	httpx.WriteJSON(w, http.StatusOK, out)
}

type messageDTO struct {
	ID         uuid.UUID  `json:"id"`
	Direction  string     `json:"direction"` // IN or OUT
	Author     string     `json:"author"`    // CUSTOMER, ASSISTANT or STAFF
	AuthorName *string    `json:"authorName"`
	Kind       string     `json:"kind"`
	Text       string     `json:"text"`
	Buttons    []string   `json:"buttons"`
	Status     string     `json:"status"` // RECEIVED/PROCESSED (IN); PENDING/SENT/FAILED (OUT)
	CreatedAt  time.Time  `json:"createdAt"`
	SentAt     *time.Time `json:"sentAt"`
	// Voice notes (BOT2a): text is the transcript; transcript says how it went.
	Transcript   *string `json:"transcript"`
	AudioSeconds *int    `json:"audioSeconds"`
}

func toMessageDTO(m domain.Message) messageDTO {
	d := messageDTO{
		ID: m.ID, Direction: string(m.Direction), Author: string(m.Author()), Kind: string(m.Kind), Text: m.Body,
		Buttons: []string{}, Status: string(m.Status), CreatedAt: m.CreatedAt, SentAt: optTime(m.SentAt),
	}
	if m.Direction == domain.In && m.Kind == domain.KindButton {
		d.Text = domain.ButtonText(m.Body)
	}
	if m.AuthorName != "" {
		d.AuthorName = &m.AuthorName
	}
	for _, b := range m.Buttons {
		d.Buttons = append(d.Buttons, b.Label)
	}
	if m.Kind == domain.KindAudio {
		st, secs := string(m.Transcript), m.AudioSeconds
		if st == "" {
			st = string(domain.TranscriptSkipped) // received before BOT2a
		}
		d.Transcript, d.AudioSeconds = &st, &secs
	}
	return d
}

type conversationDetailDTO struct {
	conversationDTO
	OptedOut bool         `json:"optedOut"`
	Messages []messageDTO `json:"messages"`
}

func conversationIDParam(r *http.Request) (uuid.UUID, uuid.UUID, bool) {
	b, ok := businessIDParam(r)
	if !ok {
		return uuid.Nil, uuid.Nil, false
	}
	c, err := uuid.Parse(r.PathValue("conversationId"))
	return b, c, err == nil && c != uuid.Nil
}

func (h *Handler) getConversation(w http.ResponseWriter, r *http.Request) {
	biz, id, ok := conversationIDParam(r)
	if !ok {
		notFound(w, r)
		return
	}
	p, _ := contract.PrincipalFrom(r.Context())
	v, err := h.inbox.InboxConversation(r.Context(), p, biz, id)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	out := conversationDetailDTO{conversationDTO: toConversationDTO(v.Conversation), OptedOut: v.OptedOut, Messages: make([]messageDTO, 0, len(v.Messages))}
	for _, m := range v.Messages {
		out.Messages = append(out.Messages, toMessageDTO(m))
	}
	w.Header().Set("Cache-Control", "no-store")
	httpx.WriteJSON(w, http.StatusOK, out)
}

type takeRequest struct {
	Force bool `json:"force"`
}

func (h *Handler) takeConversation(w http.ResponseWriter, r *http.Request) {
	biz, id, ok := conversationIDParam(r)
	if !ok {
		notFound(w, r)
		return
	}
	var in takeRequest
	if r.ContentLength != 0 && !httpx.DecodeJSON(w, r, &in) {
		return
	}
	p, _ := contract.PrincipalFrom(r.Context())
	c, err := h.inbox.TakeConversation(r.Context(), p, biz, id, in.Force)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, toConversationDTO(c))
}

type replyRequest struct {
	Text string `json:"text"`
}

func (h *Handler) replyConversation(w http.ResponseWriter, r *http.Request) {
	biz, id, ok := conversationIDParam(r)
	if !ok {
		notFound(w, r)
		return
	}
	var in replyRequest
	if !httpx.DecodeJSON(w, r, &in) {
		return
	}
	p, _ := contract.PrincipalFrom(r.Context())
	m, err := h.inbox.ReplyConversation(r.Context(), p, biz, id, in.Text)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	httpx.WriteJSON(w, http.StatusCreated, toMessageDTO(m))
}

func (h *Handler) releaseConversation(w http.ResponseWriter, r *http.Request) {
	biz, id, ok := conversationIDParam(r)
	if !ok {
		notFound(w, r)
		return
	}
	p, _ := contract.PrincipalFrom(r.Context())
	c, err := h.inbox.ReleaseConversation(r.Context(), p, biz, id)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, toConversationDTO(c))
}
