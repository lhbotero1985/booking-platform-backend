package application

// Profile photo of a professional (task M2, decision of the user 2026-11-28): one picture that
// customers see when they choose who serves them, managed by the professional itself and by the
// OWNER (as the portfolio).

import (
	"context"

	"github.com/google/uuid"

	identity "github.com/lhbotero1985/booking-platform-backend/internal/modules/identity/contract"
	"github.com/lhbotero1985/booking-platform-backend/internal/modules/professionals/domain"
	"github.com/lhbotero1985/booking-platform-backend/internal/platform/media"
)

// photoSide is the longest side of a profile photo once processed.
const photoSide = 800

// Audited actions of the photo.
const (
	AuditPhotoUpdated = "professional.photo_updated"
	AuditPhotoRemoved = "professional.photo_removed"
)

// SetPhoto stores a new profile photo (form field "image") and deletes the previous one. The
// upload is read only after authorizing; errors of media are returned as they are.
func (s *Service) SetPhoto(ctx context.Context, p identity.Principal, businessID, profID uuid.UUID, up media.Upload) (View, error) {
	if _, err := s.manageable(ctx, p, businessID, profID); err != nil {
		return View{}, err
	}
	if s.media == nil {
		return View{}, ErrMediaUnavailable
	}
	data, err := up.Read()
	if err != nil {
		return View{}, err
	}
	img, err := media.Process(data, photoSide)
	if err != nil {
		return View{}, err
	}
	key := media.NewKey(media.FolderPhotos, businessID, img)
	if err := s.media.Put(ctx, key, img.Data); err != nil {
		return View{}, err
	}
	old, err := s.replacePhoto(ctx, p, businessID, profID, key, AuditPhotoUpdated)
	if err != nil {
		_ = s.media.Delete(context.WithoutCancel(ctx), key) // nothing points to it
		return View{}, err
	}
	s.dropPhoto(ctx, old)
	return s.Get(ctx, p, businessID, profID)
}

// RemovePhoto removes the profile photo; removing a missing one is not an error.
func (s *Service) RemovePhoto(ctx context.Context, p identity.Principal, businessID, profID uuid.UUID) (View, error) {
	if _, err := s.manageable(ctx, p, businessID, profID); err != nil {
		return View{}, err
	}
	if s.media == nil {
		return View{}, ErrMediaUnavailable
	}
	old, err := s.replacePhoto(ctx, p, businessID, profID, "", AuditPhotoRemoved)
	if err != nil {
		return View{}, err
	}
	s.dropPhoto(ctx, old)
	return s.Get(ctx, p, businessID, profID)
}

// replacePhoto stores key as the photo (locking the profile) and returns the previous key.
func (s *Service) replacePhoto(ctx context.Context, p identity.Principal, businessID, profID uuid.UUID, key, action string) (string, error) {
	var old string
	err := s.store.WithinTx(ctx, func(ctx context.Context, tx Tx) error {
		prof, err := tx.LockProfessional(ctx, businessID, profID)
		if err != nil {
			return err
		}
		old = prof.PhotoKey
		if old == "" && key == "" {
			return nil
		}
		if err := tx.SetPhoto(ctx, businessID, profID, key, s.clock.Now()); err != nil {
			return err
		}
		return tx.AppendAudit(ctx, s.audit(ctx, p, action, prof).Meta("self", selfMeta(prof, p)))
	})
	return old, err
}

func selfMeta(prof domain.Professional, p identity.Principal) string {
	if prof.UserID == p.UserID {
		return "true"
	}
	return "false"
}

// dropPhoto deletes a replaced file; a failure leaves an orphan file, not a broken profile.
func (s *Service) dropPhoto(ctx context.Context, key string) {
	if key != "" {
		_ = s.media.Delete(context.WithoutCancel(ctx), key)
	}
}
