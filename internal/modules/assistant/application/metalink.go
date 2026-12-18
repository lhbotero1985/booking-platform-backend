package application

import (
	"context"
	"errors"
	"log/slog"
	"regexp"

	"github.com/google/uuid"

	"github.com/lhbotero1985/booking-platform-backend/internal/modules/assistant/domain"
	identity "github.com/lhbotero1985/booking-platform-backend/internal/modules/identity/contract"
	"github.com/lhbotero1985/booking-platform-backend/internal/platform/audit"
)

// Errors of the Meta link.
var (
	// ErrNumberInUse: the Meta number serves another business.
	ErrNumberInUse = errors.New("assistant: the number serves another business")
)

// Codes of the Meta link's fields.
const (
	CodeInvalidID         = "INVALID_ID"
	CodeUnknownMetaNumber = "UNKNOWN_NUMBER"
	// CodeBookaNumber: the number is Booka's notifications number (WHATSAPP_PHONE_NUMBER_ID). Its
	// messages stay in notifications (the reminders' answers), so the assistant would never see
	// them: a business's assistant needs a number of its own.
	CodeBookaNumber = "BOOKA_NUMBER"
)

// AuditMetaLinked is recorded when Booka's team links a Meta number to a business.
const AuditMetaLinked = "assistant.meta_linked"

// MetaLinkInput is a number of Booka's WhatsApp Business Account for a business.
type MetaLinkInput struct {
	PhoneNumberID string
	WABAID        string // optional
}

var metaID = regexp.MustCompile(`^[0-9]{1,30}$`)

// LinkMetaNumber links a number of Booka's WhatsApp Business Account to a business (platform
// administrator only; BOT7 M5, ADR-0041 §5): Meta is asked for the number, which is then served
// by the Cloud API (connected at once: Meta's numbers need no phone). The administrator accepts
// the terms on the business's behalf; it is audited. The business's own number arrives with the
// Embedded Signup (M4). Linking the same number again is a no-op.
func (s *Service) LinkMetaNumber(ctx context.Context, p identity.Principal, businessID uuid.UUID, in MetaLinkInput) (ChannelView, error) {
	if err := s.authz.RequirePlatformAdmin(ctx, p); err != nil {
		return ChannelView{}, err
	}
	var verr ValidationError
	switch {
	case !metaID.MatchString(in.PhoneNumberID):
		verr.Fields = append(verr.Fields, FieldError{"phoneNumberId", CodeInvalidID})
	case s.bookaNumber(in.PhoneNumberID):
		verr.Fields = append(verr.Fields, FieldError{"phoneNumberId", CodeBookaNumber})
	}
	if in.WABAID != "" && !metaID.MatchString(in.WABAID) {
		verr.Fields = append(verr.Fields, FieldError{"wabaId", CodeInvalidID})
	}
	if len(verr.Fields) > 0 {
		return ChannelView{}, &verr
	}
	if !s.cfg.Enabled {
		return ChannelView{}, ErrDisabled
	}
	if s.metaNums == nil || s.meta == nil {
		return ChannelView{}, ErrLinkUnavailable
	}
	if _, err := s.biz.BusinessInfo(ctx, businessID); err != nil {
		return ChannelView{}, err
	}
	num, err := s.metaNums.MetaNumber(ctx, in.PhoneNumberID)
	switch {
	case errors.Is(err, ErrNotFound):
		return ChannelView{}, &ValidationError{Fields: []FieldError{{"phoneNumberId", CodeUnknownMetaNumber}}}
	case err != nil:
		return ChannelView{}, s.metaFailed(ctx, businessID, err)
	case !e164.MatchString(num.Phone):
		return ChannelView{}, s.metaFailed(ctx, businessID, errors.New("meta: number without a phone"))
	}
	now := s.clock.Now()
	var c domain.Channel
	err = s.store.WithinTx(ctx, func(tx Tx) error {
		prev, err := tx.ChannelForUpdate(ctx, businessID)
		exists := err == nil
		if err != nil && !errors.Is(err, ErrNotFound) {
			return err
		}
		if exists && prev.Active() {
			if prev.Evolution() || prev.PhoneNumberID != in.PhoneNumberID {
				return ErrAlreadyLinked
			}
			c = prev
			return nil // the same number again
		}
		other, err := tx.ChannelByPhoneNumberID(ctx, in.PhoneNumberID)
		if err == nil && other.BusinessID != businessID {
			return ErrNumberInUse
		}
		if err != nil && !errors.Is(err, ErrNotFound) {
			return err
		}
		c = domain.Channel{
			BusinessID: businessID, Provider: domain.ProviderMeta, PhoneNumberID: in.PhoneNumberID, WABAID: in.WABAID,
			Status: domain.ChannelConnected, Phone: num.Phone, Enabled: true, LinkedAt: now,
			TermsVersion: domain.MetaTermsVersion, TermsAcceptedBy: p.UserID, TermsAcceptedAt: now, CreatedAt: now, UpdatedAt: now,
		}
		if exists {
			c.CreatedAt = prev.CreatedAt
		}
		if err := tx.SaveChannel(ctx, c); err != nil {
			return err
		}
		return tx.AppendAudit(ctx, audit.New(ctx, now, AuditMetaLinked, audit.Success).Actor(p.UserID).Business(businessID).
			Resource("assistant_channel", businessID.String()).Meta("phone_number_id", in.PhoneNumberID).
			Meta("terms_version", domain.MetaTermsVersion))
	})
	if err != nil {
		return ChannelView{}, err
	}
	return s.view(c, true), nil
}

func (s *Service) metaFailed(ctx context.Context, businessID uuid.UUID, err error) error {
	code := "ERROR"
	if s.meta != nil {
		code = s.meta.Code(err)
	}
	s.logger.ErrorContext(ctx, "assistant meta number not read", slog.String("business_id", businessID.String()), slog.String("code", code))
	return ErrGateway
}

// bookaNumber reports whether the number is Booka's notifications number.
func (s *Service) bookaNumber(phoneNumberID string) bool {
	return s.cfg.BookaNumberID != "" && phoneNumberID == s.cfg.BookaNumberID
}
