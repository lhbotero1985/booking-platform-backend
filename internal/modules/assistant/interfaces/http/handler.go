// Package httpapi exposes the WhatsApp assistant (BOT1, ADR-0039, ADR-0040): the business's
// number for its team (the owner links, switches and unlinks it), the team's inbox (BOT4) and the
// internal webhook where Evolution posts the events of the businesses' instances.
package httpapi

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"time"

	"github.com/google/uuid"

	"github.com/lhbotero1985/booking-platform-backend/internal/modules/assistant/application"
	"github.com/lhbotero1985/booking-platform-backend/internal/modules/assistant/domain"
	"github.com/lhbotero1985/booking-platform-backend/internal/modules/identity/contract"
	"github.com/lhbotero1985/booking-platform-backend/internal/platform/httpx"
)

// Problem codes of this module.
const (
	CodeDisabled = "ASSISTANT_DISABLED"
	// CodePlanFeatureUnavailable: the plan of the business does not include the assistant (phase PG).
	CodePlanFeatureUnavailable = "PLAN_FEATURE_UNAVAILABLE"
	CodeAlreadyLinked          = "ASSISTANT_ALREADY_LINKED"
	CodeNotLinked              = "ASSISTANT_NOT_LINKED"
	CodeCapacity               = "ASSISTANT_CAPACITY_REACHED"
	// CodeLinkUnavailable: with ASSISTANT_PROVIDER=meta the platform links the numbers (ADR-0041).
	CodeLinkUnavailable = "ASSISTANT_LINK_UNAVAILABLE"
	// CodeNumberInUse: the Meta number serves another business.
	CodeNumberInUse    = "ASSISTANT_NUMBER_IN_USE"
	CodeGatewayFailure = "WHATSAPP_GATEWAY_UNAVAILABLE"
)

// Service is the subset of the application used by the team's endpoints.
type Service interface {
	Channel(ctx context.Context, p contract.Principal, businessID uuid.UUID) (application.ChannelView, error)
	Link(ctx context.Context, p contract.Principal, businessID uuid.UUID, in application.LinkInput) (application.LinkResult, error)
	Unlink(ctx context.Context, p contract.Principal, businessID uuid.UUID) error
	SetEnabled(ctx context.Context, p contract.Principal, businessID uuid.UUID, enabled bool) (application.ChannelView, error)
	LinkMetaNumber(ctx context.Context, p contract.Principal, businessID uuid.UUID, in application.MetaLinkInput) (application.ChannelView, error)
	ConnectMeta(ctx context.Context, p contract.Principal, businessID uuid.UUID, in application.MetaConnectInput) (application.ChannelView, error)
	Inbox
}

// Handler serves the team's endpoints.
type Handler struct {
	svc         Service
	inbox       Inbox
	logger      *slog.Logger
	requireAuth httpx.Middleware
}

// New builds the handler. requireAuth is the identity module's authentication middleware.
func New(svc Service, logger *slog.Logger, requireAuth httpx.Middleware) *Handler {
	return &Handler{svc: svc, inbox: svc, logger: logger, requireAuth: requireAuth}
}

// Routes registers the endpoints.
func (h *Handler) Routes(rt *httpx.Router) {
	auth := func(f http.HandlerFunc) http.Handler { return h.requireAuth(f) }
	const base = "/api/v1/business/{businessId}/assistant/channel"
	rt.Handle("GET "+base, auth(h.get))
	rt.Handle("PATCH "+base, auth(h.patch))
	rt.Handle("DELETE "+base, auth(h.unlink))
	rt.Handle("POST "+base+"/link", auth(h.link))
	rt.Handle("POST "+base+"/meta", auth(h.connectMeta))
	// BOT7 M5: Booka's team links a number of its Meta account to a business.
	rt.Handle("PUT /api/v1/admin/businesses/{businessId}/assistant/meta-number", auth(h.linkMeta))
	h.inboxRoutes(rt)
}

type channelDTO struct {
	Status              string     `json:"status"`
	Phone               *string    `json:"phone"`
	Enabled             bool       `json:"enabled"`
	LinkedAt            *time.Time `json:"linkedAt"`
	TermsVersion        *string    `json:"termsVersion"`
	TermsAcceptedAt     *time.Time `json:"termsAcceptedAt"`
	CurrentTermsVersion string     `json:"currentTermsVersion"`
	Available           bool       `json:"available"`
	Provider            *string    `json:"provider"`
	MetaSignup          *signupDTO `json:"metaSignup"`
	// Plan: what the business's plan gives the assistant this month (phase PG); null without plans.
	Plan *planDTO `json:"plan"`
}

// planDTO is the assistant's share of the plan this month.
type planDTO struct {
	Included        bool `json:"included"`
	MonthlyMessages int  `json:"monthlyMessages"`
	UsedMessages    int  `json:"usedMessages"`
}

// signupDTO is what the web needs to open Meta's Embedded Signup (FB.login with config_id).
type signupDTO struct {
	AppID    string `json:"appId"`
	ConfigID string `json:"configId"`
}

func toDTO(v application.ChannelView) channelDTO {
	d := channelDTO{Status: v.Status, Enabled: v.Enabled, CurrentTermsVersion: v.CurrentTermsVersion, Available: v.Available}
	if v.Phone != "" {
		d.Phone = &v.Phone
	}
	if !v.LinkedAt.IsZero() {
		d.LinkedAt = &v.LinkedAt
	}
	if v.TermsVersion != "" {
		d.TermsVersion, d.TermsAcceptedAt = &v.TermsVersion, &v.TermsAcceptedAt
	}
	if v.Provider != "" {
		d.Provider = &v.Provider
	}
	if v.MetaSignup != nil {
		d.MetaSignup = &signupDTO{AppID: v.MetaSignup.AppID, ConfigID: v.MetaSignup.ConfigID}
	}
	if v.Plan != nil {
		d.Plan = &planDTO{Included: v.Plan.Included, MonthlyMessages: v.Plan.MonthlyMessages, UsedMessages: v.Plan.UsedMessages}
	}
	return d
}

func businessIDParam(r *http.Request) (uuid.UUID, bool) {
	id, err := uuid.Parse(r.PathValue("businessId"))
	return id, err == nil && id != uuid.Nil
}

func notFound(w http.ResponseWriter, r *http.Request) {
	httpx.WriteProblem(w, r, httpx.NewProblem(http.StatusNotFound, httpx.CodeNotFound, ""))
}

func (h *Handler) get(w http.ResponseWriter, r *http.Request) {
	id, ok := businessIDParam(r)
	if !ok {
		notFound(w, r)
		return
	}
	p, _ := contract.PrincipalFrom(r.Context())
	v, err := h.svc.Channel(r.Context(), p, id)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	httpx.WriteJSON(w, http.StatusOK, toDTO(v))
}

type linkRequest struct {
	AcceptTerms  bool   `json:"acceptTerms"`
	TermsVersion string `json:"termsVersion"`
	PhoneNumber  string `json:"phoneNumber"`
}

type linkResponse struct {
	Channel     channelDTO `json:"channel"`
	QRCode      *string    `json:"qrCode"`
	PairingCode *string    `json:"pairingCode"`
}

func (h *Handler) link(w http.ResponseWriter, r *http.Request) {
	id, ok := businessIDParam(r)
	if !ok {
		notFound(w, r)
		return
	}
	var in linkRequest
	if !httpx.DecodeJSON(w, r, &in) {
		return
	}
	p, _ := contract.PrincipalFrom(r.Context())
	res, err := h.svc.Link(r.Context(), p, id, application.LinkInput{
		AcceptTerms: in.AcceptTerms, TermsVersion: in.TermsVersion, PhoneNumber: in.PhoneNumber,
	})
	if err != nil {
		h.fail(w, r, err)
		return
	}
	out := linkResponse{Channel: toDTO(res.Channel)}
	if res.QR != "" {
		out.QRCode = &res.QR
	}
	if res.PairingCode != "" {
		out.PairingCode = &res.PairingCode
	}
	w.Header().Set("Cache-Control", "no-store")
	httpx.WriteJSON(w, http.StatusOK, out)
}

type metaNumberRequest struct {
	PhoneNumberID string `json:"phoneNumberId"`
	WABAID        string `json:"wabaId"`
}

func (h *Handler) linkMeta(w http.ResponseWriter, r *http.Request) {
	id, ok := businessIDParam(r)
	if !ok {
		notFound(w, r)
		return
	}
	var in metaNumberRequest
	if !httpx.DecodeJSON(w, r, &in) {
		return
	}
	p, _ := contract.PrincipalFrom(r.Context())
	v, err := h.svc.LinkMetaNumber(r.Context(), p, id, application.MetaLinkInput{PhoneNumberID: in.PhoneNumberID, WABAID: in.WABAID})
	if err != nil {
		h.fail(w, r, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, toDTO(v))
}

type metaConnectRequest struct {
	Code          string `json:"code"`
	WABAID        string `json:"wabaId"`
	PhoneNumberID string `json:"phoneNumberId"`
	AcceptTerms   bool   `json:"acceptTerms"`
	TermsVersion  string `json:"termsVersion"`
}

// connectMeta finishes Meta's Embedded Signup: the web sends the code and the ids Meta gave it.
func (h *Handler) connectMeta(w http.ResponseWriter, r *http.Request) {
	id, ok := businessIDParam(r)
	if !ok {
		notFound(w, r)
		return
	}
	var in metaConnectRequest
	if !httpx.DecodeJSON(w, r, &in) {
		return
	}
	p, _ := contract.PrincipalFrom(r.Context())
	v, err := h.svc.ConnectMeta(r.Context(), p, id, application.MetaConnectInput{
		Code: in.Code, WABAID: in.WABAID, PhoneNumberID: in.PhoneNumberID,
		AcceptTerms: in.AcceptTerms, TermsVersion: in.TermsVersion,
	})
	if err != nil {
		h.fail(w, r, err)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	httpx.WriteJSON(w, http.StatusOK, toDTO(v))
}

type patchRequest struct {
	Enabled *bool `json:"enabled"`
}

func (h *Handler) patch(w http.ResponseWriter, r *http.Request) {
	id, ok := businessIDParam(r)
	if !ok {
		notFound(w, r)
		return
	}
	var in patchRequest
	if !httpx.DecodeJSON(w, r, &in) {
		return
	}
	if in.Enabled == nil {
		p := httpx.NewProblem(http.StatusBadRequest, httpx.CodeInvalidRequest, "one or more fields are invalid")
		p.Errors = []httpx.FieldError{{Field: "enabled", Message: application.CodeRequired}}
		httpx.WriteProblem(w, r, p)
		return
	}
	p, _ := contract.PrincipalFrom(r.Context())
	v, err := h.svc.SetEnabled(r.Context(), p, id, *in.Enabled)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, toDTO(v))
}

func (h *Handler) unlink(w http.ResponseWriter, r *http.Request) {
	id, ok := businessIDParam(r)
	if !ok {
		notFound(w, r)
		return
	}
	p, _ := contract.PrincipalFrom(r.Context())
	if err := h.svc.Unlink(r.Context(), p, id); err != nil {
		h.fail(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *Handler) fail(w http.ResponseWriter, r *http.Request, err error) {
	if httpx.WriteAuthzProblem(w, r, err) {
		return
	}
	var verr *application.ValidationError
	switch {
	case errors.As(err, &verr):
		p := httpx.NewProblem(http.StatusBadRequest, httpx.CodeInvalidRequest, "one or more fields are invalid")
		for _, f := range verr.Fields {
			p.Errors = append(p.Errors, httpx.FieldError{Field: f.Field, Message: f.Code})
		}
		httpx.WriteProblem(w, r, p)
	case errors.Is(err, application.ErrNotFound):
		notFound(w, r)
	case errors.Is(err, domain.ErrConversationClosed):
		httpx.WriteProblem(w, r, httpx.NewProblem(http.StatusConflict, CodeConversationClosed, "the conversation ended; a new message of the customer opens another"))
	case errors.Is(err, domain.ErrTakenByOther):
		httpx.WriteProblem(w, r, httpx.NewProblem(http.StatusConflict, CodeConversationTaken, "another member of the team answers this conversation"))
	case errors.Is(err, domain.ErrNotTaken):
		httpx.WriteProblem(w, r, httpx.NewProblem(http.StatusConflict, CodeConversationNotTaken, "the assistant answers this conversation"))
	case errors.Is(err, application.ErrWindowClosed):
		httpx.WriteProblem(w, r, httpx.NewProblem(http.StatusConflict, CodeWindowClosed, "WhatsApp only allows answering within 24 hours of the customer's last message"))
	case errors.Is(err, application.ErrOptedOut):
		httpx.WriteProblem(w, r, httpx.NewProblem(http.StatusConflict, CodeCustomerOptedOut, "the customer asked not to be written"))
	case errors.Is(err, application.ErrPlanFeatureUnavailable):
		httpx.WriteProblem(w, r, httpx.NewProblem(http.StatusConflict, CodePlanFeatureUnavailable, "the plan of the business does not include the WhatsApp assistant"))
	case errors.Is(err, application.ErrDisabled):
		httpx.WriteProblem(w, r, httpx.NewProblem(http.StatusConflict, CodeDisabled, "the WhatsApp assistant is not available"))
	case errors.Is(err, application.ErrAlreadyLinked):
		httpx.WriteProblem(w, r, httpx.NewProblem(http.StatusConflict, CodeAlreadyLinked, "the number is already linked; unlink it first"))
	case errors.Is(err, application.ErrNotLinked):
		httpx.WriteProblem(w, r, httpx.NewProblem(http.StatusConflict, CodeNotLinked, "the business has no WhatsApp number linked"))
	case errors.Is(err, application.ErrNumberInUse):
		httpx.WriteProblem(w, r, httpx.NewProblem(http.StatusConflict, CodeNumberInUse, "the number serves another business"))
	case errors.Is(err, application.ErrLinkUnavailable):
		httpx.WriteProblem(w, r, httpx.NewProblem(http.StatusConflict, CodeLinkUnavailable, "the WhatsApp number is linked by Booka's team; contact support"))
	case errors.Is(err, application.ErrCapacity):
		httpx.WriteProblem(w, r, httpx.NewProblem(http.StatusConflict, CodeCapacity, "no more numbers can be linked for now; try again later"))
	case errors.Is(err, application.ErrGateway):
		httpx.WriteProblem(w, r, httpx.NewProblem(http.StatusBadGateway, CodeGatewayFailure, "the WhatsApp connection is not available; try again"))
	default:
		h.logger.ErrorContext(r.Context(), "assistant request failed",
			slog.String("request_id", httpx.RequestIDFrom(r.Context())), slog.String("error", err.Error()))
		httpx.WriteProblem(w, r, httpx.NewProblem(http.StatusInternalServerError, httpx.CodeInternal, ""))
	}
}
