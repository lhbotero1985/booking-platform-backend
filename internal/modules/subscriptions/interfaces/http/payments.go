package httpapi

// Payments of plans (11B.2, ADR-0024): the owner's checkout and payments, the gateways' webhook
// and, outside production, the simulated gateway's checkout page.

import (
	"context"
	"errors"
	"html/template"
	"io"
	"log/slog"
	"mime"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/lhbotero1985/booking-platform-backend/internal/modules/identity/contract"
	"github.com/lhbotero1985/booking-platform-backend/internal/modules/subscriptions/application"
	"github.com/lhbotero1985/booking-platform-backend/internal/modules/subscriptions/domain"
	"github.com/lhbotero1985/booking-platform-backend/internal/platform/httpx"
)

// Problem codes of payments.
const (
	CodePaymentsUnavailable = "PAYMENTS_UNAVAILABLE"
	CodeAlreadySubscribed   = "ALREADY_SUBSCRIBED"
	CodeGatewayError        = "PAYMENT_GATEWAY_ERROR"
	CodeInvalidSignature    = "INVALID_SIGNATURE"
	CodePaymentNotPending   = "PAYMENT_NOT_PENDING"
	// Cancellation of the renewal (ADR-0026).
	CodeNotRenewing           = "NOT_RENEWING"
	CodeNotResumable          = "NOT_RESUMABLE"
	CodePaymentMethodRequired = "PAYMENT_METHOD_REQUIRED"
	// Storing the payment method (ADR-0036).
	CodePaymentMethodDeclined = "PAYMENT_METHOD_DECLINED"
	CodeInvalidAcceptance     = "INVALID_ACCEPTANCE"
)

// maxEventBytes bounds a gateway notification.
const maxEventBytes = 64 << 10

// PaymentsService is the part of the application the payment endpoints use.
type PaymentsService interface {
	Checkout(ctx context.Context, p contract.Principal, businessID uuid.UUID, in application.CheckoutInput) (application.CheckoutResult, error)
	Payments(ctx context.Context, p contract.Principal, businessID uuid.UUID) ([]domain.Payment, error)
	Payment(ctx context.Context, p contract.Principal, businessID, id uuid.UUID) (domain.Payment, error)
	HandlePaymentEvent(ctx context.Context, gateway string, body []byte, header func(string) string) error
	PaymentByReference(ctx context.Context, reference string) (domain.Payment, error)
	PaymentReturnURL(p domain.Payment) string
	CancelRenewal(ctx context.Context, p contract.Principal, businessID uuid.UUID) error
	ResumeRenewal(ctx context.Context, p contract.Principal, businessID uuid.UUID) error
	RemovePaymentMethod(ctx context.Context, p contract.Principal, businessID uuid.UUID) error
	PaymentMethodSetup(ctx context.Context, p contract.Principal, businessID uuid.UUID) (application.MethodSetup, error)
	SavePaymentMethod(ctx context.Context, p contract.Principal, businessID uuid.UUID, in application.SavePaymentMethodInput) (string, error)
}

// Simulator builds the signed events of the simulated gateway (fake.Gateway).
type Simulator interface {
	SignedEvent(reference, outcome string, amount int64, currency string) (body []byte, signature string, err error)
}

// Payments serves the payment endpoints.
type Payments struct {
	svc         PaymentsService
	sim         Simulator // nil: no simulator page (production, a real gateway)
	sigHeader   string
	logger      *slog.Logger
	requireAuth httpx.Middleware
}

// NewPayments builds the payment endpoints. sim, when not nil, serves the simulated gateway's
// checkout page; its events carry the signature in sigHeader.
func NewPayments(svc PaymentsService, sim Simulator, sigHeader string, logger *slog.Logger, requireAuth httpx.Middleware) *Payments {
	return &Payments{svc: svc, sim: sim, sigHeader: sigHeader, logger: logger, requireAuth: requireAuth}
}

// Routes registers the endpoints.
func (h *Payments) Routes(rt *httpx.Router) {
	auth := func(f http.HandlerFunc) http.Handler { return h.requireAuth(f) }
	rt.Handle("POST /api/v1/business/{businessId}/subscription/checkout", auth(h.checkout))
	rt.Handle("POST /api/v1/business/{businessId}/subscription/cancel", auth(h.ownerAction(h.svc.CancelRenewal)))
	rt.Handle("POST /api/v1/business/{businessId}/subscription/resume", auth(h.ownerAction(h.svc.ResumeRenewal)))
	rt.Handle("DELETE /api/v1/business/{businessId}/subscription/payment-method", auth(h.ownerAction(h.svc.RemovePaymentMethod)))
	rt.Handle("PUT /api/v1/business/{businessId}/subscription/payment-method", auth(h.saveMethod))
	rt.Handle("GET /api/v1/business/{businessId}/subscription/payment-method/setup", auth(h.methodSetup))
	rt.Handle("GET /api/v1/business/{businessId}/payments", auth(h.list))
	rt.Handle("GET /api/v1/business/{businessId}/payments/{paymentId}", auth(h.get))
	rt.HandleFunc("POST /api/v1/payments/webhooks/{gateway}", h.webhook)
	if h.sim != nil {
		rt.HandleFunc("GET /api/v1/payments/fake-checkout/{reference}", h.fakePage)
		rt.HandleFunc("POST /api/v1/payments/fake-checkout/{reference}", h.fakePay)
	}
}

// PaymentDTO is a payment as its business's owner sees it (amounts in minor units).
type PaymentDTO struct {
	ID            uuid.UUID  `json:"id"`
	Kind          string     `json:"kind"`
	Plan          string     `json:"plan"`
	Period        string     `json:"period"`
	Price         int64      `json:"price"`
	CreditApplied int64      `json:"creditApplied"`
	Amount        int64      `json:"amount"`
	Currency      string     `json:"currency"`
	Status        string     `json:"status"`
	PaymentMethod *string    `json:"paymentMethod"`
	CheckoutURL   *string    `json:"checkoutUrl"`
	CreatedAt     time.Time  `json:"createdAt"`
	DecidedAt     *time.Time `json:"decidedAt"`
}

func toPaymentDTO(p domain.Payment) PaymentDTO {
	d := PaymentDTO{
		ID: p.ID, Kind: string(p.Kind), Plan: p.PlanKey, Period: string(p.Period), Price: p.Price,
		CreditApplied: p.CreditApplied, Amount: p.Amount, Currency: p.Currency, Status: string(p.Status),
		CreatedAt: p.CreatedAt, DecidedAt: p.DecidedAt,
	}
	if p.MethodLabel != "" {
		d.PaymentMethod = &p.MethodLabel
	}
	if p.Status == domain.PaymentPending && p.CheckoutURL != "" {
		d.CheckoutURL = &p.CheckoutURL
	}
	return d
}

type checkoutRequest struct {
	Plan   string `json:"plan"`
	Period string `json:"period"`
}

type checkoutDTO struct {
	Payment     PaymentDTO `json:"payment"`
	CheckoutURL *string    `json:"checkoutUrl"`
}

func (h *Payments) checkout(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(r, "businessId")
	if !ok {
		h.fail(w, r, application.ErrNotFound)
		return
	}
	var req checkoutRequest
	if !httpx.DecodeJSON(w, r, &req) {
		return
	}
	p, _ := contract.PrincipalFrom(r.Context())
	res, err := h.svc.Checkout(r.Context(), p, id, application.CheckoutInput{Plan: req.Plan, Period: req.Period})
	if err != nil {
		h.fail(w, r, err)
		return
	}
	out := checkoutDTO{Payment: toPaymentDTO(res.Payment)}
	if res.CheckoutURL != "" {
		out.CheckoutURL = &res.CheckoutURL
	}
	httpx.WriteJSON(w, http.StatusCreated, out)
}

// methodSetupDTO is what the client needs to tokenize a method with the gateway (ADR-0036).
type methodSetupDTO struct {
	Gateway                     string `json:"gateway"`
	PublicKey                   string `json:"publicKey"`
	APIBaseURL                  string `json:"apiBaseUrl"`
	TermsURL                    string `json:"termsUrl"`
	TermsAcceptanceToken        string `json:"termsAcceptanceToken"`
	PersonalDataURL             string `json:"personalDataUrl"`
	PersonalDataAcceptanceToken string `json:"personalDataAcceptanceToken"`
}

func (h *Payments) methodSetup(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(r, "businessId")
	if !ok {
		h.fail(w, r, application.ErrNotFound)
		return
	}
	p, _ := contract.PrincipalFrom(r.Context())
	s, err := h.svc.PaymentMethodSetup(r.Context(), p, id)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	httpx.WriteJSON(w, http.StatusOK, methodSetupDTO{
		Gateway: s.Gateway, PublicKey: s.PublicKey, APIBaseURL: s.APIBaseURL, TermsURL: s.TermsURL,
		TermsAcceptanceToken: s.TermsToken, PersonalDataURL: s.PersonalDataURL, PersonalDataAcceptanceToken: s.PersonalDataToken,
	})
}

type saveMethodRequest struct {
	Type                        string `json:"type"`
	Token                       string `json:"token"`
	TermsAcceptanceToken        string `json:"termsAcceptanceToken"`
	PersonalDataAcceptanceToken string `json:"personalDataAcceptanceToken"`
	Brand                       string `json:"brand"`
	LastFour                    string `json:"lastFour"`
}

type savedMethodDTO struct {
	PaymentMethod string `json:"paymentMethod"`
}

func (h *Payments) saveMethod(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(r, "businessId")
	if !ok {
		h.fail(w, r, application.ErrNotFound)
		return
	}
	var req saveMethodRequest
	if !httpx.DecodeJSON(w, r, &req) {
		return
	}
	p, _ := contract.PrincipalFrom(r.Context())
	label, err := h.svc.SavePaymentMethod(r.Context(), p, id, application.SavePaymentMethodInput{
		Type: req.Type, Token: req.Token, TermsToken: req.TermsAcceptanceToken, PersonalDataToken: req.PersonalDataAcceptanceToken,
		Brand: req.Brand, LastFour: req.LastFour,
	})
	if err != nil {
		h.fail(w, r, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, savedMethodDTO{PaymentMethod: label})
}

// ownerAction serves a change of the renewal without body: 204, the new state in GET /business/{id}.
func (h *Payments) ownerAction(f func(ctx context.Context, p contract.Principal, businessID uuid.UUID) error) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		id, ok := pathID(r, "businessId")
		if !ok {
			h.fail(w, r, application.ErrNotFound)
			return
		}
		p, _ := contract.PrincipalFrom(r.Context())
		if err := f(r.Context(), p, id); err != nil {
			h.fail(w, r, err)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	}
}

func (h *Payments) list(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(r, "businessId")
	if !ok {
		h.fail(w, r, application.ErrNotFound)
		return
	}
	p, _ := contract.PrincipalFrom(r.Context())
	pays, err := h.svc.Payments(r.Context(), p, id)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	out := planList[PaymentDTO]{Items: make([]PaymentDTO, 0, len(pays))}
	for _, pay := range pays {
		out.Items = append(out.Items, toPaymentDTO(pay))
	}
	httpx.WriteJSON(w, http.StatusOK, out)
}

func (h *Payments) get(w http.ResponseWriter, r *http.Request) {
	bid, ok1 := pathID(r, "businessId")
	pid, ok2 := pathID(r, "paymentId")
	if !ok1 || !ok2 {
		h.fail(w, r, application.ErrPaymentNotFound)
		return
	}
	p, _ := contract.PrincipalFrom(r.Context())
	pay, err := h.svc.Payment(r.Context(), p, bid, pid)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, toPaymentDTO(pay))
}

// webhook receives the notifications of the gateways: 200 once verified (also for events
// already received or about unknown payments, so the gateway stops retrying).
func (h *Payments) webhook(w http.ResponseWriter, r *http.Request) {
	body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, maxEventBytes))
	if err != nil {
		httpx.WriteProblem(w, r, httpx.NewProblem(http.StatusRequestEntityTooLarge, httpx.CodeInvalidRequest, "the event is too large"))
		return
	}
	if err := h.svc.HandlePaymentEvent(r.Context(), r.PathValue("gateway"), body, r.Header.Get); err != nil {
		h.fail(w, r, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, struct {
		Received bool `json:"received"`
	}{true})
}

// fakePage is the simulated gateway's checkout: the payment and three buttons.
func (h *Payments) fakePage(w http.ResponseWriter, r *http.Request) {
	pay, err := h.svc.PaymentByReference(r.Context(), r.PathValue("reference"))
	if err != nil {
		h.fail(w, r, err)
		return
	}
	h.page(w, http.StatusOK, fakeView{Payment: pay, Amount: money(pay.Amount, pay.Currency), Pending: pay.Status == domain.PaymentPending})
}

type fakePayRequest struct {
	Outcome string `json:"outcome"`
}

type fakePayDTO struct {
	Status    string `json:"status"`
	ReturnURL string `json:"returnUrl"`
}

// fakePay simulates the payer's decision: the gateway's signed event goes through the same
// verification as a real webhook. A form (the page's buttons) gets the result page; JSON (tests,
// automation) gets {status, returnUrl}.
func (h *Payments) fakePay(w http.ResponseWriter, r *http.Request) {
	form := false
	var req fakePayRequest
	if mt, _, _ := mime.ParseMediaType(r.Header.Get("Content-Type")); mt == "application/x-www-form-urlencoded" {
		r.Body = http.MaxBytesReader(w, r.Body, 4<<10)
		if err := r.ParseForm(); err != nil {
			httpx.WriteProblem(w, r, httpx.NewProblem(http.StatusBadRequest, httpx.CodeInvalidRequest, "invalid form"))
			return
		}
		form, req.Outcome = true, r.PostForm.Get("outcome")
	} else if !httpx.DecodeJSON(w, r, &req) {
		return
	}
	ref := r.PathValue("reference")
	pay, err := h.svc.PaymentByReference(r.Context(), ref)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	if pay.Status != domain.PaymentPending {
		h.fail(w, r, domain.ErrPaymentNotPending)
		return
	}
	body, sig, err := h.sim.SignedEvent(ref, strings.ToUpper(req.Outcome), pay.Amount, pay.Currency)
	if err != nil {
		p := httpx.NewProblem(http.StatusBadRequest, httpx.CodeInvalidRequest, "one or more fields are invalid")
		p.Errors = []httpx.FieldError{{Field: "outcome", Message: "INVALID_OUTCOME"}}
		httpx.WriteProblem(w, r, p)
		return
	}
	header := func(k string) string {
		if http.CanonicalHeaderKey(k) == http.CanonicalHeaderKey(h.sigHeader) {
			return sig
		}
		return ""
	}
	if err := h.svc.HandlePaymentEvent(r.Context(), pay.Gateway, body, header); err != nil {
		h.fail(w, r, err)
		return
	}
	if pay, err = h.svc.PaymentByReference(r.Context(), ref); err != nil {
		h.fail(w, r, err)
		return
	}
	ret := h.svc.PaymentReturnURL(pay)
	if form {
		h.page(w, http.StatusOK, fakeView{Payment: pay, Amount: money(pay.Amount, pay.Currency), Done: true, ReturnURL: ret})
		return
	}
	httpx.WriteJSON(w, http.StatusOK, fakePayDTO{Status: string(pay.Status), ReturnURL: ret})
}

type fakeView struct {
	Payment    domain.Payment
	PeriodName string
	Amount     string
	Pending    bool
	Done       bool
	ReturnURL  string
}

// fakeCSP lets the page use its inline styles and post its form to this origin, nothing else.
const fakeCSP = "default-src 'none'; style-src 'unsafe-inline'; form-action 'self'; frame-ancestors 'none'; base-uri 'none'"

func (h *Payments) page(w http.ResponseWriter, status int, v fakeView) {
	v.PeriodName = "mensual"
	if v.Payment.Period == domain.PeriodAnnual {
		v.PeriodName = "anual"
	}
	hd := w.Header()
	hd.Set("Content-Type", "text/html; charset=utf-8")
	hd.Set("Content-Security-Policy", fakeCSP)
	hd.Set("Cache-Control", "no-store")
	hd.Set("X-Robots-Tag", "noindex, nofollow")
	w.WriteHeader(status)
	if err := fakeTemplate.Execute(w, v); err != nil {
		h.logger.Error("simulated checkout page", slog.String("error", err.Error()))
	}
}

var fakeTemplate = template.Must(template.New("fake").Parse(`<!doctype html>
<html lang="es"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width, initial-scale=1">
<meta name="robots" content="noindex, nofollow"><title>Pasarela simulada · Booka</title></head>
<body style="margin:0;background:#F8FAFC;font-family:Arial,Helvetica,sans-serif;color:#111827;">
<main style="max-width:480px;margin:0 auto;padding:24px 16px;">
<p style="background:#FEF3C7;border-radius:8px;padding:8px 12px;font-size:14px;">Pasarela de pagos <strong>simulada</strong> (desarrollo y QA): no se cobra dinero real.</p>
<h1 style="font-size:22px;">Pago de tu plan</h1>
<p>Plan <strong>{{.Payment.PlanKey}}</strong> · {{.PeriodName}}</p>
<p style="font-size:28px;font-weight:bold;margin:8px 0;">{{.Amount}}</p>
<p>Estado: <strong>{{.Payment.Status}}</strong></p>
{{if .Pending}}
<form method="post" style="display:flex;flex-direction:column;gap:8px;margin-top:16px;">
<button name="outcome" value="APPROVED" style="padding:12px;border:0;border-radius:8px;background:#16A34A;color:#fff;font-size:16px;">Aprobar pago</button>
<button name="outcome" value="APPROVED_CARD_FAILS" style="padding:12px;border:0;border-radius:8px;background:#CA8A04;color:#fff;font-size:16px;">Aprobar con tarjeta que fallará al renovar</button>
<button name="outcome" value="DECLINED" style="padding:12px;border:0;border-radius:8px;background:#DC2626;color:#fff;font-size:16px;">Rechazar (tarjeta sin fondos)</button>
<button name="outcome" value="ERROR" style="padding:12px;border:0;border-radius:8px;background:#6B7280;color:#fff;font-size:16px;">Error de la pasarela</button>
</form>
{{end}}
{{if .Done}}<p style="margin-top:16px;"><a href="{{.ReturnURL}}" style="color:#7C3AED;font-weight:bold;">Volver a Booka</a></p>{{end}}
</main></body></html>`))

// money formats minor units as the page shows them ("$ 29.900 COP").
func money(minor int64, currency string) string {
	whole := strconv.FormatInt(minor/100, 10)
	var b strings.Builder
	for i, c := range whole {
		if i > 0 && (len(whole)-i)%3 == 0 {
			b.WriteByte('.')
		}
		b.WriteRune(c)
	}
	return "$ " + b.String() + " " + currency
}

func pathID(r *http.Request, name string) (uuid.UUID, bool) {
	id, err := uuid.Parse(r.PathValue(name))
	return id, err == nil && id != uuid.Nil
}

func (h *Payments) fail(w http.ResponseWriter, r *http.Request, err error) {
	if httpx.WriteAuthzProblem(w, r, err) {
		return
	}
	var verr *application.ValidationError
	var small *application.PlanTooSmallError
	switch {
	case errors.As(err, &verr):
		p := httpx.NewProblem(http.StatusBadRequest, httpx.CodeInvalidRequest, "one or more fields are invalid")
		for _, f := range verr.Fields {
			p.Errors = append(p.Errors, httpx.FieldError{Field: f.Field, Message: f.Code})
		}
		httpx.WriteProblem(w, r, p)
	case errors.As(err, &small):
		httpx.WriteProblem(w, r, httpx.NewProblem(http.StatusConflict, CodePlanTooSmall,
			"the business has "+strconv.Itoa(small.Active)+" active professionals and the plan allows "+strconv.Itoa(small.Max)+"; deactivate professionals first"))
	case errors.Is(err, domain.ErrAlreadySubscribed):
		httpx.WriteProblem(w, r, httpx.NewProblem(http.StatusConflict, CodeAlreadySubscribed, "the business already pays that plan and period; it renews automatically"))
	case errors.Is(err, application.ErrPlanInactive):
		httpx.WriteProblem(w, r, httpx.NewProblem(http.StatusConflict, CodePlanInactive, "the plan is not offered"))
	case errors.Is(err, application.ErrPlanNotPurchasable):
		httpx.WriteProblem(w, r, httpx.NewProblem(http.StatusConflict, CodePlanNotPurchasable,
			"the free plan is not bought; a business gets it when its demo or paid plan ends"))
	case errors.Is(err, domain.ErrNotRenewing):
		httpx.WriteProblem(w, r, httpx.NewProblem(http.StatusConflict, CodeNotRenewing, "the subscription does not renew automatically"))
	case errors.Is(err, domain.ErrNotResumable):
		httpx.WriteProblem(w, r, httpx.NewProblem(http.StatusConflict, CodeNotResumable, "only a paid period that has not ended can resume its renewal; pay a plan instead"))
	case errors.Is(err, domain.ErrPaymentMethodRequired):
		httpx.WriteProblem(w, r, httpx.NewProblem(http.StatusConflict, CodePaymentMethodRequired, "there is no card to renew with; pay a plan to store one"))
	case errors.Is(err, application.ErrMethodDeclined):
		httpx.WriteProblem(w, r, httpx.NewProblem(http.StatusConflict, CodePaymentMethodDeclined, "the payment gateway did not accept the payment method; try another one"))
	case errors.Is(err, application.ErrInvalidAcceptance):
		httpx.WriteProblem(w, r, httpx.NewProblem(http.StatusConflict, CodeInvalidAcceptance, "accept the gateway's terms again (the acceptance is missing or expired)"))
	case errors.Is(err, domain.ErrPaymentNotPending):
		httpx.WriteProblem(w, r, httpx.NewProblem(http.StatusConflict, CodePaymentNotPending, "the payment is already decided"))
	case errors.Is(err, application.ErrPaymentsDisabled):
		if r.PathValue("gateway") != "" {
			httpx.WriteProblem(w, r, httpx.NewProblem(http.StatusNotFound, httpx.CodeNotFound, ""))
			return
		}
		httpx.WriteProblem(w, r, httpx.NewProblem(http.StatusServiceUnavailable, CodePaymentsUnavailable, "payments are not available yet"))
	case errors.Is(err, application.ErrInvalidSignature):
		httpx.WriteProblem(w, r, httpx.NewProblem(http.StatusUnauthorized, CodeInvalidSignature, "the event could not be verified"))
	case errors.Is(err, application.ErrGateway):
		h.logger.WarnContext(r.Context(), "payment gateway failed",
			slog.String("request_id", httpx.RequestIDFrom(r.Context())), slog.String("error", err.Error()))
		httpx.WriteProblem(w, r, httpx.NewProblem(http.StatusBadGateway, CodeGatewayError, "the payment gateway is not available; try again"))
	case errors.Is(err, application.ErrNotFound), errors.Is(err, application.ErrPaymentNotFound), errors.Is(err, application.ErrPlanNotFound):
		httpx.WriteProblem(w, r, httpx.NewProblem(http.StatusNotFound, httpx.CodeNotFound, ""))
	default:
		h.logger.ErrorContext(r.Context(), "payments request failed",
			slog.String("request_id", httpx.RequestIDFrom(r.Context())),
			slog.String("error", err.Error()))
		httpx.WriteProblem(w, r, httpx.NewProblem(http.StatusInternalServerError, httpx.CodeInternal, ""))
	}
}
