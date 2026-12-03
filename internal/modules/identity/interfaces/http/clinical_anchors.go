package httpapi

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"strconv"
	"time"

	"github.com/google/uuid"

	"github.com/lhbotero1985/booking-platform-backend/internal/modules/identity/application"
	"github.com/lhbotero1985/booking-platform-backend/internal/modules/identity/contract"
	"github.com/lhbotero1985/booking-platform-backend/internal/platform/httpx"
)

// Anchors of Booka Clínica's access log (C3.0). The two routes are for the clinical backend
// only: every request carries an Ed25519 signature of Booka Clínica's key (Booka keeps only the
// public key, CLINICAL_ANCHOR_PUBLIC_KEY) over
//
//	"booka-clinical-anchor-v1\n" + METHOD + "\n" + path + "\n" + timestamp + "\n" + hex(SHA-256(body))
//
// in X-Clinical-Signature (base64url) with X-Clinical-Timestamp (Unix seconds, at most
// AnchorSkew away). Without the key both routes answer 404.

// Anchor request headers and limits.
const (
	HeaderClinicalSignature = "X-Clinical-Signature"
	HeaderClinicalTimestamp = "X-Clinical-Timestamp"
	AnchorSkew              = 5 * time.Minute
	anchorContext           = "booka-clinical-anchor-v1"
)

// CodeInvalidSignature means the request is not signed by Booka Clínica (or is too old).
const CodeInvalidSignature = "INVALID_SIGNATURE"

// AnchorMessage is what Booka Clínica signs for a request (shared with the clinical backend).
func AnchorMessage(method, path string, timestamp int64, body []byte) []byte {
	sum := sha256.Sum256(body)
	return []byte(anchorContext + "\n" + method + "\n" + path + "\n" + strconv.FormatInt(timestamp, 10) + "\n" + hex.EncodeToString(sum[:]))
}

// ClinicalAnchorService is the use case behind the anchor routes.
type ClinicalAnchorService interface {
	RecordClinicalAnchors(ctx context.Context, batch []application.ClinicalAnchor) (conflicts, latest []application.ClinicalAnchor, err error)
	ClinicalAnchorsOf(ctx context.Context, businessID uuid.UUID, afterSeq int64) ([]application.ClinicalAnchor, error)
}

// WithAnchors enables the anchor routes with Booka Clínica's public key (nil leaves them 404).
func (h *ClinicalTokens) WithAnchors(svc ClinicalAnchorService, key ed25519.PublicKey, now func() time.Time) *ClinicalTokens {
	h.anchors, h.anchorKey, h.now = svc, key, now
	return h
}

func (h *ClinicalTokens) anchorRoutes(rt *httpx.Router) {
	rt.HandleFunc("POST /api/v1/clinical/access-anchors", h.recordAnchors)
	rt.HandleFunc("GET /api/v1/clinical/access-anchors/{businessId}", h.listAnchors)
}

// verified reads the body and checks Booka Clínica's signature; on failure it writes the
// problem and returns false.
func (h *ClinicalTokens) verified(w http.ResponseWriter, r *http.Request) ([]byte, bool) {
	if h.anchorKey == nil || h.anchors == nil {
		httpx.WriteAuthzProblem(w, r, contract.ErrNotFound)
		return nil, false
	}
	body, err := io.ReadAll(r.Body)
	if err != nil {
		httpx.WriteProblem(w, r, httpx.NewProblem(http.StatusRequestEntityTooLarge, httpx.CodeBodyTooLarge, "request body too large"))
		return nil, false
	}
	ts, err := strconv.ParseInt(r.Header.Get(HeaderClinicalTimestamp), 10, 64)
	sig, sigErr := base64.RawURLEncoding.DecodeString(r.Header.Get(HeaderClinicalSignature))
	now := h.now()
	if err != nil || sigErr != nil || now.Sub(time.Unix(ts, 0)).Abs() > AnchorSkew ||
		!ed25519.Verify(h.anchorKey, AnchorMessage(r.Method, r.URL.RequestURI(), ts, body), sig) {
		h.logger.WarnContext(r.Context(), "clinical anchor request refused: bad signature",
			slog.String("request_id", httpx.RequestIDFrom(r.Context())))
		httpx.WriteProblem(w, r, httpx.NewProblem(http.StatusUnauthorized, CodeInvalidSignature, "the request is not signed by Booka Clínica"))
		return nil, false
	}
	return body, true
}

type anchorJSON struct {
	BusinessID uuid.UUID `json:"businessId"`
	Seq        int64     `json:"seq"`
	Hash       string    `json:"hash"`
}

type recordAnchorsRequest struct {
	Anchors []anchorJSON `json:"anchors"`
}

type recordAnchorsResponse struct {
	Received int `json:"received"`
	// Conflicts are positions anchored before with another hash: the clinical access log of that
	// business was rewritten. The first hash stays.
	Conflicts []anchorJSON `json:"conflicts"`
	// Latest is, per business of the request, its last anchor before it: Booka Clínica checks its
	// chain still holds it (C3B.5).
	Latest []anchorJSON `json:"latest"`
}

func (h *ClinicalTokens) recordAnchors(w http.ResponseWriter, r *http.Request) {
	body, ok := h.verified(w, r)
	if !ok {
		return
	}
	var req recordAnchorsRequest
	dec := json.NewDecoder(bytes.NewReader(body))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&req); err != nil {
		httpx.WriteProblem(w, r, httpx.NewProblem(http.StatusBadRequest, httpx.CodeInvalidRequest, "malformed JSON body"))
		return
	}
	batch := make([]application.ClinicalAnchor, 0, len(req.Anchors))
	for _, a := range req.Anchors {
		hash, err := hex.DecodeString(a.Hash)
		if err != nil {
			hash = nil // rejected by the use case
		}
		batch = append(batch, application.ClinicalAnchor{BusinessID: a.BusinessID, Seq: a.Seq, Hash: hash})
	}
	conflicts, latest, err := h.anchors.RecordClinicalAnchors(r.Context(), batch)
	switch {
	case errors.Is(err, application.ErrInvalidAnchors):
		httpx.WriteProblem(w, r, httpx.NewProblem(http.StatusBadRequest, httpx.CodeInvalidRequest,
			"1 to 1000 anchors, each with businessId, seq > 0 and a SHA-256 hash in hex"))
		return
	case err != nil:
		h.logger.ErrorContext(r.Context(), "clinical anchors failed",
			slog.String("request_id", httpx.RequestIDFrom(r.Context())), slog.String("error", err.Error()))
		httpx.WriteProblem(w, r, httpx.NewProblem(http.StatusInternalServerError, httpx.CodeInternal, ""))
		return
	}
	out := recordAnchorsResponse{Received: len(batch), Conflicts: make([]anchorJSON, 0, len(conflicts)), Latest: make([]anchorJSON, 0, len(latest))}
	for _, l := range latest {
		out.Latest = append(out.Latest, anchorJSON{BusinessID: l.BusinessID, Seq: l.Seq, Hash: hex.EncodeToString(l.Hash)})
	}
	for _, c := range conflicts {
		out.Conflicts = append(out.Conflicts, anchorJSON{BusinessID: c.BusinessID, Seq: c.Seq, Hash: hex.EncodeToString(c.Hash)})
	}
	if len(conflicts) > 0 {
		h.logger.ErrorContext(r.Context(), "clinical access log rewritten: anchor conflicts",
			slog.String("request_id", httpx.RequestIDFrom(r.Context())), slog.Int("conflicts", len(conflicts)))
	}
	httpx.WriteJSON(w, http.StatusOK, out)
}

type anchorItemJSON struct {
	Seq        int64     `json:"seq"`
	Hash       string    `json:"hash"`
	ReceivedAt time.Time `json:"receivedAt"`
}

type listAnchorsResponse struct {
	Items []anchorItemJSON `json:"items"`
}

func (h *ClinicalTokens) listAnchors(w http.ResponseWriter, r *http.Request) {
	if _, ok := h.verified(w, r); !ok {
		return
	}
	businessID, err := uuid.Parse(r.PathValue("businessId"))
	if err != nil {
		httpx.WriteAuthzProblem(w, r, contract.ErrNotFound)
		return
	}
	var after int64
	if q := r.URL.Query().Get("afterSeq"); q != "" {
		if after, err = strconv.ParseInt(q, 10, 64); err != nil || after < 0 {
			httpx.WriteProblem(w, r, httpx.NewProblem(http.StatusBadRequest, httpx.CodeInvalidRequest, "afterSeq must be a position (>= 0)"))
			return
		}
	}
	as, err := h.anchors.ClinicalAnchorsOf(r.Context(), businessID, after)
	if err != nil {
		h.logger.ErrorContext(r.Context(), "clinical anchors failed",
			slog.String("request_id", httpx.RequestIDFrom(r.Context())), slog.String("error", err.Error()))
		httpx.WriteProblem(w, r, httpx.NewProblem(http.StatusInternalServerError, httpx.CodeInternal, ""))
		return
	}
	out := listAnchorsResponse{Items: make([]anchorItemJSON, 0, len(as))}
	for _, a := range as {
		out.Items = append(out.Items, anchorItemJSON{Seq: a.Seq, Hash: hex.EncodeToString(a.Hash), ReceivedAt: a.ReceivedAt.UTC()})
	}
	httpx.WriteJSON(w, http.StatusOK, out)
}
