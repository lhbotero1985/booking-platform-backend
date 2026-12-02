package httpapi

import (
	"context"
	"errors"
	"log/slog"
	"net/http"

	"github.com/google/uuid"

	"github.com/lhbotero1985/booking-platform-backend/internal/modules/identity/application"
	"github.com/lhbotero1985/booking-platform-backend/internal/modules/identity/contract"
	"github.com/lhbotero1985/booking-platform-backend/internal/modules/identity/domain"
	"github.com/lhbotero1985/booking-platform-backend/internal/platform/httpx"
)

// CodeInvalidToken is returned for unknown, malformed, expired or used tokens alike.
const CodeInvalidToken = "INVALID_TOKEN"

// Service is the subset of the application used by these handlers.
type Service interface {
	Register(ctx context.Context, in application.RegisterInput) error
	VerifyEmail(ctx context.Context, rawToken string) error
	ResendVerification(ctx context.Context, email string) error
	Login(ctx context.Context, in application.LoginInput) (application.LoginResult, error)
	Authenticate(ctx context.Context, rawToken string) (contract.Principal, error)
	Logout(ctx context.Context, p contract.Principal) error
	LogoutAll(ctx context.Context, p contract.Principal) (int64, error)
	Me(ctx context.Context, p contract.Principal) (*domain.User, error)
	SetPhone(ctx context.Context, p contract.Principal, phone string) (*domain.User, error)
	UpdateMe(ctx context.Context, p contract.Principal, in application.UpdateMeInput) (*domain.User, error)
	// The owner's pause of the account (ADR-0029).
	DeactivateAccount(ctx context.Context, p contract.Principal, password string) error
	RequestDeletion(ctx context.Context, p contract.Principal, password string) error
	Reactivate(ctx context.Context, in application.LoginInput) (application.LoginResult, error)
	ForgotPassword(ctx context.Context, email string) error
	ResetPassword(ctx context.Context, in application.ResetPasswordInput) error
	ChangePassword(ctx context.Context, p contract.Principal, in application.ChangePasswordInput) error
	MyMembershipDetails(ctx context.Context, p contract.Principal) ([]application.MembershipDetail, error)
	ListMembers(ctx context.Context, p contract.Principal, businessID uuid.UUID) ([]contract.Member, error)
	AddMember(ctx context.Context, p contract.Principal, businessID uuid.UUID, email string, role contract.Role) (uuid.UUID, error)
	ChangeMemberRole(ctx context.Context, p contract.Principal, businessID, userID uuid.UUID, role contract.Role) error
	RemoveMember(ctx context.Context, p contract.Principal, businessID, userID uuid.UUID) error
	// Addresses of the account (ADR-0030).
	Addresses(ctx context.Context, p contract.Principal) ([]domain.Address, error)
	CreateAddress(ctx context.Context, p contract.Principal, in application.AddressInput) (domain.Address, error)
	UpdateAddress(ctx context.Context, p contract.Principal, id uuid.UUID, in application.AddressInput) (domain.Address, error)
	DeleteAddress(ctx context.Context, p contract.Principal, id uuid.UUID) error
	SetDefaultAddress(ctx context.Context, p contract.Principal, id uuid.UUID) (domain.Address, error)
}

// Options configures the handler.
type Options struct {
	// AllowedOrigins are the web origins allowed to make cookie-authenticated state-changing
	// requests (same list as CORS_ALLOWED_ORIGINS).
	AllowedOrigins []string
	// AuthLimiter is the strict per-client limit shared by the credential and email endpoints
	// (login, register, verification, password reset/change). nil disables it.
	AuthLimiter httpx.Allower
}

// Handler serves the identity endpoints.
type Handler struct {
	svc            Service
	logger         *slog.Logger
	allowedOrigins []string
	authLimiter    httpx.Allower
}

// New builds the handler.
func New(svc Service, logger *slog.Logger, opts Options) *Handler {
	return &Handler{svc: svc, logger: logger, allowedOrigins: opts.AllowedOrigins, authLimiter: opts.AuthLimiter}
}

// Routes registers the endpoints.
func (h *Handler) Routes(rt *httpx.Router) {
	strict := httpx.RateLimit(h.authLimiter)
	// Public (strict per-client limit: credentials and outgoing email).
	rt.Handle("POST /api/v1/auth/register", strict(http.HandlerFunc(h.register)))
	rt.Handle("POST /api/v1/auth/verify-email", strict(http.HandlerFunc(h.verifyEmail)))
	rt.Handle("POST /api/v1/auth/verify-email/resend", strict(http.HandlerFunc(h.resendVerification)))
	rt.Handle("POST /api/v1/auth/login", strict(http.HandlerFunc(h.login)))
	rt.Handle("POST /api/v1/auth/password/forgot", strict(http.HandlerFunc(h.forgotPassword)))
	rt.Handle("POST /api/v1/auth/password/reset", strict(http.HandlerFunc(h.resetPassword)))
	rt.Handle("POST /api/v1/auth/reactivate", strict(http.HandlerFunc(h.reactivate)))
	// Authenticated.
	rt.Handle("POST /api/v1/auth/logout", h.RequireAuth(http.HandlerFunc(h.logout)))
	rt.Handle("POST /api/v1/auth/logout-all", h.RequireAuth(http.HandlerFunc(h.logoutAll)))
	rt.Handle("GET /api/v1/me", h.RequireAuth(http.HandlerFunc(h.me)))
	rt.Handle("PATCH /api/v1/me", h.RequireAuth(http.HandlerFunc(h.updateMe)))
	rt.Handle("PUT /api/v1/me/phone", h.RequireAuth(http.HandlerFunc(h.setPhone)))
	rt.Handle("POST /api/v1/me/password", strict(h.RequireAuth(http.HandlerFunc(h.changePassword))))
	rt.Handle("POST /api/v1/me/deactivate", strict(h.RequireAuth(http.HandlerFunc(h.deactivate))))
	rt.Handle("POST /api/v1/me/delete", strict(h.RequireAuth(http.HandlerFunc(h.deleteAccount))))
	rt.Handle("GET /api/v1/me/memberships", h.RequireAuth(http.HandlerFunc(h.myMemberships)))
	h.memberRoutes(rt)
	h.addressRoutes(rt)
}

type registerRequest struct {
	Email    string `json:"email"`
	Password string `json:"password"`
	FullName string `json:"fullName"`
	Phone    string `json:"phone"`
}

type verifyEmailRequest struct {
	Token string `json:"token"`
}

type resendRequest struct {
	Email string `json:"email"`
}

type statusResponse struct {
	Status string `json:"status"`
}

func (h *Handler) register(w http.ResponseWriter, r *http.Request) {
	var req registerRequest
	if !httpx.DecodeJSON(w, r, &req) {
		return
	}
	err := h.svc.Register(r.Context(), application.RegisterInput{Email: req.Email, Password: req.Password, FullName: req.FullName, Phone: req.Phone})
	if err != nil {
		h.fail(w, r, err)
		return
	}
	// Same response whether or not the email was already registered (anti-enumeration).
	httpx.WriteJSON(w, http.StatusAccepted, statusResponse{Status: "accepted"})
}

func (h *Handler) verifyEmail(w http.ResponseWriter, r *http.Request) {
	var req verifyEmailRequest
	if !httpx.DecodeJSON(w, r, &req) {
		return
	}
	if err := h.svc.VerifyEmail(r.Context(), req.Token); err != nil {
		h.fail(w, r, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, statusResponse{Status: "verified"})
}

func (h *Handler) resendVerification(w http.ResponseWriter, r *http.Request) {
	var req resendRequest
	if !httpx.DecodeJSON(w, r, &req) {
		return
	}
	if err := h.svc.ResendVerification(r.Context(), req.Email); err != nil {
		h.fail(w, r, err)
		return
	}
	httpx.WriteJSON(w, http.StatusAccepted, statusResponse{Status: "accepted"})
}

// fail maps application errors to problems. Unexpected errors are logged and answered with a
// generic 500 (no internal details).
func (h *Handler) fail(w http.ResponseWriter, r *http.Request, err error) {
	if httpx.WriteAuthzProblem(w, r, err) {
		return
	}
	var verr *application.ValidationError
	var retry *application.RetryAfterError
	var throttled *contract.ThrottledError
	switch {
	case errors.As(err, &retry):
		httpx.WriteRateLimited(w, r, retry.RetryAfter)
	case errors.As(err, &throttled):
		httpx.WriteRateLimited(w, r, throttled.RetryAfter)
	case errors.Is(err, application.ErrAccountDeactivated):
		httpx.WriteProblem(w, r, httpx.NewProblem(http.StatusForbidden, CodeAccountDeactivated, "the account is deactivated: reactivate it to sign in"))
	case errors.Is(err, application.ErrAccountDeletionPending):
		httpx.WriteProblem(w, r, httpx.NewProblem(http.StatusForbidden, CodeAccountDeletionPending, "the account will be deleted: reactivate it to sign in"))
	case errors.Is(err, application.ErrNotDeactivatable):
		httpx.WriteProblem(w, r, httpx.NewProblem(http.StatusConflict, CodeAccountNotActive, "only an active account can be deactivated"))
	case errors.As(err, &verr):
		p := httpx.NewProblem(http.StatusBadRequest, httpx.CodeInvalidRequest, "one or more fields are invalid")
		for _, f := range verr.Fields {
			p.Errors = append(p.Errors, httpx.FieldError{Field: f.Field, Message: f.Code})
		}
		httpx.WriteProblem(w, r, p)
	case errors.Is(err, domain.ErrInvalidToken):
		httpx.WriteProblem(w, r, httpx.NewProblem(http.StatusBadRequest, CodeInvalidToken, "the link is invalid or has expired"))
	case errors.Is(err, application.ErrInvalidCredentials):
		httpx.WriteProblem(w, r, httpx.NewProblem(http.StatusUnauthorized, CodeInvalidCredentials, "invalid email or password"))
	case errors.Is(err, application.ErrEmailNotVerified):
		httpx.WriteProblem(w, r, httpx.NewProblem(http.StatusForbidden, CodeEmailNotVerified, "verify your email before signing in"))
	default:
		h.logger.ErrorContext(r.Context(), "identity request failed",
			slog.String("request_id", httpx.RequestIDFrom(r.Context())),
			slog.String("error", err.Error()))
		httpx.WriteProblem(w, r, httpx.NewProblem(http.StatusInternalServerError, httpx.CodeInternal, ""))
	}
}
