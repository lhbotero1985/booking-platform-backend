package application

import (
	"bytes"
	"context"
	"encoding/hex"
	"errors"
	"strconv"
	"time"

	"github.com/google/uuid"
)

// Anchors of Booka Clínica's access log (C3.0; CQ7 of the clinical repository). The clinical
// backend sends, signed with its own key (checked by the HTTP layer), the hash of the last entry
// of each business's access log chain. Booka keeps them append-only: whoever controls the
// clinical database can no longer rewrite a chain unnoticed.

// AuditClinicalAnchorConflict is recorded when a position already anchored arrives with another
// hash: the clinical access log was rewritten (or the clinical backend is misbehaving).
const AuditClinicalAnchorConflict = "clinical.anchor_conflict"

// MaxClinicalAnchors bounds one batch.
const MaxClinicalAnchors = 1000

// ErrInvalidAnchors means a batch is empty, too large or has an invalid anchor.
var ErrInvalidAnchors = errors.New("identity: invalid clinical anchors")

// ClinicalAnchor is the hash of entry Seq of a business's clinical access log.
type ClinicalAnchor struct {
	BusinessID uuid.UUID
	Seq        int64
	Hash       []byte // SHA-256
	ReceivedAt time.Time
}

// ClinicalAnchorStore keeps the anchors (append-only).
type ClinicalAnchorStore interface {
	// InsertClinicalAnchor stores a; when that position exists it returns false and the stored
	// hash.
	InsertClinicalAnchor(ctx context.Context, a ClinicalAnchor) (inserted bool, existing []byte, err error)
	ClinicalAnchors(ctx context.Context, businessID uuid.UUID) ([]ClinicalAnchor, error)
}

// SetClinicalAnchors enables the anchors (cmd/api, when CLINICAL_ANCHOR_PUBLIC_KEY is set).
func (s *Service) SetClinicalAnchors(store ClinicalAnchorStore) { s.clinicalAnchors = store }

// ClinicalAnchorsEnabled reports whether anchors are accepted.
func (s *Service) ClinicalAnchorsEnabled() bool { return s.clinicalAnchors != nil }

// RecordClinicalAnchors stores a batch (already authenticated as Booka Clínica's). A position
// already anchored with the same hash is a harmless repetition; with another hash it is a
// conflict: the first hash stays, the conflict is audited and returned.
func (s *Service) RecordClinicalAnchors(ctx context.Context, batch []ClinicalAnchor) (conflicts []ClinicalAnchor, err error) {
	if s.clinicalAnchors == nil {
		return nil, ErrClinicalTokensDisabled
	}
	if len(batch) == 0 || len(batch) > MaxClinicalAnchors {
		return nil, ErrInvalidAnchors
	}
	for _, a := range batch {
		if a.BusinessID == uuid.Nil || a.Seq <= 0 || len(a.Hash) != 32 {
			return nil, ErrInvalidAnchors
		}
	}
	now := s.clock.Now().UTC()
	for _, a := range batch {
		a.ReceivedAt = now
		inserted, existing, err := s.clinicalAnchors.InsertClinicalAnchor(ctx, a)
		if err != nil {
			return conflicts, err
		}
		if inserted || bytes.Equal(existing, a.Hash) {
			continue
		}
		conflicts = append(conflicts, a)
		s.auditDetached(ctx, s.newAudit(ctx, AuditClinicalAnchorConflict, OutcomeDenied).business(a.BusinessID).
			meta("seq", strconv.FormatInt(a.Seq, 10)).meta("anchored_hash", hex.EncodeToString(existing)).
			meta("received_hash", hex.EncodeToString(a.Hash)))
	}
	return conflicts, nil
}

// ClinicalAnchorsOf returns the anchors of a business (to Booka Clínica's verification).
func (s *Service) ClinicalAnchorsOf(ctx context.Context, businessID uuid.UUID) ([]ClinicalAnchor, error) {
	if s.clinicalAnchors == nil {
		return nil, ErrClinicalTokensDisabled
	}
	return s.clinicalAnchors.ClinicalAnchors(ctx, businessID)
}
