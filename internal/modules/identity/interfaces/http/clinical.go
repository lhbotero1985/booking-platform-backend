package httpapi

import (
	"context"
	"crypto/ed25519"
	"errors"
	"log/slog"
	"net/http"
	"time"

	"github.com/google/uuid"

	"github.com/lhbotero1985/booking-platform-backend/internal/modules/identity/application"
	"github.com/lhbotero1985/booking-platform-backend/internal/modules/identity/contract"
	"github.com/lhbotero1985/booking-platform-backend/internal/platform/httpx"
)

// CodeClinicalNotContracted means the business never had Booka Clínica (C1.5).
const CodeClinicalNotContracted = "CLINICAL_NOT_CONTRACTED"

// ClinicalTokenIssuer is the use case behind the clinical token endpoint (ADR-0034).
type ClinicalTokenIssuer interface {
	IssueClinicalToken(ctx context.Context, p contract.Principal, businessID uuid.UUID) (application.ClinicalToken, error)
	IssuePlatformClinicalToken(ctx context.Context, p contract.Principal) (application.ClinicalToken, error)
	IssuePatientClinicalToken(ctx context.Context, p contract.Principal) (application.ClinicalToken, error)
	// IssueClinicalPass signs the pass to attend an appointment in Booka Clinical (CL6).
	IssueClinicalPass(ctx context.Context, p contract.Principal, businessID, appointmentID uuid.UUID) (application.ClinicalToken, error)
}

// CodeClinicalReadOnly means the business's Booka Clínica is read-only (CL6: no new attention).
const CodeClinicalReadOnly = "CLINICAL_READ_ONLY"

// ClinicalTokens serves the tokens of Booka Clínica and the public key that verifies them.
type ClinicalTokens struct {
	svc         ClinicalTokenIssuer
	jwks        []byte
	requireAuth func(http.Handler) http.Handler
	logger      *slog.Logger
	// Anchors of the clinical access log (C3.0); see WithAnchors.
	anchors   ClinicalAnchorService
	anchorKey ed25519.PublicKey
	now       func() time.Time
}

// NewClinicalTokens builds the handler. jwks nil (no signing key) answers 404 on both routes.
func NewClinicalTokens(svc ClinicalTokenIssuer, jwks []byte, requireAuth func(http.Handler) http.Handler, logger *slog.Logger) *ClinicalTokens {
	return &ClinicalTokens{svc: svc, jwks: jwks, requireAuth: requireAuth, logger: logger}
}

// Routes registers the endpoints. They are always registered (documented in api/openapi.yaml);
// without a key they behave like unknown routes.
func (h *ClinicalTokens) Routes(rt *httpx.Router) {
	rt.Handle("POST /api/v1/business/{businessId}/clinical-token", h.requireAuth(http.HandlerFunc(h.issue)))
	rt.Handle("POST /api/v1/platform/clinical-token", h.requireAuth(http.HandlerFunc(h.issuePlatform)))
	rt.Handle("POST /api/v1/me/clinical-token", h.requireAuth(http.HandlerFunc(h.issuePatient)))
	rt.Handle("POST /api/v1/business/{businessId}/appointments/{appointmentId}/clinical-pass", h.requireAuth(http.HandlerFunc(h.issuePass)))
	rt.HandleFunc("GET /.well-known/jwks.json", h.keys)
	h.anchorRoutes(rt)
}

type clinicalTokenResponse struct {
	Token     string    `json:"token"`
	TokenType string    `json:"tokenType"`
	ExpiresAt time.Time `json:"expiresAt"`
}

func (h *ClinicalTokens) issue(w http.ResponseWriter, r *http.Request) {
	businessID, err := uuid.Parse(r.PathValue("businessId"))
	if err != nil {
		httpx.WriteAuthzProblem(w, r, contract.ErrNotFound)
		return
	}
	p, _ := contract.PrincipalFrom(r.Context())
	tok, err := h.svc.IssueClinicalToken(r.Context(), p, businessID)
	h.write(w, r, tok, err)
}

// issuePlatform hands a PLATFORM_ADMIN a token for the clinical platform's templates (C3B.2).
func (h *ClinicalTokens) issuePlatform(w http.ResponseWriter, r *http.Request) {
	p, _ := contract.PrincipalFrom(r.Context())
	tok, err := h.svc.IssuePlatformClinicalToken(r.Context(), p)
	h.write(w, r, tok, err)
}

// issuePatient hands any account a patient token for Booka Clínica's patient portal (C6.1).
func (h *ClinicalTokens) issuePatient(w http.ResponseWriter, r *http.Request) {
	p, _ := contract.PrincipalFrom(r.Context())
	tok, err := h.svc.IssuePatientClinicalToken(r.Context(), p)
	h.write(w, r, tok, err)
}

type clinicalPassResponse struct {
	Pass      string    `json:"pass"`
	ExpiresAt time.Time `json:"expiresAt"`
}

// issuePass hands the staff a pass to attend an appointment in Booka Clinical (CL6).
func (h *ClinicalTokens) issuePass(w http.ResponseWriter, r *http.Request) {
	businessID, err1 := uuid.Parse(r.PathValue("businessId"))
	appointmentID, err2 := uuid.Parse(r.PathValue("appointmentId"))
	if err1 != nil || err2 != nil {
		httpx.WriteAuthzProblem(w, r, contract.ErrNotFound)
		return
	}
	p, _ := contract.PrincipalFrom(r.Context())
	tok, err := h.svc.IssueClinicalPass(r.Context(), p, businessID, appointmentID)
	if err == nil {
		httpx.WriteJSON(w, http.StatusOK, clinicalPassResponse{Pass: tok.Token, ExpiresAt: tok.ExpiresAt})
		return
	}
	if errors.Is(err, application.ErrClinicalReadOnly) {
		httpx.WriteProblem(w, r, httpx.NewProblem(http.StatusConflict, CodeClinicalReadOnly, "Booka Clínica is read-only for the business"))
		return
	}
	h.write(w, r, tok, err)
}

func (h *ClinicalTokens) write(w http.ResponseWriter, r *http.Request, tok application.ClinicalToken, err error) {
	switch {
	case err == nil:
		httpx.WriteJSON(w, http.StatusOK, clinicalTokenResponse{Token: tok.Token, TokenType: "Bearer", ExpiresAt: tok.ExpiresAt})
	case errors.Is(err, application.ErrClinicalTokensDisabled):
		httpx.WriteAuthzProblem(w, r, contract.ErrNotFound)
	case errors.Is(err, application.ErrClinicalNotContracted):
		httpx.WriteProblem(w, r, httpx.NewProblem(http.StatusForbidden, CodeClinicalNotContracted,
			"the business does not have Booka Clínica"))
	case httpx.WriteAuthzProblem(w, r, err):
	default:
		h.logger.ErrorContext(r.Context(), "clinical token failed",
			slog.String("request_id", httpx.RequestIDFrom(r.Context())), slog.String("error", err.Error()))
		httpx.WriteProblem(w, r, httpx.NewProblem(http.StatusInternalServerError, httpx.CodeInternal, ""))
	}
}

// keys serves the JWKS. The clinical backend caches it; a short public cache lets a rotated key
// spread within minutes.
func (h *ClinicalTokens) keys(w http.ResponseWriter, r *http.Request) {
	if h.jwks == nil {
		httpx.WriteAuthzProblem(w, r, contract.ErrNotFound)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "public, max-age=300")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(h.jwks)
}
